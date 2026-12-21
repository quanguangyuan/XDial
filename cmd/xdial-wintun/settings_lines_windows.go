package main

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"unsafe"

	"github.com/kafeifei/xdial/core/config"
	"golang.org/x/sys/windows"
)

// Settings → 线路 shows Mac-style cards in the owner-drawn list. A card is a
// header item plus, when expanded, one item per field and a footer. Native
// edit, combo and button controls for the single expanded card are children
// of the list, so the list keeps native scrolling and clips them.
const (
	cardControlFirst = 700
	cardCheckMessage = 0x8051 // WM_APP+: re-check focus after a field lost it
	cardEnterMessage = 0x8052 // Enter in a field: commit, then refocus it
	cardClickMessage = 0x8053 // a switch or the account button in the card
)

type cardPart uint8

const (
	partNone cardPart = iota
	partBody
	partSwitch
	partCopy
	partTrash
	partRetest
)

type lineDraftCard struct {
	serial int
	kind   config.LineType
	fields []lineCardField // never holds a secret
}

// Only the tray UI thread touches this state, under the settings guard.
type lineCardsPage struct {
	items      []lineItem
	heights    []int32
	cards      []lineCard // per visible row
	drafts     []lineDraftCard
	draftCards []lineCard
	serial     int
	expanded   string // line ID or draft key
	details    map[string]lineDetail
	detailRev  [32]byte
	detailDir  string
	detailOK   bool
	shown      bool // the last refresh showed this page
	reveal     bool // scroll the expanded card into view
	focus      int  // field to focus after the next refresh, -1 none
	pressPart  cardPart
	top        int

	// The expanded card and its controls. Retained across refreshes while
	// the same card stays open on the same library, keeping typed input.
	key      string
	kind     config.LineType
	lineID   string
	rev      [32]byte
	editable bool
	lock     string
	fields   []lineCardField // values when the controls were created
	on       []int           // current switch state per field
	hwnds    []uintptr
	err      string
	account  string
}

func draftKey(serial int) string { return "\x00draft" + strconv.Itoa(serial) }
func lineEditable() bool         { return tray.canEdit() && !tray.previewLocked }
func (s *settingsDialog) linesShown() bool {
	return s.general == generalNone && s.page == settingsLines
}
func (s *settingsDialog) dpiOr96() uintptr {
	if s.dpi == 0 {
		return 96
	}
	return s.dpi
}
func (s *settingsDialog) scale() float64 { return float64(s.dpiOr96()) / 96 }
func (s *settingsDialog) draftIndex(key string) int {
	return slices.IndexFunc(s.lc.drafts, func(d lineDraftCard) bool { return draftKey(d.serial) == key })
}
func (s *settingsDialog) itemKey(it lineItem) string {
	if it.draft >= 0 && it.draft < len(s.lc.drafts) {
		return draftKey(s.lc.drafts[it.draft].serial)
	}
	if it.row >= 0 && it.row < len(s.rows) {
		return s.rows[it.row].id
	}
	return ""
}
func (s *settingsDialog) itemCard(it lineItem) (lineCard, bool) {
	if it.draft >= 0 && it.draft < len(s.lc.draftCards) {
		return s.lc.draftCards[it.draft], true
	}
	if it.row >= 0 && it.row < len(s.lc.cards) {
		return s.lc.cards[it.row], true
	}
	return lineCard{}, false
}

// selectedLineCard returns the header of the selected card on 线路.
func (s *settingsDialog) selectedLineCard() (lineCard, bool) {
	if !s.linesShown() {
		return lineCard{}, false
	}
	i := s.rowIndex(s.send(prefsRows, 0x188, 0, 0))
	if i < 0 || i >= len(s.lc.cards) {
		return lineCard{}, false
	}
	return s.lc.cards[i], true
}

// rowIndex maps a list index to the visible row of its card, or -1.
func (s *settingsDialog) rowIndex(i int) int {
	if s.scenesShown() && s.sc.items != nil {
		if i < 0 || i >= len(s.sc.items) {
			return -1
		}
		return s.sc.items[i].row
	}
	if !s.linesShown() || s.lc.items == nil {
		return i
	}
	if i < 0 || i >= len(s.lc.items) {
		return -1
	}
	return s.lc.items[i].row
}
func (s *settingsDialog) itemCount() int {
	if s.linesShown() && s.lc.items != nil {
		return len(s.lc.items)
	}
	if s.scenesShown() && s.sc.items != nil {
		return len(s.sc.items)
	}
	return len(s.cards)
}

func (s *settingsDialog) loadLineDetails() {
	lc := &s.lc
	if lc.detailOK && lc.detailRev == tray.catalog.revision && lc.detailDir == tray.options.dir {
		return
	}
	// Remember only a successful read, so a transient failure is retried
	// on the next refresh instead of leaving every card closed.
	lc.details, lc.detailOK = nil, false
	lib, err := currentLibrary()
	if err != nil || tray.catalog.checkSnapshot(lib) != nil {
		return
	}
	if d, err := lineDetails(lib); err == nil {
		lc.details, lc.detailOK = d, true
		lc.detailRev, lc.detailDir = tray.catalog.revision, tray.options.dir
	}
}

// openFields returns the fields of the card for key with its locks applied.
func (s *settingsDialog) openFields(key string) (k config.LineType, id string, fields []lineCardField, lock string, ok bool) {
	if key == "" {
		return
	}
	if d := s.draftIndex(key); d >= 0 {
		dr := s.lc.drafts[d]
		fields = slices.Clone(dr.fields)
		lock = lineCardLock(lineRow{kind: dr.kind}, lineEditable(), false)
		lockCardFields(lineRow{kind: dr.kind}, fields, lock)
		return dr.kind, "", fields, lock, true
	}
	l := tray.catalog.line(key)
	d, found := s.lc.details[key]
	if l.id == "" || !slices.Contains(lineKinds, l.kind) || !found || len(d.fields) == 0 {
		return
	}
	fields = slices.Clone(d.fields)
	lock = lineCardLock(l, lineEditable(), d.unsupported)
	lockCardFields(l, fields, lock)
	return l.kind, l.id, fields, lock, true
}

// fillLineItems adds the card items for the visible rows and drafts and
// returns the list index of the selected row's header.
func (s *settingsDialog) fillLineItems(rows []memberChoice) int {
	lc := &s.lc
	s.loadLineDetails()
	k, id, fields, lock, ok := s.openFields(lc.expanded)
	at := -1
	if ok {
		if d := s.draftIndex(lc.expanded); d >= 0 {
			at = -2 - d
		} else if i := slices.IndexFunc(rows, func(r memberChoice) bool { return r.id == lc.expanded }); i >= 0 {
			at = i
		}
	}
	key := ""
	if at != -1 {
		key = lc.expanded
	}
	editable := lineEditable()
	if key == "" || key != lc.key || lc.rev != tray.catalog.revision || lc.editable != editable || len(lc.hwnds) == 0 {
		s.destroyCardControls()
		lc.key, lc.kind, lc.lineID, lc.rev, lc.editable, lc.lock, lc.err = key, k, id, tray.catalog.revision, editable, lock, ""
		lc.fields = nil
		if key != "" {
			lc.fields = fields
		}
		lc.on = make([]int, len(lc.fields))
		for i, f := range lc.fields {
			lc.on[i] = f.selected
		}
		lc.account = s.accountNote()
	}
	lc.items = lineItems(len(rows), len(lc.drafts), at, len(lc.fields))
	lc.heights = make([]int32, len(lc.items))
	index := 0
	for i, it := range lc.items {
		var f *lineCardField
		if !it.header() && it.field < len(lc.fields) {
			f = &lc.fields[it.field]
		}
		lc.heights[i] = int32(uintptr(lineItemHeight(it, f)) * s.dpiOr96() / 96)
		label := ""
		switch {
		case it.header() && it.row >= 0:
			label = "  " + strconv.Itoa(rows[it.row].ordinal) + ".   " + rows[it.row].label
			if rows[it.row].id == s.selected[settingsLines] {
				index = i
			}
		case it.header():
			label = "  新线路 · " + lineProtocolLabel(lc.drafts[it.draft].kind) + " · 未保存"
		case f != nil:
			label = f.label
		}
		if s.addString(prefsRows, label) != i {
			s.send(prefsRows, 0x184, 0, 0)
			lc.items, lc.heights = nil, nil
			return 0
		}
	}
	return index
}

// buildLineCards projects the header of each visible row and draft.
func (s *settingsDialog) buildLineCards(rows []memberChoice) {
	lc := &s.lc
	editable := lineEditable()
	lc.cards = make([]lineCard, len(rows))
	names := map[string]int{}
	for i, row := range rows {
		v, ok := tray.catalog.lineCard(row, editable, lc.details[row.id].address)
		if !ok {
			continue
		}
		// The Mac row: 运行中, the exit address while connected, the
		// latency and ↻.
		if _, on := connectedLine(row.id); on {
			v.running = true
			if a := connectedAddress(row.id); a != "" {
				v.info = a
			}
		}
		v.latency = lineLatencyText(row.id)
		v.latencyBad = latencyBad(v.latency)
		_, viaEngine := engineTestable(row.id)
		v.canRetest = tray.catalog.line(row.id).standalone || viaEngine
		lc.cards[i] = v
		names[v.name]++
	}
	for i, v := range lc.cards {
		if names[v.name] > 1 {
			lc.cards[i].name = "#" + strconv.Itoa(rows[i].ordinal) + "  " + v.name
		}
	}
	lc.draftCards = make([]lineCard, len(lc.drafts))
	for i, d := range lc.drafts {
		lc.draftCards[i] = draftCard(d.kind, d.fields)
	}
}

// After the list is rebuilt: restore the scroll position, create the
// controls of the expanded card and place them over their items.
func (s *settingsDialog) settleLineItems(top int, wasShown bool) {
	lc := &s.lc
	n := len(lc.items)
	if wasShown && top > 0 && top < n {
		s.send(prefsRows, 0x197, uintptr(top), 0) // LB_SETTOPINDEX
	}
	if lc.key != "" && len(lc.hwnds) == 0 {
		s.createCardControls()
	}
	if lc.reveal {
		lc.reveal = false
		if i := slices.IndexFunc(lc.items, func(it lineItem) bool { return !it.header() && it.field == len(lc.fields) }); i >= 0 {
			s.revealItem(i)
		}
		if i := s.headerOf(lc.key); i >= 0 {
			s.revealItem(i)
		}
	}
	s.placeCardControls()
	if f := lc.focus; f >= 0 {
		lc.focus = -1
		if f < len(lc.hwnds) && lc.hwnds[f] != 0 {
			user32.NewProc("SetFocus").Call(lc.hwnds[f])
		}
	}
}

func (s *settingsDialog) headerOf(key string) int {
	if key == "" {
		return -1
	}
	return slices.IndexFunc(s.lc.items, func(it lineItem) bool { return it.header() && s.itemKey(it) == key })
}

// dropLineCards leaves the 线路 page. Drafts and the expanded card stay
// for when the user returns; the controls do not.
func (s *settingsDialog) dropLineCards() {
	s.closeControls()
	s.lc.items, s.lc.heights, s.lc.shown = nil, nil, false
}

// closeControls forgets the open card's controls; the next refresh
// rebuilds them from the saved values.
func (s *settingsDialog) closeControls() {
	s.destroyCardControls()
	s.lc.key = ""
}

func (s *settingsDialog) destroyCardControls() {
	for i, h := range s.lc.hwnds {
		if h == 0 {
			continue
		}
		if i < len(s.lc.fields) && s.lc.fields[i].kind == cardSecret {
			user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(wide(""))))
		}
		user32.NewProc("DestroyWindow").Call(h)
	}
	s.lc.hwnds = nil
}

var cardKeyCallback = windows.NewCallback(cardKeyProc)

func (s *settingsDialog) createCardControls() {
	lc := &s.lc
	list := s.ctrl(prefsRows)
	instance, _, _ := user32.NewProc("GetWindowLongPtrW").Call(s.hwnd, ^uintptr(5)) // GWLP_HINSTANCE
	u := s.scale()
	font := cachedFace([3]int{int(13*u + .5), 400, 0}, "Microsoft YaHei UI")
	lc.hwnds = make([]uintptr, len(lc.fields))
	for i, f := range lc.fields {
		class, text := "EDIT", ""
		style := uintptr(0x40010000) // WS_CHILD | WS_TABSTOP
		switch f.kind {
		case cardText, cardNumber, cardSecret:
			style |= 0x80 // ES_AUTOHSCROLL
			if f.kind == cardSecret {
				style |= 0x20 // ES_PASSWORD; never prefilled
			} else {
				text = f.value
			}
			if f.kind == cardNumber {
				style |= 0x2000 // ES_NUMBER
			}
			if f.readOnly {
				style |= 0x800
			}
		case cardChoice:
			class = "COMBOBOX"
			style |= 0x200003 // CBS_DROPDOWNLIST | WS_VSCROLL
		case cardSwitch:
			class, text = "BUTTON", f.label
			style |= 0x400b // BS_OWNERDRAW | BS_NOTIFY
		case cardAccount:
			class, text = "BUTTON", "线路账号…"
			style |= 0x400b
		default:
			continue
		}
		h, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), style, 0, 0, 0, 0, list, uintptr(cardControlFirst+i), instance, 0)
		if h == 0 {
			continue
		}
		send := func(msg, w, l uintptr) uintptr {
			r, _, _ := user32.NewProc("SendMessageW").Call(h, msg, w, l)
			return r
		}
		send(0x30, font, 0) // WM_SETFONT
		switch f.kind {
		case cardSecret:
			send(0xc5, 1024, 0) // EM_LIMITTEXT
		case cardText, cardNumber:
			send(0xc5, 256, 0)
		case cardChoice:
			for _, c := range f.choices {
				send(0x143, 0, uintptr(unsafe.Pointer(wide(c))))
			}
			send(0x14e, uintptr(f.selected), 0)               // CB_SETCURSEL
			send(0x153, ^uintptr(0), uintptr(int32(20*u+.5))) // CB_SETITEMHEIGHT of the closed field
			lineListControls.NewProc("SetWindowSubclass").Call(h, formChoiceCallback, 1, 1)
		}
		enabled := !f.readOnly
		if f.kind == cardAccount {
			enabled = s.accountSelection().server != ""
		}
		if !enabled && f.kind != cardText && f.kind != cardNumber && f.kind != cardSecret {
			user32.NewProc("EnableWindow").Call(h, 0)
		}
		lineListControls.NewProc("SetWindowSubclass").Call(h, cardKeyCallback, 2, 0)
		lc.hwnds[i] = h
	}
}

func (s *settingsDialog) frameRect(r paintRect) paintRect {
	u := s.scale()
	_, ctl := layoutLineField(r.right-r.left, u)
	return paintRect{r.left + ctl[0], r.top + int32(5*u+.5), r.left + ctl[1], r.top + int32(31*u+.5)}
}
func (s *settingsDialog) controlRect(r paintRect, f lineCardField) (paintRect, int32) {
	u := s.scale()
	at := func(v float64) int32 { return int32(v*u + .5) }
	box := s.frameRect(r)
	switch f.kind {
	case cardChoice:
		return box, at(160)
	case cardSwitch:
		return paintRect{box.left, r.top + at(6), box.left + at(46), r.top + at(30)}, 0
	case cardAccount:
		return paintRect{box.left, box.top, box.left + at(100), box.bottom}, 0
	}
	return paintRect{box.left + at(9), box.top + at(5), box.right - at(9), box.bottom - at(4)}, 0
}

// Controls outside the visible items are clipped by the list itself.
func (s *settingsDialog) placeCardControls() {
	lc := &s.lc
	if len(lc.hwnds) == 0 {
		return
	}
	for i, it := range lc.items {
		if it.header() || it.field >= len(lc.fields) || lc.hwnds[it.field] == 0 {
			continue
		}
		var r paintRect
		if s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
			continue
		}
		box, drop := s.controlRect(r, lc.fields[it.field])
		user32.NewProc("SetWindowPos").Call(lc.hwnds[it.field], 0, uintptr(box.left), uintptr(box.top), uintptr(box.right-box.left), uintptr(box.bottom-box.top+drop), 0x54) // NOZORDER|NOACTIVATE|SHOWWINDOW
	}
	lc.top = s.send(prefsRows, 0x18e, 0, 0)
}

// revealItem scrolls the least needed to show one item.
func (s *settingsDialog) revealItem(i int) {
	var r, client paintRect
	user32.NewProc("GetClientRect").Call(s.ctrl(prefsRows), uintptr(unsafe.Pointer(&client)))
	if s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
		return
	}
	top := s.send(prefsRows, 0x18e, 0, 0)
	if r.top < 0 {
		s.send(prefsRows, 0x197, uintptr(i), 0)
	}
	for r.bottom > client.bottom && top < i {
		top++
		s.send(prefsRows, 0x197, uintptr(top), 0)
		s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r)))
	}
}
func (s *settingsDialog) revealField(f int) {
	if i := slices.IndexFunc(s.lc.items, func(it lineItem) bool { return !it.header() && it.field == f }); i >= 0 {
		before := s.send(prefsRows, 0x18e, 0, 0)
		s.revealItem(i)
		if s.send(prefsRows, 0x18e, 0, 0) != before {
			s.placeCardControls()
			user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 0)
		}
	}
}

func (s *settingsDialog) cardField(h uintptr) int {
	if h == 0 {
		return -1
	}
	return slices.Index(s.lc.hwnds, h)
}
func (s *settingsDialog) focusable() []int {
	var out []int
	for i, h := range s.lc.hwnds {
		if h == 0 {
			continue
		}
		if on, _, _ := user32.NewProc("IsWindowEnabled").Call(h); on != 0 {
			out = append(out, i)
		}
	}
	return out
}
func (s *settingsDialog) focusField(f int) {
	if f >= 0 && f < len(s.lc.hwnds) && s.lc.hwnds[f] != 0 {
		s.revealField(f)
		user32.NewProc("SetFocus").Call(s.lc.hwnds[f])
	}
}
func shiftDown() bool {
	r, _, _ := user32.NewProc("GetKeyState").Call(0x10)
	return int16(r) < 0
}

// readCard reads the current input. Secrets stay in the returned slice only.
func (s *settingsDialog) readCard() ([]lineCardField, bool) {
	lc := &s.lc
	cur := slices.Clone(lc.fields)
	for i := range cur {
		h := lc.hwnds[i]
		switch cur[i].kind {
		case cardText, cardNumber, cardSecret:
			v, ok := formText(h)
			if h == 0 || !ok {
				return nil, false
			}
			cur[i].value = v
		case cardChoice:
			if h == 0 {
				return nil, false
			}
			r, _, _ := user32.NewProc("SendMessageW").Call(h, 0x147, 0, 0) // CB_GETCURSEL
			cur[i].selected = int(int32(r))
		case cardSwitch:
			cur[i].selected = lc.on[i]
		}
	}
	return cur, true
}

func (s *settingsDialog) invalidateCard() {
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 0)
}

// commitCard saves the expanded card when its input changed. It returns
// false, with the error shown in the card, when the model rejects it.
func (s *settingsDialog) commitCard(focus int) bool {
	lc := &s.lc
	if lc.key == "" || len(lc.hwnds) == 0 || lc.lock != "" {
		return true
	}
	cur, ok := s.readCard()
	defer clear(cur)
	if !ok {
		return false
	}
	d := s.draftIndex(lc.key)
	base := lc.fields
	if d >= 0 {
		base = lineCardFields(lineDraft(lc.kind), false)
	}
	if !cardChanged(base, cur) {
		if lc.err != "" {
			lc.err = ""
			s.invalidateCard()
		}
		return true
	}
	fail := func(err error) bool {
		lc.err = err.Error()
		s.invalidateCard()
		return false
	}
	if !s.current() {
		return fail(errChanged)
	}
	if !lineEditable() {
		return fail(errLocked)
	}
	enabled := true
	if d < 0 {
		l := tray.catalog.line(lc.lineID)
		if l.id == "" {
			return fail(errChanged)
		}
		enabled = l.enabled
	}
	e, err := cardEdit(lc.kind, lc.lineID, enabled, cur)
	if err != nil {
		return fail(err)
	}
	defer clear(e.fields)
	before := lineIDs(tray.catalog)
	if err = applyChange(e); err != nil {
		if errors.Is(err, errChanged) {
			reloadCatalog()
		}
		return fail(err)
	}
	if d >= 0 {
		lc.drafts = slices.Delete(lc.drafts, d, d+1)
		lc.expanded = newLineID(before, tray.catalog)
		s.selected[settingsLines] = lc.expanded
	}
	lc.focus = focus
	s.closeControls()
	s.refresh()
	refreshTray()
	return true
}

// stashDraft keeps a draft's non-secret input while its card is closed.
func (s *settingsDialog) stashDraft() {
	d := s.draftIndex(s.lc.key)
	if d < 0 || len(s.lc.hwnds) == 0 {
		return
	}
	cur, ok := s.readCard()
	if !ok {
		return
	}
	for i := range cur {
		if cur[i].kind == cardSecret {
			cur[i].value = ""
		}
	}
	s.lc.drafts[d].fields = cur
}

// revertCard restores the values the card opened with.
func (s *settingsDialog) revertCard() {
	lc := &s.lc
	for i, h := range lc.hwnds {
		if h == 0 {
			continue
		}
		f := lc.fields[i]
		switch f.kind {
		case cardText, cardNumber, cardSecret:
			user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(wide(f.value))))
		case cardChoice:
			user32.NewProc("SendMessageW").Call(h, 0x14e, uintptr(f.selected), 0)
		case cardSwitch:
			lc.on[i] = f.selected
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
	}
	lc.err = ""
	s.invalidateCard()
}

// leaveCard commits before the expanded card closes. With strict, a
// rejected edit keeps the card open; otherwise the input is discarded and
// a draft keeps its non-secret values.
func (s *settingsDialog) leaveCard(strict bool) bool {
	if s.lc.key == "" || len(s.lc.hwnds) == 0 || s.commitCard(-1) {
		return true
	}
	if strict {
		return false
	}
	s.stashDraft()
	s.lc.err = ""
	s.closeControls()
	return true
}

func (s *settingsDialog) checkCardFocus() {
	if len(s.lc.hwnds) == 0 {
		return
	}
	focus, _, _ := user32.NewProc("GetFocus").Call()
	if s.cardField(focus) < 0 {
		s.commitCard(-1)
	}
}

func (s *settingsDialog) toggleCard(key string) {
	open := s.lc.expanded == key
	if !s.leaveCard(true) {
		return
	}
	if open {
		s.lc.expanded = ""
	} else {
		s.lc.expanded, s.lc.reveal = key, true
	}
}

// The Mac 添加线路 menu. Tailscale defaults are already valid, so it is
// saved at once; the others open as a draft card at the end.
func (s *settingsDialog) addLineCard() {
	if !lineEditable() {
		return
	}
	items := make([]menuItem, 0, len(lineTitles)+2)
	for _, name := range lineTitles {
		items = append(items, menuItem{title: name})
	}
	items = append(items, menuItem{}, menuItem{title: "我的云主机…"})
	n := pickForWindow(s.hwnd, items)
	if n < 0 || n == len(lineKinds) || !s.current() || !s.leaveCard(true) {
		return
	}
	if n == len(lineKinds)+1 {
		showCloudHost()
		s.refresh()
		return
	}
	k := lineKinds[n]
	fields := lineCardFields(lineDraft(k), false)
	if k == config.LineTypeTailscale {
		e, err := cardEdit(k, "", true, fields)
		before := lineIDs(tray.catalog)
		if err == nil {
			err = applyChange(e)
		}
		if err != nil {
			showError(err)
			return
		}
		id := newLineID(before, tray.catalog)
		s.lc.expanded, s.selected[settingsLines], s.lc.reveal = id, id, true
		return
	}
	s.lc.serial++
	s.lc.drafts = append(s.lc.drafts, lineDraftCard{serial: s.lc.serial, kind: k, fields: fields})
	s.lc.expanded, s.lc.reveal, s.lc.focus = draftKey(s.lc.serial), true, 1
}

func (s *settingsDialog) toggleLineEnabled(row memberChoice) {
	if !s.leaveCard(true) {
		return
	}
	a := tray.catalog.settingsQuick(settingsLines, row, lineEditable())
	if a.op != "" && lineEditable() {
		changeOnce(catalogEdit{op: a.op, id: row.id, enabled: a.enabled})
	}
}

func (s *settingsDialog) copyLineCard(row memberChoice) {
	if !lineEditable() || !s.leaveCard(true) {
		return
	}
	before := lineIDs(tray.catalog)
	if err := applyChange(catalogEdit{op: "copyLine", id: row.id}); err != nil {
		showError(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
		}
		return
	}
	id := newLineID(before, tray.catalog)
	s.lc.expanded, s.selected[settingsLines], s.lc.reveal = id, id, true
}

// Delete without confirmation, as on the Mac. A draft is simply discarded.
func (s *settingsDialog) trashLineCard(it lineItem) {
	if it.draft >= 0 && it.draft < len(s.lc.drafts) {
		if s.lc.expanded == draftKey(s.lc.drafts[it.draft].serial) {
			s.closeControls()
			s.lc.expanded = ""
		}
		s.lc.drafts = slices.Delete(s.lc.drafts, it.draft, it.draft+1)
		return
	}
	if it.row < 0 || it.row >= len(s.rows) || !lineEditable() {
		return
	}
	row := s.rows[it.row]
	l := tray.catalog.line(row.id)
	if l.id == "" || l.remote {
		return
	}
	if s.lc.expanded == row.id {
		s.closeControls() // discard the input of the line being deleted
	} else if !s.leaveCard(true) {
		return
	}
	op := "removeEndpoint"
	if l.kind == config.LineTypeVPN {
		op = "removeVPN"
	}
	if err := applyChange(catalogEdit{op: op, id: row.id}); err != nil {
		showError(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
		}
		return
	}
	if s.lc.expanded == row.id {
		s.lc.expanded = ""
	}
}

// The account of a saved, usable AnyConnect line lives in the per-line DPAPI
// store, never in the library. The card only opens the existing dialog.
func (s *settingsDialog) accountSelection() systemSelection {
	if s.lc.kind != config.LineTypeVPN || s.lc.lineID == "" || !lineEditable() {
		return systemSelection{}
	}
	for i, l := range tray.catalog.lines {
		if l.id == s.lc.lineID {
			return tray.catalog.accountSelection(memberChoice{id: l.id, ordinal: i + 1}, previewOnly() || tray.previewLocked)
		}
	}
	return systemSelection{}
}
func (s *settingsDialog) accountNote() string {
	if s.lc.kind != config.LineTypeVPN || s.lc.key == "" {
		return ""
	}
	switch sel := s.accountSelection(); {
	case s.lc.lineID == "":
		return "保存线路后可设置账号"
	case previewOnly():
		return "离线示例不保存账号"
	case sel.server == "":
		return "启用线路并填写有效服务器后可设置账号"
	default:
		state := "尚未保存账号"
		if path, err := accountPath(sel.slot()); err == nil {
			if _, err := os.Stat(path); err == nil {
				state = "本机已保存账号"
			}
		}
		return state + " · " + accountNote
	}
}

// cardClick runs after the control's own message has returned, because a
// save rebuilds the controls.
func (s *settingsDialog) cardClick(f int) {
	lc := &s.lc
	if f < 0 || f >= len(lc.fields) {
		return
	}
	switch lc.fields[f].kind {
	case cardSwitch:
		if lc.fields[f].readOnly {
			return
		}
		lc.on[f] = 1 - lc.on[f]
		user32.NewProc("InvalidateRect").Call(lc.hwnds[f], 0, 0)
		if s.draftIndex(lc.key) < 0 && !s.commitCard(f) {
			lc.on[f] = 1 - lc.on[f]
			user32.NewProc("InvalidateRect").Call(lc.hwnds[f], 0, 0)
		}
	case cardAccount:
		if !s.leaveCard(true) {
			return
		}
		// A save above changes the revision the selection is pinned to.
		sel := s.accountSelection()
		if sel.server == "" {
			return
		}
		showLineAccount(sel)
		if settingsWindow == s {
			s.closeControls()
			s.refresh()
		}
	}
}

func (s *settingsDialog) headerPart(i int, x int32) cardPart {
	var r paintRect
	if i < 0 || i >= len(s.lc.items) || !s.lc.items[i].header() || s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
		return partNone
	}
	v, ok := s.itemCard(s.lc.items[i])
	if !ok {
		return partNone
	}
	lay := layoutLineHeader(r.right-r.left, s.scale())
	x -= r.left
	in := func(c [2]int32) bool { return x >= c[0] && x < c[1] }
	switch {
	case v.showTrash && in(lay.trash):
		return partTrash
	case v.showCopy && in(lay.copy):
		return partCopy
	case v.showSwitch && in(lay.toggle):
		return partSwitch
	case !v.draft && in(lay.retest):
		return partRetest
	}
	return partBody
}

func (s *settingsDialog) cardAction(i int, part cardPart) {
	it := s.lc.items[i]
	v, ok := s.itemCard(it)
	if !ok {
		return
	}
	switch part {
	case partBody:
		if v.expandable {
			s.toggleCard(s.itemKey(it))
		}
	case partSwitch:
		if v.canToggle && it.row >= 0 {
			s.toggleLineEnabled(s.rows[it.row])
		}
	case partCopy:
		if v.canCopy && it.row >= 0 {
			s.copyLineCard(s.rows[it.row])
		}
	case partTrash:
		if v.canTrash {
			s.trashLineCard(it)
		}
	case partRetest:
		if v.canRetest && it.row >= 0 {
			s.retestLineCard(s.rows[it.row])
		}
	}
	if settingsWindow == s && !tray.quitting {
		s.refresh()
		refreshTray()
	}
}

// lineCardMouse handles a press and release on the same header part.
func (s *settingsDialog) lineCardMouse(msg uint32, i int, x int32) {
	if msg == 0x201 {
		s.pressedRow, s.lc.pressPart = 0, partNone
		if i >= 0 && s.lc.items[i].header() {
			s.pressedRow, s.lc.pressPart = i+1, s.headerPart(i, x)
		}
		return
	}
	pressed, part := s.pressedRow, s.lc.pressPart
	s.pressedRow, s.lc.pressPart = 0, partNone
	s.busy = true
	defer func() { s.busy = false }()
	if i >= 0 && pressed == i+1 && part != partNone && part == s.headerPart(i, x) {
		s.cardAction(i, part)
		return
	}
	s.checkCardFocus()
}

// cardListMessage handles what the expanded card's controls send to their
// parent list, and Tab from the list into the card.
func (s *settingsDialog) cardListMessage(h uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	lc := &s.lc
	switch msg {
	case 0x133, 0x138: // WM_CTLCOLOREDIT, WM_CTLCOLORSTATIC (read-only edits)
		ink := settingsInk
		if f := s.cardField(l); f >= 0 && lc.fields[f].readOnly {
			ink = settingsMuted
		}
		return editColors(w, ink), true
	case 0x2b: // WM_DRAWITEM from a card button
		return s.paintCardButton(l), true
	case 0x111:
		f := int(w&0xffff) - cardControlFirst
		if l == 0 || f < 0 || f >= len(lc.hwnds) || lc.hwnds[f] != l {
			return 0, false
		}
		switch w >> 16 {
		case 0x100, 3, 6: // EN_SETFOCUS, CBN_SETFOCUS, BN_SETFOCUS
			s.revealField(f)
			s.invalidateCard()
		case 0x200, 4, 7: // EN_KILLFOCUS, CBN_KILLFOCUS, BN_KILLFOCUS
			s.invalidateCard()
			user32.NewProc("PostMessageW").Call(h, cardCheckMessage, 0, 0)
		case 0: // BN_CLICKED
			user32.NewProc("PostMessageW").Call(h, cardClickMessage, uintptr(f), 0)
		}
		return 0, true
	case cardCheckMessage, cardEnterMessage, cardClickMessage:
		if s.busy || !s.current() {
			return 0, true
		}
		s.busy = true
		defer func() { s.busy = false }()
		switch msg {
		case cardCheckMessage:
			// A press on the list is decided on release, by lineCardMouse.
			if capture, _, _ := user32.NewProc("GetCapture").Call(); capture != h {
				s.checkCardFocus()
			}
		case cardEnterMessage:
			s.commitCard(int(w))
		case cardClickMessage:
			s.cardClick(int(w))
		}
		return 0, true
	case 0x87: // WM_GETDLGCODE: take Tab to enter the expanded card
		if l != 0 && len(s.focusable()) > 0 {
			var m struct {
				hwnd    uintptr
				message uint32
				w, l    uintptr
			}
			copyGatewayBytes.Call(uintptr(unsafe.Pointer(&m)), l, unsafe.Sizeof(m))
			if m.message == 0x100 && m.w == 9 && !shiftDown() {
				r, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
				return r | 2, true // DLGC_WANTTAB
			}
		}
	case 0x100:
		if w == 9 && !shiftDown() {
			if f := s.focusable(); len(f) > 0 {
				s.focusField(f[0])
				return 0, true
			}
		}
	}
	return 0, false
}

// cardKeyProc gives the card fields Enter to save, Escape to revert and
// Tab between fields; the card's controls are not direct dialog children.
func cardKeyProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	s := settingsWindow
	def := func() uintptr {
		r, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
		return r
	}
	if s == nil {
		return def()
	}
	f := s.cardField(h)
	if f < 0 {
		return def()
	}
	kind := s.lc.fields[f].kind
	dropped := func() bool {
		if kind != cardChoice {
			return false
		}
		r, _, _ := user32.NewProc("SendMessageW").Call(h, 0x157, 0, 0) // CB_GETDROPPEDSTATE
		return r != 0
	}
	switch msg {
	case 0x87: // WM_GETDLGCODE
		if dropped() {
			return def()
		}
		return def() | 4 // DLGC_WANTALLKEYS
	case 0x100: // WM_KEYDOWN
		if dropped() {
			break
		}
		list := s.ctrl(prefsRows)
		switch w {
		case 9:
			order := s.focusable()
			at := slices.Index(order, f)
			switch {
			case shiftDown() && at <= 0:
				user32.NewProc("SetFocus").Call(list)
			case shiftDown():
				s.focusField(order[at-1])
			case at >= 0 && at+1 < len(order):
				s.focusField(order[at+1])
			default:
				next, _, _ := user32.NewProc("GetNextDlgTabItem").Call(s.hwnd, list, 0)
				user32.NewProc("SetFocus").Call(next)
			}
			return 0
		case 0xd:
			if kind == cardSwitch || kind == cardAccount {
				user32.NewProc("SendMessageW").Call(h, 0xf5, 0, 0) // BM_CLICK
			} else {
				user32.NewProc("PostMessageW").Call(list, cardEnterMessage, uintptr(f), 0)
			}
			return 0
		case 0x1b:
			s.revertCard()
			user32.NewProc("SetFocus").Call(list)
			return 0
		}
	case 0x102: // WM_CHAR: no beep or tab character for the handled keys
		if !dropped() && (w == 9 || w == 0xd || w == 0xa || w == 0x1b) {
			return 0
		}
	case 0x20a: // WM_MOUSEWHEEL scrolls the list, never a closed combo's value
		if kind == cardChoice && !dropped() {
			r, _, _ := user32.NewProc("SendMessageW").Call(s.ctrl(prefsRows), uintptr(msg), w, l)
			return r
		}
	case 0xf: // WM_PAINT: a hint in an empty, unfocused field
		r := def()
		cue := s.lc.fields[f].cue
		if cue == "" || (kind != cardText && kind != cardSecret && kind != cardNumber) {
			return r
		}
		if n, _, _ := user32.NewProc("GetWindowTextLengthW").Call(h); n != 0 {
			return r
		}
		if focus, _, _ := user32.NewProc("GetFocus").Call(); focus == h {
			return r
		}
		dc, _, _ := user32.NewProc("GetDC").Call(h)
		if dc == 0 {
			return r
		}
		defer user32.NewProc("ReleaseDC").Call(h, dc)
		var c paintRect
		user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&c)))
		c.left += 2
		panelLabel(dc, c, panelCue, cue, 0, 13, 400, s.scale())
		return r
	}
	return def()
}

// paintCardButton draws the MagicDNS switch and the account button.
func (s *settingsDialog) paintCardButton(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var it settingsDrawItem
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&it)), ptr, unsafe.Sizeof(it))
	f := int(it.id) - cardControlFirst
	if f < 0 || f >= len(s.lc.fields) {
		return 0
	}
	settingsFill(it.dc, it.r, settingsCard)
	if s.lc.fields[f].kind == cardAccount {
		return it.button(settingsCard, false, false)
	}
	w, h := int(it.r.right-it.r.left), int(it.r.bottom-it.r.top)
	if w <= 0 || h <= 0 {
		return 1
	}
	u := s.scale()
	tile := panelTile(w, h, panelCard)
	if it.keyboardFocus() {
		tile.panelBox(float64(h)/2, 1.5, panelCard, panelAccent)
	}
	tile.toggleArt(4*u, float64(h)/2, u, s.lc.on[f] == 1, it.state&4 == 0, panelCard)
	tile.dc = it.dc
	tile.flushAt(it.r.left, it.r.top)
	return 1
}

// paintLineItem draws one item of the 线路 page.
func (s *settingsDialog) paintLineItem(it settingsDrawItem) uintptr {
	dc, r := it.dc, it.r
	settingsFill(dc, r, settingsCanvas)
	n := int(it.index)
	lc := &s.lc
	if n < 0 || n >= len(lc.items) {
		return 1
	}
	item := lc.items[n]
	v, ok := s.itemCard(item)
	if !ok {
		return 1
	}
	key := s.itemKey(item)
	expanded := key != "" && key == lc.key
	u := s.scale()
	at := func(f float64) int32 { return int32(f*u + .5) }
	if item.header() {
		return s.paintLineHeader(dc, r, n, v, expanded, it.keyboardFocus(), u)
	}
	footer := item.field >= len(lc.fields)
	if footer {
		r.bottom -= (r.bottom - r.top) / 10
	}
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if w <= 0 || h <= 0 {
		return 1
	}
	tile := panelTile(w, h, panelPaper)
	tile.cardSegment(9*u, 1, panelCard, panelEdge, false, footer)
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	lab, ctl := layoutLineField(r.right-r.left, u)
	if footer {
		text, danger := lineCardFooter(lc.kind, s.draftIndex(lc.key) >= 0, lc.lock, lc.err)
		ink := uint32(panelMuted)
		if danger {
			ink = panelDanger
		}
		wrapLabel(dc, paintRect{r.left + lab[0], r.top + at(4), r.right - at(22), r.bottom - at(2)}, ink, text, 11, u)
		return 1
	}
	f := lc.fields[item.field]
	panelLabel(dc, paintRect{r.left + lab[0], r.top, r.left + lab[1], r.top + at(36)}, panelMuted, f.label, 0, 12, 400, u)
	box := s.frameRect(r)
	switch f.kind {
	case cardText, cardNumber, cardSecret:
		edge, stroke, fill := panelEdge, 1., panelCard
		if focus, _, _ := user32.NewProc("GetFocus").Call(); focus != 0 && focus == lc.hwnds[item.field] && !f.readOnly {
			edge, stroke = panelAccent, 1.5
		}
		if f.readOnly {
			fill = panelCardShade
		}
		panelRect(dc, box, panelCard, fill, edge, 6*u, stroke)
	case cardInsecure:
		sw := panelTile(int(at(40)), int(at(24)), panelCard)
		sw.toggleArt(2*u, 12*u, u, f.selected == 1, false, panelCard)
		sw.dc = dc
		sw.flushAt(r.left+ctl[0], r.top+at(6))
		wrapLabel(dc, paintRect{r.left + ctl[0] + at(48), r.top + at(6), r.left + ctl[1], r.bottom - at(2)}, panelMuted, f.note, 11, u)
	case cardSwitch:
		panelLabel(dc, paintRect{r.left + ctl[0] + at(54), r.top, r.left + ctl[1], r.top + at(36)}, panelMuted, f.note, 0, 11, 400, u)
	case cardAccount:
		wrapLabel(dc, paintRect{r.left + ctl[0] + at(108), r.top + at(4), r.left + ctl[1], r.bottom - at(2)}, panelMuted, lc.account, 11, u)
	}
	return 1
}

func (s *settingsDialog) paintLineHeader(dc uintptr, r paintRect, n int, v lineCard, expanded, focus bool, u float64) uintptr {
	h := r.bottom - r.top
	r.top += h / 16
	if !expanded {
		r.bottom -= h / 16
	}
	w := r.right - r.left
	if w <= 0 || r.bottom <= r.top {
		return 1
	}
	cur := s.rowIndex(s.send(prefsRows, 0x188, 0, 0))
	selected := !expanded && cur >= 0 && n < len(s.lc.items) && s.lc.items[n].row == cur
	hover := s.hoverRow == n+1
	fill, edge, stroke := panelCard, panelEdge, 1.
	if hover {
		fill, edge = panelHover, panelHoverEdge
	}
	if selected {
		fill, edge = panelSelection, panelSelectionEdge
	}
	if focus {
		stroke, edge = 2, panelAccent
	}
	tile := panelTile(int(w), int(r.bottom-r.top), panelPaper)
	if !expanded && !selected && !hover {
		tile.panelRows(9*u, stroke, edge, cardSurface)
	} else {
		tile.cardSegment(9*u, stroke, fill, edge, true, !expanded)
	}
	lay := layoutLineHeader(w, u)
	cy := float64(tile.h) / 2
	ink, muted := uint32(panelInk), uint32(panelMuted)
	if !v.enabled {
		ink, muted = blend(panelInk, fill, .45), blend(panelMuted, fill, .35)
	}
	dim := func(c uint32, on bool) uint32 {
		if on {
			return c
		}
		return blend(c, fill, .55)
	}
	center := func(c [2]int32, size float64) float64 { return float64(c[0]+c[1])/2 - size*u/2 }
	switch {
	case v.expandable:
		icon := symbolNext
		if expanded {
			icon = symbolDown
		}
		tile.symbol(icon, center(lay.chevron, 14), cy-7*u, 14*u, muted, fill)
	case v.locked:
		tile.symbol(symbolLock, center(lay.chevron, 15), cy-7.5*u, 15*u, muted, fill)
	}
	if v.showSwitch {
		tile.toggleArt(center(lay.toggle, 36), cy, u, v.enabled, v.canToggle, fill)
	}
	if v.showCopy {
		tile.symbol(symbolCopy, center(lay.copy, 16), cy-8*u, 16*u, dim(panelMuted, v.canCopy), fill)
	}
	if v.showTrash {
		tile.symbol(symbolTrash, center(lay.trash, 16), cy-8*u, 16*u, dim(panelMuted, v.canTrash), fill)
	}
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	col := func(c [2]int32) paintRect { return paintRect{r.left + c[0], r.top, r.left + c[1], r.bottom} }
	if v.running {
		lay = lay.withStatus(u)
		st := col(lay.status)
		paintIconGlyph(dc, paintRect{st.left, st.top, st.left + int32(18*u+.5), st.bottom}, panelSuccess, '\ue930', u) // CompletedSolid
		panelLabel(dc, paintRect{st.left + int32(20*u+.5), st.top, st.right, st.bottom}, panelSuccess, "运行中", 0, 11, 500, u)
	}
	panelLabel(dc, col(lay.name), ink, v.name, 0, 14, 500, u)
	panelLabel(dc, col(lay.info), muted, v.info, 0, 12, 400, u)
	if v.latency != "" {
		lat := muted
		if v.latencyBad {
			lat = panelDanger
		}
		panelLabel(dc, col(lay.latency), lat, v.latency, 2, 12, 400, u)
	}
	if !v.draft {
		paintIconGlyph(dc, col(lay.retest), dim(panelMuted, v.canRetest), '\ue72c', u) // Refresh
	}
	panelLabel(dc, col(lay.protocol), muted, v.protocol, 2, 12, 400, u)
	panelLabel(dc, col(lay.source), muted, v.source, 2, 12, 400, u)
	return 1
}

func wrapLabel(dc uintptr, r paintRect, ink uint32, text string, pt int, u float64) {
	if text == "" || r.right <= r.left || r.bottom <= r.top {
		return
	}
	face := cachedFace([3]int{int(float64(pt)*u + .5), 400, 0}, "Microsoft YaHei UI")
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
	defer gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, colorRef(ink))
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(uiText(text)))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0xa810) // WORDBREAK|NOPREFIX|EDITCONTROL|END_ELLIPSIS
}

// measureItem sizes the list items: cards on 线路 and 场景, uniform rows
// elsewhere.
func (s *settingsDialog) measureItem(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var m struct {
		kind, id, item, width, height uint32
		data                          uintptr
	}
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&m)), ptr, unsafe.Sizeof(m))
	if m.id != prefsRows {
		return 0
	}
	m.height = uint32(54 * s.dpiOr96() / 96)
	if s.linesShown() && int(m.item) < len(s.lc.heights) {
		m.height = uint32(s.lc.heights[m.item])
	}
	if s.scenesShown() && int(m.item) < len(s.sc.heights) {
		m.height = uint32(s.sc.heights[m.item])
	}
	copyGatewayBytes.Call(ptr, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
	return 1
}

// retestLineCard is ↻ on one card: the standalone test, or a test through
// the running connection for a line only it can reach.
func (s *settingsDialog) retestLineCard(row memberChoice) {
	if testThroughEngine([]memberChoice{row}) > 0 {
		return
	}
	key := latencyControl{group: "settings-retest", line: row.id}
	if _, _, running := latencyRunning(key); running {
		return
	}
	toggleLatency(key, []memberChoice{row})
}
