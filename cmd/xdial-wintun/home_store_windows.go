package main

import (
	"encoding/json"
	"errors"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func editionDir() (string, error) {
	base, e := os.UserCacheDir()
	if e != nil {
		return "", errLibrary
	}
	folder := "public"
	if employeeProfile != "" {
		folder = "employee"
	}
	return filepath.Join(base, "XDial-Wintun", folder), nil
}
func prepareHome() (string, error) {
	dir, e := editionDir()
	if e != nil {
		return "", e
	}
	store, e := loadStore(dir)
	if errors.Is(e, windowsdesktop.ErrAbsent) {
		lib, err := initialLibrary(employeeProfile)
		if err != nil {
			return "", err
		}
		e = store.Save(lib)
	}
	if e != nil {
		return "", errLibrary
	}
	return dir, nil
}

func accountPath(slot string) (string, error) {
	dir, err := editionDir()
	if err != nil || !validSlot(slot) {
		return "", errChanged
	}
	return filepath.Join(dir, "Accounts", slot+".dpapi"), nil
}
func accountCrypt(input []byte, slot string, seal bool) ([]byte, error) {
	if !validSlot(slot) || len(input) == 0 || len(input) > 65536 {
		return nil, errChanged
	}
	entropy := []byte("XDial-account-v1/" + slot)
	extra := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}
	in := windows.DataBlob{Size: uint32(len(input)), Data: &input[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, &extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, errChanged
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	b := unsafe.Slice(out.Data, out.Size)
	defer clear(b)
	return append([]byte(nil), b...), nil
}
func readAccount(slot string) (savedAccount, error) {
	path, e := accountPath(slot)
	if e != nil {
		return savedAccount{}, e
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return savedAccount{}, e
	}
	plain, e := accountCrypt(data, slot, false)
	if e != nil {
		return savedAccount{}, e
	}
	defer clear(plain)
	var a savedAccount
	if json.Unmarshal(plain, &a) != nil || !a.valid() {
		return savedAccount{}, errChanged
	}
	return a, nil
}
func saveAccount(slot string, a savedAccount) error {
	path, e := accountPath(slot)
	if e != nil || !a.valid() {
		return errChanged
	}
	plain, e := json.Marshal(a)
	if e != nil {
		return errChanged
	}
	defer clear(plain)
	data, e := accountCrypt(plain, slot, true)
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return errChanged
	}
	f, e := os.CreateTemp(dir, ".save-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		return errChanged
	}
	return os.Rename(f.Name(), path)
}
