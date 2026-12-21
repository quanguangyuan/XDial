package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestRemoveEditionDataStaysInside(t *testing.T) {
	local := t.TempDir()
	outside := t.TempDir()
	root := filepath.Join(local, dataFolder, "employee")
	other := filepath.Join(local, dataFolder, "public", "profiles.enc")
	secret := filepath.Join(outside, "keep.txt")
	writeTree(t,
		filepath.Join(root, "profiles.enc"),
		filepath.Join(root, "startup.json"),
		filepath.Join(root, "Accounts", "a.dpapi"),
		filepath.Join(root, "Accounts", "deep", "b"),
		other, secret)
	if err := os.Symlink(outside, filepath.Join(root, "Accounts", "linked")); err != nil {
		t.Skip("symbolic links unavailable:", err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "file-link")); err != nil {
		t.Fatal(err)
	}
	if err := removeEditionData(local, "employee"); err != nil {
		t.Fatal(err)
	}
	if exists(root) {
		t.Fatal("edition folder kept")
	}
	if !exists(secret) || !exists(other) || !exists(filepath.Join(local, dataFolder)) {
		t.Fatal("removal left the edition folder")
	}
	// Nothing to remove is not an error.
	if err := removeEditionData(local, "employee"); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveEditionDataRefusesLinkedRoots(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "employee", "keep.txt")
	writeTree(t, secret)
	// The edition folder itself is a link.
	local := t.TempDir()
	if err := os.MkdirAll(filepath.Join(local, dataFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "employee"), filepath.Join(local, dataFolder, "employee")); err != nil {
		t.Skip("symbolic links unavailable:", err)
	}
	if err := removeEditionData(local, "employee"); err != errDataRoot || !exists(secret) {
		t.Fatal("followed a linked edition folder", err)
	}
	// The shared folder is a link.
	local = t.TempDir()
	if err := os.Symlink(outside, filepath.Join(local, dataFolder)); err != nil {
		t.Fatal(err)
	}
	if err := removeEditionData(local, "employee"); err != errDataRoot || !exists(secret) {
		t.Fatal("followed a linked shared folder", err)
	}
}

func TestEditionDataDir(t *testing.T) {
	local := t.TempDir()
	if dir, err := editionDataDir(local, "public"); err != nil || dir != filepath.Join(local, "XDial-Wintun", "public") {
		t.Fatal(dir, err)
	}
	for _, c := range []struct{ local, folder string }{
		{local, ""}, {local, ".."}, {local, "employee/../.."}, {local, "Accounts"},
		{"", "public"}, {"relative", "public"}, {local + string(filepath.Separator) + ".", "public"},
		{string(filepath.Separator), "public"},
	} {
		if _, err := editionDataDir(c.local, c.folder); err == nil {
			t.Fatalf("accepted %q %q", c.local, c.folder)
		}
	}
	if f := editionFolder(); f != "public" && f != "employee" {
		t.Fatal(f)
	}
}

func TestRemoveEditionDataDepth(t *testing.T) {
	local := t.TempDir()
	dir := filepath.Join(local, dataFolder, "public")
	for range maxDataDepth + 2 {
		dir = filepath.Join(dir, "d")
	}
	writeTree(t, filepath.Join(dir, "f"))
	if err := removeEditionData(local, "public"); err == nil {
		t.Fatal("unbounded descent")
	}
}

// The uninstallers and the helper agree on arguments and exit codes, the
// option is off by default, and data removal never runs before the service
// is removed.
func TestUninstallDataContract(t *testing.T) {
	for _, c := range []struct{ file, helper string }{
		{"installer/service.nsi", `-remove-adapter -delete-data' $0`},
		{"installer/setup.nsi", `-remove-user-data' $0`},
	} {
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		nsi := string(b)
		for _, want := range []string{
			"!insertmacro MUI_UNPAGE_COMPONENTS",
			`Section /o "un.删除所有数据（配置和已保存的账号）" SecData`,
			"SectionGetFlags ${SecData} $1",
			c.helper,
			fmt.Sprintf("$0 == %d", dataInUse),
		} {
			if want == fmt.Sprintf("$0 == %d", dataInUse) && strings.Contains(c.file, "service") {
				want = fmt.Sprintf("StrCmp $0 %d tray_running", dataInUse)
			}
			if !strings.Contains(nsi, want) {
				t.Errorf("%s lacks %s", c.file, want)
			}
		}
		if strings.Contains(nsi, `Section "un.删除所有数据`) {
			t.Errorf("%s: the data option must be unchecked by default", c.file)
		}
	}
	b, _ := os.ReadFile("installer/service.nsi")
	if !strings.Contains(string(b), fmt.Sprintf("StrCmp $0 %d 0 +3", dataKept)) {
		t.Error("service uninstaller ignores partial data removal")
	}
}
