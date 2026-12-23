package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	updateInvalid  = 50
	updateReported = 51
)

// Keep the executable read-only and deny replacement from verification until
// setup has exited. Neither the installer path nor the restart path is a flag.
func lockUpdateFile(path string) (windows.Handle, error) {
	return windows.CreateFile(wide(path), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
}

func applyUpdate(args []string) int {
	if employeeProfile == "" || windows.GetCurrentProcessToken().IsElevated() || installedHome() {
		return updateInvalid
	}
	current, ok := runningVersion()
	if !ok {
		return updateInvalid
	}
	rel, ok := updateArguments(args, current)
	if !ok {
		return updateInvalid
	}
	dir, err := updateDir()
	image, ok := installedImage()
	if err != nil || !ok {
		return updateInvalid
	}
	facts := readInstallFacts(filepath.Dir(image))
	if !matchesInstallation(facts, current, runningRevision()) {
		return updateInvalid
	}
	path := filepath.Join(dir, rel.fileName())
	lock, err := lockUpdateFile(path)
	if err != nil {
		return updateInvalid
	}
	defer windows.CloseHandle(lock)
	if verifyInstaller(path, rel) != nil {
		return updateInvalid
	}
	applyUIPreferences()
	code, err := silentSetup(path)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return 0
	}
	if err != nil || code != 0 {
		showError(errors.New(tr("更新未完成。请从开始菜单打开 XDial 检查版本和服务状态。", "Update failed. Open XDial from Start to check the version and service status.")))
		return updateReported
	}
	facts = readInstallFacts(filepath.Dir(image))
	if !matchesInstallation(facts, rel.version, rel.revision) || brokerPID() == 0 {
		showError(errors.New(tr("无法确认新版和网卡服务已就绪，请手动检查。", "Could not confirm the new version and adapter service. Check the installation.")))
		return updateReported
	}
	cmd := exec.Command(image)
	cmd.Dir = filepath.Dir(image)
	if cmd.Start() != nil {
		showError(errors.New(tr("已完成更新，请从开始菜单重新打开 XDial。", "Update installed. Reopen XDial from Start.")))
		return updateReported
	}
	cmd.Process.Release()
	return 0
}

// SHELLEXECUTEINFOW. The desktop user keeps the setup process handle even
// when Windows prompts for a different administrator's credentials.
type setupExecuteInfo struct {
	size, mask                        uint32
	hwnd                              uintptr
	verb, file, parameters, directory *uint16
	show                              int32
	instance, idList, class, key      uintptr
	hotkey                            uint32
	icon                              uintptr
	process                           windows.Handle
}

func silentSetup(path string) (uint32, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		return 0, err
	}
	defer windows.CoUninitialize()
	info := setupExecuteInfo{mask: 0x40 | 0x100 | 0x400, // NOCLOSEPROCESS | NOASYNC | FLAG_NO_UI
		verb: wide("runas"), file: wide(path), parameters: wide("/S /UPDATEONLY /FULLCODE"), show: 1}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, err := shell32.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return 0, err
	}
	if info.process == 0 {
		return 0, errLease
	}
	defer windows.CloseHandle(info.process)
	status, err := windows.WaitForSingleObject(info.process, windows.INFINITE)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		return 0, errLease
	}
	var code uint32
	err = windows.GetExitCodeProcess(info.process, &code)
	return code, err
}
