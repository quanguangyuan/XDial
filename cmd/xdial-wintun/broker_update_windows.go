package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const brokerUpdatePrefix = "XDIAL-UPDATE-V1\n"

type brokerUpdateRequest struct {
	Path string   `json:"path"`
	Args []string `json:"args"`
}

func brokerUpdateFrame(req brokerUpdateRequest) ([]byte, error) {
	body, err := json.Marshal(req)
	if err != nil || len(body) > 60000 {
		return nil, errors.New("invalid update request")
	}
	return append([]byte(brokerUpdatePrefix), body...), nil
}

func parseBrokerUpdateFrame(body []byte) (brokerUpdateRequest, bool) {
	if !strings.HasPrefix(string(body), brokerUpdatePrefix) {
		return brokerUpdateRequest{}, false
	}
	var req brokerUpdateRequest
	if json.Unmarshal(body[len(brokerUpdatePrefix):], &req) != nil {
		return brokerUpdateRequest{}, true
	}
	return req, true
}

func profilePathForSID(sid string) (string, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\`+sid, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", false
	}
	defer k.Close()
	p, _, err := k.GetStringValue("ProfileImagePath")
	if err != nil {
		return "", false
	}
	p = os.ExpandEnv(p)
	return p, filepath.IsAbs(p) && filepath.Clean(p) == p
}

func brokerUpdateRoot(sid string) (string, bool) {
	profile, ok := profilePathForSID(sid)
	if !ok {
		return "", false
	}
	return filepath.Join(profile, "AppData", "Local", dataFolder, editionFolder(), "updates"), true
}

func plainUpdatePath(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode().IsRegular() && !reparsePoint(fi)
}

func plainUpdateDir(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && plainDir(fi)
}

func brokerUpdateAllowed(req brokerUpdateRequest, sid string) (string, error) {
	current, ok := runningVersion()
	if !ok {
		return "", errors.New("untrusted current version")
	}
	root, ok := brokerUpdateRoot(sid)
	if !ok {
		return "", errors.New("invalid update directory")
	}
	rel, err := validateBrokerUpdateRequest(req, current, root)
	if err != nil {
		return "", err
	}
	if verifyInstaller(req.Path, rel) != nil {
		return "", errors.New("update verification failed")
	}
	return req.Path, nil
}

// validateBrokerUpdateRequest performs all checks that do not depend on the
// installer's Authenticode signature. Keeping this separate makes the service
// boundary testable without ever accepting an unverified executable.
func validateBrokerUpdateRequest(req brokerUpdateRequest, current appVersion, root string) (updateRelease, error) {
	if (len(req.Args) != 5 && len(req.Args) != 6) || !filepath.IsAbs(req.Path) || filepath.Clean(req.Path) != req.Path {
		return updateRelease{}, errors.New("invalid update request")
	}
	rel, ok := updateArguments(req.Args, current)
	if !ok {
		return updateRelease{}, errors.New("invalid update version")
	}
	if !plainUpdateDir(root) || !plainUpdatePath(req.Path) {
		return updateRelease{}, errors.New("invalid update directory")
	}
	want := filepath.Join(root, rel.fileName())
	if !strings.EqualFold(req.Path, want) {
		return updateRelease{}, errors.New("invalid update path")
	}
	return rel, nil
}

func launchBrokerUpdate(path string) error {
	cmd := exec.Command(path, "/S", "/UPDATEONLY", "/FULLCODE")
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func requestBrokerUpdate(path string, rel updateRelease) error {
	args := []string{rel.version.name, strconv.Itoa(rel.version.build), rel.revision, strconv.FormatInt(rel.size, 10), rel.sha256}
	if rel.version.display != "" {
		args = append(args, rel.version.display)
	}
	body, err := brokerUpdateFrame(brokerUpdateRequest{Path: path, Args: args})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccess(ctx, brokerPipe(), windows.GENERIC_READ|windows.FILE_WRITE_DATA)
	if err != nil {
		return errLease
	}
	defer c.Close()
	if pipePID(c, true) != brokerPID() {
		return errLease
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	luid, err := nextFrame(c, 8)
	if err != nil || len(luid) != 8 || string(luid) == string(make([]byte, 8)) {
		return errLease
	}
	if err := sendFrame(c, body); err != nil {
		return err
	}
	ack, err := nextFrame(c, 1)
	if err != nil || len(ack) != 1 || ack[0] != 1 {
		return errLease
	}
	return nil
}

func waitBrokerUpdate(image string, rel updateRelease) bool {
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if facts := readInstallFacts(filepath.Dir(image)); matchesInstallation(facts, rel.version, rel.revision) && brokerPID() != 0 {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}
