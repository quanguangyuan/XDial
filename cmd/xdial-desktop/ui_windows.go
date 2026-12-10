//go:build windows

package main

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/kafeifei/xdial/core/windowsdesktop"
	"golang.org/x/sys/windows"
)

const (
	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmCommand = 0x0111
	wmTimer   = 0x0113
	wmApp     = 0x8000
	wmResult  = wmApp + 2

	idConnect    = 1
	idDisconnect = 2
	idRefresh    = 3
	idShow       = 10
	idExit       = 11
	idScene      = 20
	idPage       = 30
	idDial       = 31

	// Tray callback mouse messages (lparam without NOTIFYICON_VERSION_4).
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	wmNull          = 0x0000

	mfString       = 0x0000
	mfSeparator    = 0x0800
	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNoNotify    = 0x0080

	wsOverlapped = 0x00CF0000
	wsVisible    = 0x10000000
	wsChild      = 0x40000000

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 1
	nifIcon    = 2
	nifTip     = 4
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procRegisterClass = user32.NewProc("RegisterClassExW")
	procCreateWindow  = user32.NewProc("CreateWindowExW")
	procDefWindowProc = user32.NewProc("DefWindowProcW")
	procGetMessage    = user32.NewProc("GetMessageW")
	procTranslate     = user32.NewProc("TranslateMessage")
	procDispatch      = user32.NewProc("DispatchMessageW")
	procShowWindow    = user32.NewProc("ShowWindow")
	procSetText       = user32.NewProc("SetWindowTextW")
	procPostQuit      = user32.NewProc("PostQuitMessage")
	procPostMessage   = user32.NewProc("PostMessageW")
	procLoadIcon      = user32.NewProc("LoadIconW")
	procLoadCursor    = user32.NewProc("LoadCursorW")
	procSetTimer      = user32.NewProc("SetTimer")
	procDestroy       = user32.NewProc("DestroyWindow")
	procNotify        = shell32.NewProc("Shell_NotifyIconW")
	procCreateMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenu    = user32.NewProc("AppendMenuW")
	procTrackMenu     = user32.NewProc("TrackPopupMenu")
	procDestroyMenu   = user32.NewProc("DestroyMenu")
	procCursorPos     = user32.NewProc("GetCursorPos")
	procForeground    = user32.NewProc("SetForegroundWindow")

	wndProc = windows.NewCallback(windowProc)
	desktop desktopState
	// uiMu guards the fields below; the window thread renders them on wmResult.
	uiMu         sync.Mutex
	controllerMu sync.Mutex
	uiRefreshing bool
	uiActing     bool
	uiActionSeq  uint64
	uiView       windowsdesktop.View
	uiOutcome    windowsdesktop.Outcome
)

type desktopState struct {
	ctrl       *windowsdesktop.Controller
	hwnd       windows.Handle
	status     windows.Handle
	detail     windows.Handle
	scene      windows.Handle
	rows       [6]windows.Handle
	dial       windows.Handle
	pageButton windows.Handle
	page       int
	drawn      windowsdesktop.View
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type point struct{ X, Y int32 }

type msg struct {
	HWND    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Point   point
}

type notifyIcon struct {
	Size             uint32
	Wnd              windows.Handle
	ID               uint32
	Flags            uint32
	Callback         uint32
	Icon             windows.Handle
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Timeout          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	Guid             windows.GUID
	Balloon          windows.Handle
}

func runUI(dir string, endpoint windowsdesktop.Endpoint) error {

	controller, err := openController(dir, endpoint)
	if err != nil {
		return err
	}
	return runPanel(controller)
}

func runPanel(controller *windowsdesktop.Controller) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	enablePanelDPI()
	desktop.ctrl = controller
	class, _ := windows.UTF16PtrFromString("XDialDesktop")
	icon, _, _ := procLoadIcon.Call(0, 32512)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := wndClassEx{
		Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: wndProc, Icon: windows.Handle(icon),
		Cursor: windows.Handle(cursor), Background: 6, ClassName: class,
	}
	if atom, _, err := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return err
	}
	title, _ := windows.UTF16PtrFromString("XDial")
	hwnd, _, err := procCreateWindow.Call(0x80, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		0x80000000|0x02000000, 0, 0, 360, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		return err
	}
	desktop.hwnd = windows.Handle(hwnd)
	makeV7Controls(hwnd)
	if !addTray() {
		return fmt.Errorf("notification area unavailable")
	}
	procSetTimer.Call(hwnd, 1, 2000, 0)
	refreshWindow()
	var message msg
	for {
		ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if message.Message == 0x100 && message.WParam == 9 && modalDepth == 0 {
			shift, _, _ := user32.NewProc("GetKeyState").Call(16)
			focus, _, _ := user32.NewProc("GetFocus").Call()
			next, _, _ := user32.NewProc("GetNextDlgTabItem").Call(hwnd, focus, boolWord(shift&0x8000 != 0))
			user32.NewProc("SetFocus").Call(next)
			continue
		}
		if message.Message == 0x100 && message.WParam == 27 && modalDepth == 0 {
			hidePanel()
			continue
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&message)))
		procDispatch.Call(uintptr(unsafe.Pointer(&message)))
	}
	return nil
}

var lastChild windows.Handle

func createChild(parent uintptr, className, label string, x, y, w, h int32, id uintptr) {
	class, _ := windows.UTF16PtrFromString(className)
	text, _ := windows.UTF16PtrFromString(label)
	style := uintptr(wsChild | wsVisible)
	if className == "BUTTON" {
		style |= 0x000b | 0x10000
	}
	child, _, _ := procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(text)),
		style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, 0, 0)
	lastChild = windows.Handle(child)
	rememberControl(lastChild, x, y, w, h)
}

func windowProc(hwnd, message, wparam, lparam uintptr) uintptr {
	switch uint32(message) {
	case 0x0014:
		paintPanel(hwnd, wparam)
		return 1
	case 0x02e0:
		if panelVisible() {
			layoutPanel()
		}
		return 0
	case 0x0006:
		if wparam&0xffff == 0 && modalDepth == 0 && panelVisible() {
			dismissPanel()
		}
		return 0
	case 0x002b:
		if drawV7Item(lparam) {
			return 1
		}
	case 0x0138:
		gdi.NewProc("SetBkMode").Call(wparam, 1)
		gdi.NewProc("SetTextColor").Call(wparam, 0x47372e)
		if lparam == uintptr(desktop.status) || lparam == uintptr(desktop.detail) {
			gdi.NewProc("SetTextColor").Call(wparam, 0xffffff)
			gdi.NewProc("SetBkColor").Call(wparam, bannerColor)
			return bannerBrush()
		}
		brush, _, _ := gdi.NewProc("GetStockObject").Call(0)
		return brush
	case wmCommand:
		if wparam>>16 == 0 {
			handleCommand(wparam & 0xffff)
		}
		return 0
	case wmTimer:
		startRefresh()
		return 0
	case wmApp:
		switch uint32(lparam) & 0xffff {
		case wmLButtonUp:
			togglePanel()
		case wmRButtonUp, wmContextMenu:
			showTrayMenu()
		}
		return 0
	case wmResult:
		applyView()
		return 0
	case wmClose:
		hidePanel()
		return 0
	case wmDestroy:
		removeTray()
		procPostQuit.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(hwnd, message, wparam, lparam)
	return ret
}

func handleCommand(id uintptr) {
	if v7Command(id) {
		return
	}
	if id == idDial {
		if !desktop.drawn.ServiceUp || (!desktop.drawn.Desired && desktop.drawn.Ingress != "ready") {
			return
		}
		if desktop.drawn.Desired {
			runAction("disconnect")
		} else {
			runAction("connect")
		}
		return
	}
	if id >= idScene && id < idScene+6 {
		seen := desktop.drawn
		index := desktop.page*6 + int(id-idScene)
		if index >= len(seen.Scenarios) {
			return
		}
		scene := seen.Scenarios[index]
		if !chooseScenario(seen, scene, confirmScene) {
			return
		}
		runActionWith("switch", func(ctx context.Context) (windowsdesktop.View, error) {
			return desktop.ctrl.SelectFromView(ctx, scene.ID, seen)
		})
		return
	}
	if id == idPage && len(desktop.drawn.Scenarios) > 6 {
		desktop.page = (desktop.page + 1) % ((len(desktop.drawn.Scenarios) + 5) / 6)
		applyView()
		return
	}
	switch id {
	case idConnect:
		runAction("connect")
	case idDisconnect:
		runAction("disconnect")
	case idRefresh:
		startRefresh()
	case idShow:
		showWindow()
	case idExit:
		procDestroy.Call(uintptr(desktop.hwnd))
	}
}

func showWindow() {
	layoutPanel()
	procShowWindow.Call(uintptr(desktop.hwnd), 5)
	procForeground.Call(uintptr(desktop.hwnd))
	startRefresh()
}

func chooseScenario(view windowsdesktop.View, scene windowsdesktop.Scenario, confirm func(string) bool) bool {
	return !scene.Active && (!view.Desired || confirm(scene.Name))
}

func confirmScene(name string) bool {
	modalDepth++
	defer func() { modalDepth-- }()
	message, err := windows.UTF16PtrFromString("切换到「" + name + "」？服务确认前保留当前场景。")
	if err != nil {
		return false
	}
	title, _ := windows.UTF16PtrFromString("确认切换场景")
	answer, _, _ := user32.NewProc("MessageBoxW").Call(uintptr(desktop.hwnd), uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x124)
	return answer == 6
}

// showTrayMenu offers the same actions as the window. The menu is modal on
// the window thread; service calls still run in the background.
func showTrayMenu() {
	modalDepth++
	defer func() { modalDepth-- }()
	menu, _, _ := procCreateMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	for _, item := range []struct {
		id    uintptr
		label string
	}{{idShow, "打开 XDial"}, {0, ""}, {idConnect, "连接"}, {idDisconnect, "断开"}, {idRefresh, "刷新状态"}, {0, ""}, {idExit, "退出"}} {
		if item.id == 0 {
			procAppendMenu.Call(menu, mfSeparator, 0, 0)
			continue
		}
		if item.id == idConnect && (!desktop.drawn.ServiceUp || desktop.drawn.Desired || desktop.drawn.Ingress != "ready") {
			continue
		}
		if item.id == idDisconnect && !desktop.drawn.Desired {
			continue
		}
		label, _ := windows.UTF16PtrFromString(item.label)
		procAppendMenu.Call(menu, mfString, item.id, uintptr(unsafe.Pointer(label)))
	}
	var at point
	procCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	// Required so the menu closes when the user clicks elsewhere.
	procForeground.Call(uintptr(desktop.hwnd))
	chosen, _, _ := procTrackMenu.Call(menu, tpmRightButton|tpmReturnCmd|tpmNoNotify,
		uintptr(at.X), uintptr(at.Y), 0, uintptr(desktop.hwnd), 0)
	procPostMessage.Call(uintptr(desktop.hwnd), wmNull, 0, 0)
	if chosen != 0 {
		handleCommand(chosen)
	}
}

// runAction starts an explicit action even while a periodic refresh is in
// flight; that refresh result is discarded so it cannot hide the outcome.
func runAction(command string) {
	if command == "disconnect" {
		runActionWith(command, desktop.ctrl.Disconnect)
	} else {
		runActionWith(command, desktop.ctrl.Connect)
	}
}

func runActionWith(command string, action func(context.Context) (windowsdesktop.View, error)) {
	uiMu.Lock()
	if uiActing || desktop.hwnd == 0 || desktop.ctrl == nil {
		uiMu.Unlock()
		return
	}
	uiActing = true
	uiActionSeq++
	uiOutcome = windowsdesktop.Outcome{Action: command, Pending: true}
	uiMu.Unlock()
	procPostMessage.Call(uintptr(desktop.hwnd), wmResult, 0, 0)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), windowsdesktop.CallBudget())
		defer cancel()
		controllerMu.Lock()
		view, err := action(ctx)
		controllerMu.Unlock()
		uiMu.Lock()
		uiActing = false
		uiView = view
		uiOutcome = windowsdesktop.Outcome{Action: command, Code: windowsdesktop.OutcomeCode(view, err)}
		uiMu.Unlock()
		procPostMessage.Call(uintptr(desktop.hwnd), wmResult, 0, 0)
	}()
}

func startRefresh() {
	uiMu.Lock()
	if uiRefreshing || uiActing || desktop.hwnd == 0 || desktop.ctrl == nil {
		uiMu.Unlock()
		return
	}
	uiRefreshing = true
	seq := uiActionSeq
	uiMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		controllerMu.Lock()
		view := desktop.ctrl.Snapshot(ctx)
		controllerMu.Unlock()
		uiMu.Lock()
		uiRefreshing = false
		stale := uiActing || seq != uiActionSeq
		if !stale {
			uiView = view
		}
		uiMu.Unlock()
		if !stale {
			procPostMessage.Call(uintptr(desktop.hwnd), wmResult, 0, 0)
		}
	}()
}

func refreshWindow() { startRefresh() }

func applyView() {
	uiMu.Lock()
	view, outcome := uiView, uiOutcome
	uiMu.Unlock()
	applyV7(view, outcome)
}

func setText(hwnd windows.Handle, text string) {
	if hwnd == 0 {
		return
	}
	ptr, _ := windows.UTF16PtrFromString(text)
	procSetText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(ptr)))
}

func addTray() bool {
	icon, _, _ := procLoadIcon.Call(0, 32512)
	n := notifyIcon{Size: uint32(unsafe.Sizeof(notifyIcon{})), Wnd: desktop.hwnd, ID: 1, Flags: nifMessage | nifIcon | nifTip, Callback: wmApp, Icon: windows.Handle(icon)}
	copyTip(&n, "XDial")
	ok, _, _ := procNotify.Call(nimAdd, uintptr(unsafe.Pointer(&n)))
	return ok != 0
}

func updateTray(text string) {
	n := notifyIcon{Size: uint32(unsafe.Sizeof(notifyIcon{})), Wnd: desktop.hwnd, ID: 1, Flags: nifTip}
	copyTip(&n, text)
	procNotify.Call(nimModify, uintptr(unsafe.Pointer(&n)))
}

func removeTray() {
	n := notifyIcon{Size: uint32(unsafe.Sizeof(notifyIcon{})), Wnd: desktop.hwnd, ID: 1}
	procNotify.Call(nimDelete, uintptr(unsafe.Pointer(&n)))
}

func copyTip(n *notifyIcon, text string) {
	encoded, _ := windows.UTF16FromString(text)
	if len(encoded) > len(n.Tip) {
		encoded = encoded[:len(n.Tip)-1]
		encoded = append(encoded, 0)
	}
	copy(n.Tip[:], encoded)
}
