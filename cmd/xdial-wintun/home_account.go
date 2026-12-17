package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/kafeifei/xdial/core/config"
	"strings"
)

func editionName() string {
	if employeeProfile != "" {
		return "员工版"
	}
	return "公版"
}

func initialLibrary(profile string) (string, error) {
	lib, err := config.NewProfileLibrary(profile)
	if err != nil {
		return "", errLibrary
	}
	c, err := projectLibrary(lib)
	if err != nil {
		return "", errLibrary
	}
	if profile != "" {
		ok := false
		for _, l := range c.lines {
			if l.usable() && validVPNServer(l.server) {
				ok = true
			}
		}
		if !ok || len(c.scenes) == 0 {
			return "", errLibrary
		}
	}
	return lib, nil
}

type savedAccount struct{ Server, User, Password string }

func (a savedAccount) valid() bool {
	return validVPNServer(a.Server) && strings.TrimSpace(a.User) != "" && a.Password != "" && !strings.ContainsRune(a.User+a.Password, 0)
}

// A server change or a different line (even with the same name) must not
// inherit a saved password. The public manual entry has its own slot.
func accountSlot(edition string, sel systemSelection) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(edition+"\x00"+sel.line+"\x00"+sel.server)))
}
func validSlot(s string) bool { _, err := hex.DecodeString(s); return len(s) == 64 && err == nil }

// The authenticated gateway mapping carries only an opaque slot identifier.
// No password, username or local file path can be sent to a worker.
func unpackDial(raw string) (string, string, error) {
	if !strings.HasPrefix(raw, "@") {
		return "", raw, nil
	}
	slot, payload, ok := strings.Cut(raw[1:], "\n")
	if !ok || !validSlot(slot) {
		return "", "", errChanged
	}
	return slot, payload, nil
}
