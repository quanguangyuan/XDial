package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var openGatewayMapping = windows.NewLazySystemDLL("kernel32.dll").NewProc("OpenFileMappingW")
var copyGatewayBytes = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")

// The tray owns one session-local, page-file-backed section until the worker
// acknowledges the copy or exits. Reject any pre-existing object. No gateway
// name is placed in the command line, object name or environment.
func (s *traySession) offerGateway(id, server string) error {
	b, err := encodeGateway(server)
	if err != nil || s.gateway != 0 {
		return errChanged
	}
	h, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, uint32(len(b)), eventKey(id, "gateway"))
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return errChanged
	}
	view, err := windows.MapViewOfFile(h, windows.FILE_MAP_WRITE, 0, 0, uintptr(len(b)))
	if err != nil {
		windows.CloseHandle(h)
		return errChanged
	}
	copyGatewayBytes.Call(view, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if windows.UnmapViewOfFile(view) != nil {
		windows.CloseHandle(h)
		return errChanged
	}
	s.gateway = h
	return nil
}

func (s *traySession) releaseGateway() {
	if s.gateway != 0 {
		windows.CloseHandle(s.gateway)
		s.gateway = 0
	}
}

func readGateway(id string) (string, error) {
	var b gatewayRecord
	h, _, _ := openGatewayMapping.Call(windows.FILE_MAP_READ, 0, uintptr(unsafe.Pointer(eventKey(id, "gateway"))))
	if h == 0 {
		return "", errChanged
	}
	defer windows.CloseHandle(windows.Handle(h))
	view, err := windows.MapViewOfFile(windows.Handle(h), windows.FILE_MAP_READ, 0, 0, uintptr(len(b)))
	if err != nil {
		return "", errChanged
	}
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&b[0])), view, uintptr(len(b)))
	if windows.UnmapViewOfFile(view) != nil {
		return "", errChanged
	}
	return b.decode()
}

func (s *traySession) systemArgs(id, server string) (string, error) {
	mode := "-system-worker"
	if server != "" {
		if err := s.offerGateway(id, server); err != nil {
			return "", err
		}
		mode = "-system-line-worker"
	}
	return windows.ComposeCommandLine([]string{mode, id}), nil
}

// The same-user, same-image parent check precedes this read. Binding the
// event names to the copy rejects changed bytes before showing the form.
func (s *traySession) acceptGateway(id string, selected bool) (string, error) {
	var server string
	if selected {
		var err error
		server, err = readGateway(id)
		if err != nil {
			return "", errCancelled
		}
	}
	if s.openSignals(systemSignalID(id, server)) != nil || windows.SetEvent(s.verified) != nil {
		return "", errCancelled
	}
	return server, nil
}
