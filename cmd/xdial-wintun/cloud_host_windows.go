package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"unsafe"

	"github.com/kafeifei/xdial/core/cloudhost"
	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"golang.org/x/sys/windows"
)

// showCloudHost opens the Mac 我的云主机 flow from 添加线路. The SSH work and
// the HTTPS test run off the tray thread behind a modal progress window; the
// current connection is never touched.
func showCloudHost() {
	if !tray.canEdit() || tray.previewLocked || previewOnly() || formDraft != nil || cloudProgress != nil {
		return
	}
	dir := tray.options.dir
	ui := windowsCloudHost{owner: dialogOwner(), current: func() bool {
		return !tray.quitting && tray.canEdit() && tray.options.dir == dir
	}}
	runCloudHost(&ui, cloudHostBackend{
		scan:     cloudhost.ScanHostKey,
		connect:  coreCloudHostConnect,
		probe:    probeCloudHostLine,
		readFile: windowsdesktop.ReadUserFile,
	})
}

// The line is tested in a temporary engine of its own, like the Mac.
func probeCloudHostLine(l config.Line) (cloudHostMeasurement, error) {
	var m cloudHostMeasurement
	data, err := json.Marshal(l)
	if err != nil {
		return m, errors.New("线路配置无法用于测试")
	}
	raw := libbox.ProbeStandaloneLineThroughput(string(data), 40000)
	clear(data)
	var reply struct {
		OK    bool                 `json:"ok"`
		Data  cloudHostMeasurement `json:"data"`
		Error *cloudhost.Error     `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &reply) != nil {
		return m, errors.New("暂时无法完成，请重试")
	}
	if !reply.OK {
		if reply.Error != nil {
			return m, reply.Error
		}
		return m, errors.New("暂时无法完成，请重试")
	}
	return reply.Data, nil
}

type windowsCloudHost struct {
	owner   uintptr
	current func() bool
}

func (w *windowsCloudHost) form(title, hint string, fields []formField, action string) bool {
	return !tray.quitting && actionForm(w.owner, title, hint, fields, action)
}
func (w *windowsCloudHost) confirm(title, body string) bool {
	return !tray.quitting && messageResult(title, body, 0x124) == 6 // MB_YESNO | MB_ICONQUESTION | MB_DEFBUTTON2
}
func (w *windowsCloudHost) notice(title, body string) {
	if !tray.quitting {
		messageResult(title, body, 0x30)
	}
}

// save goes through the normal editor path, including its stale-revision
// check. Deployment can take minutes, so a refused save reloads the library
// and the flow lets the user save again.
func (w *windowsCloudHost) save(e catalogEdit) error {
	if !w.current() {
		return errLocked
	}
	err := applyChange(e)
	if errors.Is(err, errChanged) {
		reloadCatalog()
	}
	return err
}

func (w *windowsCloudHost) run(title, cancel string, cancellable bool, work func(context.Context, func(string)) error) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	p := &progressDialog{title: title, cancelLabel: cancel, cancellable: cancellable, stop: stop, done: make(chan error, 1)}
	if p.cancelLabel == "" {
		p.cancelLabel = "请稍候"
	}
	go func() {
		p.done <- work(ctx, p.setText)
	}()
	if !p.show(w.owner) {
		// Without a window there is nothing to cancel from; still wait for
		// the work so no step runs on after the flow moved on.
		stop()
		return <-p.done
	}
	return p.err
}

var (
	cloudProgress         *progressDialog
	cloudProgressCallback = windows.NewCallback(progressProc)
)

const (
	progressText = 300
	progressTick = 7
)

type progressDialog struct {
	title, cancelLabel string
	cancellable        bool
	stop               context.CancelFunc
	done               chan error
	err                error
	hwnd               uintptr
	cancelling         bool

	mu         sync.Mutex
	text, seen string
}

func (p *progressDialog) setText(s string) {
	p.mu.Lock()
	p.text = s
	p.mu.Unlock()
}

func (p *progressDialog) show(owner uintptr) bool {
	b := newDialogTemplate(p.title, 258, 150)
	b.item(0x81, progressText, 0x00200844|0x800, 14, 14, 230, 98, "")
	b.item(0x80, formCancel, 0x00010000|11, 258-14-90, 122, 90, 16, p.cancelLabel)
	template := b.template()
	var instance windows.Handle
	if template == nil || cloudProgress != nil || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return false
	}
	cloudProgress = p
	defer func() { cloudProgress = nil }()
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), owner, cloudProgressCallback, 0)
	return result != ^uintptr(0)
}

func (p *progressDialog) refresh() {
	p.mu.Lock()
	text := p.text
	p.mu.Unlock()
	if text != p.seen {
		p.seen = text
		user32.NewProc("SetDlgItemTextW").Call(p.hwnd, progressText, uintptr(unsafe.Pointer(wide(text))))
	}
}

func (p *progressDialog) requestCancel() {
	if !p.cancellable || p.cancelling {
		return
	}
	p.cancelling = true
	p.stop()
	ui := settingsDialog{hwnd: p.hwnd}
	ui.label(formCancel, "正在取消…")
	ui.enable(formCancel, false)
}

func progressProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	p := cloudProgress
	if p == nil {
		return 0
	}
	switch msg {
	case 0x110: // WM_INITDIALOG
		p.hwnd = hwnd
		if t, _, _ := user32.NewProc("SetTimer").Call(hwnd, progressTick, 120, 0); t == 0 {
			// Without a timer the result is never collected: wait here.
			p.err = <-p.done
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
			return 1
		}
		if !p.cancellable {
			(&settingsDialog{hwnd: hwnd}).enable(formCancel, false)
		}
		p.refresh()
		return 0
	case 0x14:
		var r paintRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&r)))
		settingsFill(w, r, settingsCanvas)
		return 1
	case 0x2b:
		return paintFormButton(l)
	case 0x138, 0x133, 0x136:
		gdi.NewProc("SetBkMode").Call(w, 1)
		gdi.NewProc("SetTextColor").Call(w, settingsInk)
		return settingsBrush(w, settingsCanvas)
	case 0x113: // WM_TIMER
		if w != progressTick || p.hwnd != hwnd {
			return 0
		}
		p.refresh()
		select {
		case err := <-p.done:
			p.err = err
			user32.NewProc("KillTimer").Call(hwnd, progressTick)
			user32.NewProc("EndDialog").Call(hwnd, formSave)
		default:
		}
		return 1
	case 0x111: // WM_COMMAND
		if w&0xffff == formCancel {
			p.requestCancel()
		}
		return 1
	case 0x10: // WM_CLOSE
		p.requestCancel()
		return 1
	}
	return 0
}
