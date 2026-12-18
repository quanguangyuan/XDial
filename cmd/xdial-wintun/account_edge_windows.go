package main

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var tcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
var inJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// Match the client end of this exact loopback connection, not just a
// listening port. An unrelated local program cannot borrow the tunnel.
func ownsBrowserSocket(job windows.Handle, c net.Conn) bool {
	remote, ok := c.RemoteAddr().(*net.TCPAddr)
	if !ok || !remote.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		return false
	}
	local := c.LocalAddr().(*net.TCPAddr)
	var size uint32
	const ownerPIDAll = 5
	rc, _, _ := tcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDAll, 0)
	if rc != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size < 4 || size > 16<<20 {
		return false
	}
	size += 4096 // Allow concurrent changes to the TCP table.
	data := make([]byte, size)
	rc, _, _ = tcpTable.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDAll, 0)
	if rc != 0 {
		return false
	}
	count := binary.LittleEndian.Uint32(data)
	if int(count) > (len(data)-4)/24 {
		return false
	}
	for i := 0; i < int(count); i++ {
		row := data[4+i*24:]
		if binary.LittleEndian.Uint32(row) != 5 || int(binary.BigEndian.Uint16(row[8:])) != remote.Port || int(binary.BigEndian.Uint16(row[16:])) != local.Port || !net.IP(row[4:8]).Equal(remote.IP) || !net.IP(row[12:16]).Equal(local.IP) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, binary.LittleEndian.Uint32(row[20:]))
		if err != nil {
			return false
		}
		defer windows.CloseHandle(h)
		var member int32
		ok, _, _ := inJob.Call(uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&member)))
		return ok != 0 && member != 0
	}
	return false
}

func edgePath() string {
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramFiles} {
		root, err := windows.KnownFolderPath(folder, 0)
		if err != nil {
			continue
		}
		file := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			return file
		}
	}
	return ""
}

// Apply the job at creation, before Chromium starts its network service.
// The job has no kill-on-close flag. Disconnect only withdraws our proxy.
func launchJob(job windows.Handle, args []string) (windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	const jobList = 0x0002000d
	if err = attrs.Update(jobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); err != nil {
		return 0, err
	}
	si := windows.StartupInfoEx{StartupInfo: windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{}))}, ProcThreadAttributeList: attrs.List()}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(wide(args[0]), wide(windows.ComposeCommandLine(args)), nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &si.StartupInfo, &pi)
	runtime.KeepAlive(&job)
	if err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

type edgeSession struct {
	proxy  *webProxy
	exited <-chan struct{}
	stop   func()
}

func openTunnelEdge(route webRoute) (*edgeSession, error) {
	exe := edgePath()
	if exe == "" {
		return nil, os.ErrNotExist
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	proxy, err := startWebProxy(func(c net.Conn) bool { return ownsBrowserSocket(job, c) }, route.dial)
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	stop := func() { proxy.close(); windows.CloseHandle(job) }
	dir, err := os.MkdirTemp("", "XDial-Edge-")
	if err != nil {
		stop()
		return nil, err
	}
	args := edgeTunnelArgs(exe, dir, proxy.listener.Addr().String())
	h, err := launchJob(job, append(args, "about:blank"))
	if err != nil {
		os.Remove(dir)
		stop()
		return nil, err
	}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		defer windows.CloseHandle(h)
		if status, err := windows.WaitForSingleObject(h, windows.INFINITE); err == nil && status == windows.WAIT_OBJECT_0 {
			os.RemoveAll(dir)
		}
	}()
	return &edgeSession{proxy: proxy, exited: exited, stop: stop}, nil
}

// Use the same isolated profile and explicit proxy in the hosted smoke test.
func edgeTunnelArgs(exe, dir, proxy string) []string {
	return []string{exe, "--user-data-dir=" + dir, "--inprivate", "--no-first-run",
		"--disable-background-networking", "--disable-quic", "--proxy-server=http://" + proxy,
		"--proxy-bypass-list=<-loopback>", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"}
}
