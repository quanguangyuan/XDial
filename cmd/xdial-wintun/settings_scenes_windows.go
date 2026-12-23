package main

import (
	"errors"
	"slices"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Settings → 场景 shows Mac-style cards in the owner-drawn list, like 线路:
// a header item per scene and, for the one expanded card, one item per row.
// Only the name and the 添加 SSID field are native edit controls, children
// of the list; pickers, chips and buttons are painted and open menus.
const sceneControlFirst = 740 // the name field, then 添加 SSID

// Only the tray UI thread touches this state, under the settings guard.
type sceneCardsPage struct {
	items     []sceneItem
	heights   []int32
	heads     []sceneCardHead // per visible row
	expanded  string          // scene ID
	shown     bool            // the last refresh showed this page
	reveal    bool            // scroll the expanded card into view
	focus     int             // 1 name, 2 添加 SSID: focus after the next refresh
	pressPart scenePart
	top       int

	// Saved Wi-Fi names and regions, read once per library revision.
	match    sceneMatches
	matchRev [32]byte
	matchDir string
	matchOK  bool

	// The expanded card and its two edit controls. Retained across
	// refreshes while the same card stays open on the same revision.
	key       string
	rev       [32]byte
	editable  bool
	hwnds     [2]uintptr
	ssidDraft string
	err, info string

	// The current Wi-Fi name, read only when the user asks for it.
	wifi       string
	wifiDenied bool
}

func sceneEditable() bool { return tray.canEdit() }
func (s *settingsDialog) scenesShown() bool {
	return s.general == generalNone && s.page == settingsScenes
}

// sceneLatency is the latency shown after a line in a picker; failed
// selects the danger colour.
func sceneLatency(id string) (string, bool) {
	t := lineLatencyText(id)
	return t, latencyFailed(t)
}

func (s *settingsDialog) sceneHead(it sceneItem) (sceneCardHead, bool) {
	if it.row < 0 || it.row >= len(s.sc.heads) {
		return sceneCardHead{}, false
	}
	v := s.sc.heads[it.row]
	return v, v.id != ""
}

// sceneReadOnly reports whether the open card only shows its values.
func (s *settingsDialog) sceneReadOnly() bool {
	return !s.sc.editable || tray.catalog.mappings[s.sc.key].remote
}

func (s *settingsDialog) loadSceneMatches() {
	sp := &s.sc
	if sp.matchOK && sp.matchRev == tray.catalog.revision && sp.matchDir == tray.options.dir {
		return
	}
	// Remember only a successful read, so a transient failure is retried.
	sp.match, sp.matchOK = sceneMatches{}, false
	lib, err := currentLibrary()
	if err != nil {
		return
	}
	p, err := tray.catalog.policy(lib)
	if err != nil {
		return
	}
	sp.match, sp.matchOK = sceneMatchesOf(p), true
	sp.matchRev, sp.matchDir = tray.catalog.revision, tray.options.dir
}

// fillSceneItems adds the items of the visible rows and returns the list
// index of the selected row's header.
func (s *settingsDialog) fillSceneItems(rows []memberChoice) int {
	sp := &s.sc
	s.loadSceneMatches()
	at := -1
	if sp.expanded != "" {
		at = slices.IndexFunc(rows, func(r memberChoice) bool { return r.id == sp.expanded })
	}
	key := ""
	if at >= 0 {
		key = sp.expanded
	}
	editable := sceneEditable()
	if key != sp.key || sp.rev != tray.catalog.revision || sp.editable != editable || (key != "" && sp.hwnds[0] == 0) {
		if key != "" && key == sp.key {
			s.stashSceneInput()
		} else {
			sp.ssidDraft, sp.err, sp.info = "", "", ""
		}
		s.destroySceneControls()
		sp.key, sp.rev, sp.editable = key, tray.catalog.revision, editable
	}
	ssids, bindings := 0, 0
	if key != "" {
		ssids, bindings = len(sp.match.ssids[key]), len(tray.catalog.mappings[key].bindings)
	}
	sp.items = sceneItems(len(rows), at, ssids, bindings)
	note, _ := tray.catalog.sceneNote(key, editable, sp.err, sp.info)
	sp.heights = make([]int32, len(sp.items))
	index := 0
	for i, it := range sp.items {
		sp.heights[i] = int32(uintptr(sceneItemHeight(it.kind, note != "")) * s.dpiOr96() / 96)
		label := ""
		switch it.kind {
		case sceneHeaderItem:
			label = "  " + strconv.Itoa(rows[it.row].ordinal) + ".   " + rows[it.row].label
			if rows[it.row].id == s.selected[settingsScenes] {
				index = i
			}
		case sceneNameItem:
			label = "名称"
		case sceneSSIDItem:
			label = sp.match.ssids[key][it.index]
		case sceneSSIDAddItem:
			label = "添加 SSID"
		case sceneBindingItem:
			label = tray.catalog.sceneRuleName(tray.catalog.mappings[key].bindings[it.index].rule)
		case sceneOtherItem:
			label = "其他流量"
		case sceneAddRuleItem:
			label = "添加规则"
		case sceneFooterItem:
			label = note
		}
		if s.addString(prefsRows, label) != i {
			s.send(prefsRows, 0x184, 0, 0)
			sp.items, sp.heights = nil, nil
			return 0
		}
	}
	return index
}

// buildSceneHeads projects the header of each visible row. A scene search
// keeps its coverage in place of the rule count, as the old rows did.
func (s *settingsDialog) buildSceneHeads(rows []memberChoice) {
	sp := &s.sc
	filtered := s.sceneTarget != "" || s.search.line.id != ""
	sp.heads = make([]sceneCardHead, len(rows))
	names := map[string]int{}
	for i, row := range rows {
		v, ok := tray.catalog.sceneCardHead(row, sceneEditable(), sp.match.ssids[row.id])
		if !ok {
			continue
		}
		if filtered && i < len(s.cards) && s.cards[i].detail != "" {
			v.rules = s.cards[i].detail
		}
		sp.heads[i] = v
		names[v.name]++
	}
	for i, v := range sp.heads {
		if v.id != "" && names[v.name] > 1 {
			sp.heads[i].name = "#" + strconv.Itoa(rows[i].ordinal) + "  " + v.name
		}
	}
}

// After the list is rebuilt: restore the scroll position, create the two
// controls of the expanded card and place them over their items.
func (s *settingsDialog) settleSceneItems(top int, wasShown bool) {
	sp := &s.sc
	if wasShown && top > 0 && top < len(sp.items) {
		s.send(prefsRows, 0x197, uintptr(top), 0) // LB_SETTOPINDEX
	}
	if sp.key != "" && sp.hwnds[0] == 0 {
		s.createSceneControls()
	}
	if sp.reveal {
		sp.reveal = false
		if i := slices.IndexFunc(sp.items, func(it sceneItem) bool { return it.kind == sceneFooterItem }); i >= 0 {
			s.revealItem(i)
		}
		if i := slices.IndexFunc(sp.items, func(it sceneItem) bool {
			return it.kind == sceneHeaderItem && it.row < len(sp.heads) && sp.heads[it.row].id == sp.key
		}); i >= 0 {
			s.revealItem(i)
		}
	}
	s.placeSceneControls()
	if f := sp.focus; f > 0 {
		sp.focus = 0
		if h := sp.hwnds[f-1]; h != 0 {
			s.revealSceneField(f - 1)
			user32.NewProc("SetFocus").Call(h)
			user32.NewProc("SendMessageW").Call(h, 0xb1, 0, ^uintptr(0)) // EM_SETSEL all
		}
	}
}

// dropSceneCards leaves the 场景 page. The expanded card stays for when
// the user returns; its controls do not.
func (s *settingsDialog) dropSceneCards() {
	s.closeSceneControls()
	s.sc.items, s.sc.heights, s.sc.shown = nil, nil, false
}

func (s *settingsDialog) closeSceneControls() {
	s.destroySceneControls()
	s.sc.key = ""
}

func (s *settingsDialog) destroySceneControls() {
	for i, h := range s.sc.hwnds {
		if h != 0 {
			user32.NewProc("DestroyWindow").Call(h)
		}
		s.sc.hwnds[i] = 0
	}
}

// stashSceneInput keeps the typed Wi-Fi name and the focused field while
// a save rebuilds the controls of the same card.
func (s *settingsDialog) stashSceneInput() {
	sp := &s.sc
	if h := sp.hwnds[1]; h != 0 {
		if v, ok := formText(h); ok {
			sp.ssidDraft = v
		}
	}
	focus, _, _ := user32.NewProc("GetFocus").Call()
	if f := s.sceneField(focus); f >= 0 && sp.focus == 0 {
		sp.focus = f + 1
	}
}

var sceneKeyCallback = windows.NewCallback(sceneKeyProc)

func (s *settingsDialog) createSceneControls() {
	sp := &s.sc
	sc := tray.catalog.scene(sp.key)
	if sc.id == "" {
		return
	}
	list := s.ctrl(prefsRows)
	instance, _, _ := user32.NewProc("GetWindowLongPtrW").Call(s.hwnd, ^uintptr(5)) // GWLP_HINSTANCE
	font := cachedFace([3]int{int(13*s.scale() + .5), 400, 0}, "Microsoft YaHei UI")
	for f, text := range []string{sc.name, sp.ssidDraft} {
		style := uintptr(0x40010080) // WS_CHILD | WS_TABSTOP | ES_AUTOHSCROLL
		if s.sceneReadOnly() {
			style |= 0x800 // ES_READONLY
		}
		h, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(text))), style, 0, 0, 0, 0, list, uintptr(sceneControlFirst+f), instance, 0)
		if h == 0 {
			continue
		}
		limit := uintptr(256)
		if f == 1 {
			limit = 32 // a Wi-Fi name has at most 32 bytes
		}
		user32.NewProc("SendMessageW").Call(h, 0x30, font, 0)  // WM_SETFONT
		user32.NewProc("SendMessageW").Call(h, 0xc5, limit, 0) // EM_LIMITTEXT
		lineListControls.NewProc("SetWindowSubclass").Call(h, sceneKeyCallback, 3, 0)
		sp.hwnds[f] = h
	}
}

// sceneFieldFrame is the painted frame of the name or 添加 SSID field.
func (s *settingsDialog) sceneFieldFrame(r paintRect, kind sceneItemKind) paintRect {
	u := s.scale()
	at := func(v float64) int32 { return int32(v*u + .5) }
	l := layoutSceneBody(r.right-r.left, u)
	cols := l.field
	if kind == sceneSSIDAddItem {
		cols = l.ssidField
	}
	return paintRect{r.left + cols[0], r.top + at(7), r.left + cols[1], r.top + at(33)}
}

// Controls outside the visible items are clipped by the list itself.
func (s *settingsDialog) placeSceneControls() {
	sp := &s.sc
	u := s.scale()
	at := func(v float64) int32 { return int32(v*u + .5) }
	for i, it := range sp.items {
		f := -1
		switch it.kind {
		case sceneNameItem:
			f = 0
		case sceneSSIDAddItem:
			f = 1
		}
		if f < 0 || sp.hwnds[f] == 0 {
			continue
		}
		var r paintRect
		if s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
			continue
		}
		box := s.sceneFieldFrame(r, it.kind)
		box = paintRect{box.left + at(9), box.top + at(5), box.right - at(9), box.bottom - at(4)}
		user32.NewProc("SetWindowPos").Call(sp.hwnds[f], 0, uintptr(box.left), uintptr(box.top), uintptr(max(0, box.right-box.left)), uintptr(max(0, box.bottom-box.top)), 0x54) // NOZORDER|NOACTIVATE|SHOWWINDOW
	}
	sp.top = s.send(prefsRows, 0x18e, 0, 0)
}

func (s *settingsDialog) sceneField(h uintptr) int {
	if h == 0 {
		return -1
	}
	return slices.Index(s.sc.hwnds[:], h)
}

func (s *settingsDialog) revealSceneField(f int) {
	kind := sceneNameItem
	if f == 1 {
		kind = sceneSSIDAddItem
	}
	if i := slices.IndexFunc(s.sc.items, func(it sceneItem) bool { return it.kind == kind }); i >= 0 {
		before := s.send(prefsRows, 0x18e, 0, 0)
		s.revealItem(i)
		if s.send(prefsRows, 0x18e, 0, 0) != before {
			s.placeSceneControls()
			s.invalidateCard()
		}
	}
}

// sceneApply saves one edit of the open card. A rejected edit is shown in
// red inside the card instead of a message box, like the Mac SSID error.
func (s *settingsDialog) sceneApply(e catalogEdit) bool {
	sp := &s.sc
	if !s.current() {
		sp.err = errChanged.Error()
		return false
	}
	if !sceneEditable() {
		sp.err = errLocked.Error()
		return false
	}
	if err := applyChange(e); err != nil {
		sp.err = err.Error()
		if errors.Is(err, errChanged) {
			reloadCatalog()
		}
		return false
	}
	sp.err, sp.info = "", ""
	return true
}

// sceneChange saves a header action, which has no card to show an error in.
func (s *settingsDialog) sceneChange(e catalogEdit) bool {
	if !s.current() || !sceneEditable() {
		return false
	}
	if err := applyChange(e); err != nil {
		showError(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
		}
		return false
	}
	return true
}

// commitSceneName saves the name field when it changed, as the Mac does on
// Enter or focus loss. A save refreshes the page, so the caller continues
// on the new revision. It returns false when the model rejects the name.
func (s *settingsDialog) commitSceneName() bool {
	sp := &s.sc
	h := sp.hwnds[0]
	if sp.key == "" || h == 0 || s.sceneReadOnly() {
		return true
	}
	v, ok := formText(h)
	if !ok {
		return false
	}
	e, changed := sceneNameEdit(tray.catalog.scene(sp.key), v)
	if !changed {
		return true
	}
	if !s.sceneApply(e) {
		return false
	}
	if settingsWindow == s && !tray.quitting {
		s.refresh()
	}
	return true
}

// checkSceneFocus commits the name once it lost the focus. A save
// refreshes by itself; a new error is shown in the card.
func (s *settingsDialog) checkSceneFocus() {
	sp := &s.sc
	if sp.hwnds[0] == 0 {
		return
	}
	if focus, _, _ := user32.NewProc("GetFocus").Call(); focus == sp.hwnds[0] {
		return
	}
	err := sp.err
	if !s.commitSceneName() && err != sp.err && settingsWindow == s && !tray.quitting {
		s.refresh()
	}
}

// leaveSceneCard commits the name before the card closes. With strict, a
// rejected name keeps the card open; otherwise the input is discarded.
func (s *settingsDialog) leaveSceneCard(strict bool) bool {
	if s.sc.key == "" || s.sc.hwnds[0] == 0 || s.commitSceneName() {
		return true
	}
	if strict {
		return false
	}
	s.sc.err = ""
	s.closeSceneControls()
	return true
}

func (s *settingsDialog) toggleSceneCard(id string) {
	sp := &s.sc
	open := sp.expanded == id
	if !s.leaveSceneCard(true) {
		return
	}
	sp.err, sp.info = "", ""
	if open {
		sp.expanded = ""
		return
	}
	sp.expanded, sp.reveal = id, true
	s.selected[settingsScenes] = id
}

// addSceneCard is the Mac 添加场景: a blank scene on Direct, saved at once
// and opened with its name selected.
func (s *settingsDialog) addSceneCard() {
	if !sceneEditable() || !s.leaveSceneCard(true) {
		return
	}
	e, ok := tray.catalog.sceneBlank()
	if !ok {
		return
	}
	before := sceneIDs(tray.catalog)
	if !s.sceneChange(e) {
		return
	}
	if id := newSceneID(before, tray.catalog); id != "" {
		s.sc.expanded, s.selected[settingsScenes], s.sc.reveal, s.sc.focus = id, id, true, 1
	}
}

// copySceneCard duplicates a scene as the Mac does, without its Wi-Fi
// names, and opens the copy.
func (s *settingsDialog) copySceneCard(id string) {
	if !sceneEditable() || !s.leaveSceneCard(true) {
		return
	}
	c := tray.catalog
	sc := c.scene(id)
	if sc.id == "" {
		return
	}
	before := sceneIDs(c)
	if !s.sceneChange(catalogEdit{op: "copyScene", id: id, name: c.sceneCopyName(sc.name)}) {
		return
	}
	if n := newSceneID(before, tray.catalog); n != "" {
		s.sc.expanded, s.selected[settingsScenes], s.sc.reveal = n, n, true
	}
}

// trashSceneCard keeps the existing confirmation of the F2 deletion.
func (s *settingsDialog) trashSceneCard(id string) {
	if !sceneEditable() {
		return
	}
	if s.sc.key == id {
		s.closeSceneControls() // discard the input of the scene being deleted
	} else if !s.leaveSceneCard(true) {
		return
	}
	reviewSceneRemoval(tray.catalog, id, func(body string) bool { return message("删除场景", body, 0x134) }, changeOnce)
	if tray.catalog.scene(id).id == "" && s.sc.expanded == id {
		s.sc.expanded = ""
	}
}

func (s *settingsDialog) addSceneSSID(text string) {
	sp := &s.sc
	e, ok, err := tray.catalog.sceneSSIDEdit(sp.match, sp.key, text, true)
	if err != nil {
		sp.err = err.Error()
		return
	}
	if ok && !s.sceneApply(e) {
		return
	}
	sp.ssidDraft = ""
	if h := sp.hwnds[1]; h != 0 {
		user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(wide(""))))
	}
}

// readSceneWifi reads the connected Wi-Fi name once, at the user's request.
func (s *settingsDialog) readSceneWifi() {
	sp := &s.sc
	r := connectedWifi()
	sp.wifi, sp.wifiDenied, sp.info = r.name, r.denied, ""
	if r.name == "" && !r.denied {
		sp.info = "未读到 Wi-Fi"
	}
}

func (s *settingsDialog) scenePartAt(i int, x int32) scenePart {
	sp := &s.sc
	var r paintRect
	if i < 0 || i >= len(sp.items) || s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
		return scenePartNone
	}
	it := sp.items[i]
	v, ok := s.sceneHead(it)
	if !ok {
		return scenePartNone
	}
	x -= r.left
	if it.kind == sceneHeaderItem {
		return sceneHeadPart(layoutSceneHead(r.right-r.left, s.scale(), 0, 0), x, v)
	}
	if v.id != sp.key {
		return scenePartNone
	}
	return sceneBodyPart(it.kind, layoutSceneBody(r.right-r.left, s.scale()), x)
}

// sceneCardMouse handles a press and release on the same part.
func (s *settingsDialog) sceneCardMouse(msg uint32, i int, x int32) {
	sp := &s.sc
	if msg == 0x201 {
		s.pressedRow, sp.pressPart = 0, scenePartNone
		if i >= 0 {
			s.pressedRow, sp.pressPart = i+1, s.scenePartAt(i, x)
		}
		return
	}
	pressed, part := s.pressedRow, sp.pressPart
	s.pressedRow, sp.pressPart = 0, scenePartNone
	s.busy = true
	defer func() { s.busy = false }()
	if i >= 0 && pressed == i+1 && part != scenePartNone && part == s.scenePartAt(i, x) {
		s.sceneAction(i, part)
		return
	}
	s.checkSceneFocus()
}

func (s *settingsDialog) sceneAction(i int, part scenePart) {
	it := s.sc.items[i]
	v, ok := s.sceneHead(it)
	if !ok {
		return
	}
	switch part {
	case scenePartToggle:
		s.toggleSceneCard(v.id)
	case scenePartCopy:
		if v.canCopy {
			s.copySceneCard(v.id)
		}
	case scenePartTrash:
		if v.canTrash {
			s.trashSceneCard(v.id)
		}
	default:
		// A pending name is saved first. That refreshes the page but does
		// not change its rows, so the clicked row is still at i.
		s.commitSceneName()
		if i < len(s.sc.items) && s.sc.items[i] == it && s.sc.key == v.id && s.current() {
			s.sceneBodyAction(it, part)
		}
	}
	if settingsWindow == s && !tray.quitting {
		s.refresh()
		refreshTray()
	}
}

func (s *settingsDialog) sceneBodyAction(it sceneItem, part scenePart) {
	sp := &s.sc
	c := tray.catalog
	key := sp.key
	sc := c.scene(key)
	if sc.id == "" {
		return
	}
	editable := !s.sceneReadOnly() && sceneEditable()
	choose := func(items []menuItem) int {
		n := pickForWindow(s.hwnd, items)
		if n < 0 || !s.current() || tray.catalog.revision != c.revision {
			return -1
		}
		return n
	}
	switch part {
	case scenePartIcon:
		if !editable {
			return
		}
		items, keys := sceneIconMenu(sc)
		if n := choose(items); n >= 0 {
			if e, ok := sceneIconPick(sc, keys, n); ok {
				s.sceneApply(e)
			}
		}
	case scenePartLink:
		_, action := sceneWifiLink(sp.wifi, sp.wifiDenied)
		switch action {
		case sceneWifiUse:
			if editable {
				s.addSceneSSID(sp.wifi)
			}
		case sceneWifiLocation:
			sp.wifiDenied = false
			openLocationSettings()
		default:
			s.readSceneWifi()
		}
	case scenePartRemoveSSID:
		names := sp.match.ssids[key]
		if !editable || it.index >= len(names) {
			return
		}
		if e, ok, err := c.sceneSSIDEdit(sp.match, key, names[it.index], false); err == nil && ok {
			s.sceneApply(e)
		}
	case scenePartAddSSID:
		if h := sp.hwnds[1]; editable && h != 0 {
			if text, ok := formText(h); ok {
				s.addSceneSSID(text)
			}
		}
	case scenePartHandle:
		if !editable {
			return
		}
		if n := choose(c.sceneMoveMenu(key, it.index)); n >= 0 {
			if e, ok := c.sceneBindingMove(key, it.index, n); ok {
				s.sceneApply(e)
			}
		}
	case scenePartPicker:
		if !editable {
			return
		}
		keep := sc.defaultID
		if it.kind == sceneBindingItem {
			b, ok := c.sceneBinding(key, it.index)
			if !ok {
				return
			}
			keep = b.line
		} else if sc.subscriptionDefault {
			return
		}
		items, ids := c.sceneOutletMenu(keep, func(id string) string { t, _ := sceneLatency(id); return t })
		n := choose(items)
		if n < 0 || ids[n] == "" {
			return
		}
		var e catalogEdit
		var ok bool
		if it.kind == sceneBindingItem {
			e, ok = c.sceneBindingLine(key, it.index, ids[n])
		} else {
			e, ok = c.sceneDefaultEdit(key, ids[n])
		}
		if ok {
			s.sceneApply(e)
		}
	case scenePartRemove:
		if e, ok := c.sceneBindingRemoval(key, it.index); ok && editable {
			s.sceneApply(e)
		}
	case scenePartAddRule:
		if !editable || c.sceneOrderFixed(key) {
			return
		}
		items, ids := c.sceneRuleMenu(key)
		if n := choose(items); n >= 0 && ids[n] != "" {
			if e, ok := c.sceneAddBinding(key, ids[n]); ok {
				s.sceneApply(e)
			}
		}
	}
}

// sceneListMessage handles what the card's two fields send to their parent
// list, and Tab from the list into the name field.
func (s *settingsDialog) sceneListMessage(h uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	sp := &s.sc
	switch msg {
	case 0x133, 0x138: // WM_CTLCOLOREDIT, WM_CTLCOLORSTATIC (read-only edits)
		if s.sceneField(l) < 0 {
			return 0, false
		}
		ink := settingsInk
		if s.sceneReadOnly() {
			ink = settingsMuted
		}
		return editColors(w, ink), true
	case 0x111:
		f := int(w&0xffff) - sceneControlFirst
		if l == 0 || f < 0 || f >= len(sp.hwnds) || sp.hwnds[f] != l {
			return 0, false
		}
		switch w >> 16 {
		case 0x100: // EN_SETFOCUS
			s.revealSceneField(f)
			s.invalidateCard()
		case 0x200: // EN_KILLFOCUS
			s.invalidateCard()
			user32.NewProc("PostMessageW").Call(h, cardCheckMessage, 0, 0)
		}
		return 0, true
	case cardCheckMessage, cardEnterMessage, cardClickMessage:
		if s.busy || !s.current() {
			return 0, true
		}
		s.busy = true
		defer func() { s.busy = false }()
		if msg == cardClickMessage { // Escape cleared an error
			s.refresh()
			return 0, true
		}
		if msg == cardCheckMessage {
			// A press on the list is decided on release, by sceneCardMouse.
			if capture, _, _ := user32.NewProc("GetCapture").Call(); capture != h {
				s.checkSceneFocus()
			}
			return 0, true
		}
		if w == 0 {
			s.commitSceneName()
			sp.focus = 1
		} else if hw := sp.hwnds[1]; hw != 0 && !s.sceneReadOnly() {
			if text, ok := formText(hw); ok {
				s.addSceneSSID(text)
			}
			sp.focus = 2
		}
		if settingsWindow == s && !tray.quitting {
			s.refresh()
			refreshTray()
		}
		return 0, true
	case 0x87: // WM_GETDLGCODE: take Tab to enter the expanded card
		if l != 0 && sp.hwnds[0] != 0 {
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
		if w == 9 && !shiftDown() && sp.hwnds[0] != 0 {
			s.revealSceneField(0)
			user32.NewProc("SetFocus").Call(sp.hwnds[0])
			return 0, true
		}
	}
	return 0, false
}

// sceneKeyProc gives the two fields Enter to save or add, Escape to revert
// and Tab between them; they are not direct dialog children.
func sceneKeyProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	s := settingsWindow
	def := func() uintptr {
		r, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
		return r
	}
	if s == nil {
		return def()
	}
	f := s.sceneField(h)
	if f < 0 {
		return def()
	}
	sp := &s.sc
	switch msg {
	case 0x87: // WM_GETDLGCODE
		return def() | 4 // DLGC_WANTALLKEYS
	case 0x100: // WM_KEYDOWN
		list := s.ctrl(prefsRows)
		switch w {
		case 9:
			switch {
			case shiftDown() && f == 0:
				user32.NewProc("SetFocus").Call(list)
			case shiftDown():
				s.revealSceneField(0)
				user32.NewProc("SetFocus").Call(sp.hwnds[0])
			case f == 0 && sp.hwnds[1] != 0:
				s.revealSceneField(1)
				user32.NewProc("SetFocus").Call(sp.hwnds[1])
			default:
				next, _, _ := user32.NewProc("GetNextDlgTabItem").Call(s.hwnd, list, 0)
				user32.NewProc("SetFocus").Call(next)
			}
			return 0
		case 0xd:
			user32.NewProc("PostMessageW").Call(list, cardEnterMessage, uintptr(f), 0)
			return 0
		case 0x1b:
			text := ""
			if f == 0 {
				text = tray.catalog.scene(sp.key).name
			}
			user32.NewProc("SetWindowTextW").Call(h, uintptr(unsafe.Pointer(wide(text))))
			user32.NewProc("SetFocus").Call(list)
			if sp.err != "" {
				sp.err = ""
				user32.NewProc("PostMessageW").Call(list, cardClickMessage, 0, 0)
			}
			return 0
		}
	case 0x102: // WM_CHAR: no beep or tab character for the handled keys
		if w == 9 || w == 0xd || w == 0xa || w == 0x1b {
			return 0
		}
	case 0xf: // WM_PAINT: the 添加 SSID hint in an empty, unfocused field
		r := def()
		if f != 1 {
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
		panelLabel(dc, c, panelCue, "添加 SSID", 0, 13, 400, s.scale())
		return r
	}
	return def()
}

// textExtent measures a single-line label in the given face.
func textExtent(dc uintptr, pt, weight int, u float64, label string) int32 {
	text, err := windows.UTF16FromString(uiText(label))
	if err != nil || len(text) < 2 {
		return 0
	}
	face := cachedFace([3]int{int(float64(pt)*u + .5), weight, 0}, "Microsoft YaHei UI")
	var size struct{ cx, cy int32 }
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
	gdi.NewProc("GetTextExtentPoint32W").Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&size)))
	gdi.NewProc("SelectObject").Call(dc, old)
	return size.cx
}

// paintSymbol draws one small symbol on an opaque background.
func paintSymbol(dc uintptr, icon prefsSymbol, x, y int32, size float64, ink, bg uint32) {
	side := int(size+.5) + 2
	t := panelTile(side, side, bg)
	t.symbol(icon, 1, 1, size, ink, bg)
	t.dc = dc
	t.flushAt(x-1, y-1)
}

// paintSceneItem draws one item of the 场景 page.
func (s *settingsDialog) paintSceneItem(it settingsDrawItem) uintptr {
	dc, r := it.dc, it.r
	settingsFill(dc, r, settingsCanvas)
	sp := &s.sc
	n := int(it.index)
	if n < 0 || n >= len(sp.items) {
		return 1
	}
	item := sp.items[n]
	v, ok := s.sceneHead(item)
	if !ok {
		return 1
	}
	u := s.scale()
	if item.kind == sceneHeaderItem {
		return s.paintSceneHeader(dc, r, n, v, v.id == sp.key, it.keyboardFocus(), u)
	}
	if v.id != sp.key {
		return 1
	}
	at := func(f float64) int32 { return int32(f*u + .5) }
	footer := item.kind == sceneFooterItem
	if footer {
		r.bottom -= at(4)
	}
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if w <= 0 || h <= 0 {
		return 1
	}
	tile := panelTile(w, h, panelPaper)
	tile.cardSegment(9*u, 1, panelCard, panelEdge, false, footer)
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	c := tray.catalog
	sc := c.scene(sp.key)
	l := layoutSceneBody(r.right-r.left, u)
	col := func(cols [2]int32, top, bottom int32) paintRect {
		return paintRect{r.left + cols[0], top, r.left + cols[1], bottom}
	}
	readOnly := s.sceneReadOnly()
	fixed := c.sceneOrderFixed(sp.key)
	dim := func(ink uint32, on bool) uint32 {
		if on {
			return ink
		}
		return blend(ink, panelCard, .55)
	}
	cy := (r.top + r.bottom) / 2
	switch item.kind {
	case sceneNameItem, sceneSSIDAddItem:
		box := s.sceneFieldFrame(r, item.kind)
		edge, stroke, fill := panelEdge, 1., panelCard
		f := 0
		if item.kind == sceneSSIDAddItem {
			f = 1
		}
		if focus, _, _ := user32.NewProc("GetFocus").Call(); focus != 0 && focus == sp.hwnds[f] && !readOnly {
			edge, stroke = panelAccent, 1.5
		}
		if readOnly {
			fill = panelCardShade
		}
		panelRect(dc, box, panelCard, fill, edge, 6*u, stroke)
		if item.kind == sceneSSIDAddItem {
			paintSymbol(dc, symbolAddRound, r.left+(l.ssidAdd[0]+l.ssidAdd[1])/2-at(8), (box.top+box.bottom)/2-at(8), 16*u, dim(panelAccent, !readOnly), panelCard)
			break
		}
		panelLabel(dc, col(l.label, r.top, r.bottom), panelMuted, "名称", 0, 12, 400, u)
		button := col(l.iconButton, box.top, box.bottom)
		tint := dim(panelAccent, !readOnly)
		panelRect(dc, button, panelCard, blend(panelCard, panelAccent, .09), blend(panelCard, panelAccent, .2), 7*u, 1)
		paintIconGlyph(dc, button, tint, sc.sceneIcon().glyph, u)
		if sc.icon == "" { // automatic, the Mac sparkle
			panelRect(dc, paintRect{button.right - at(8), button.bottom - at(8), button.right - at(4), button.bottom - at(4)}, blend(panelCard, panelAccent, .09), tint, tint, 2*u, 0)
		}
	case sceneWifiItem:
		paintSymbol(dc, symbolWifi, r.left+l.wifi[0], cy-at(6), 12*u, panelMuted, panelCard)
		panelLabel(dc, col([2]int32{l.wifi[0] + at(18), l.wifi[1]}, r.top, r.bottom), panelMuted, "Wi-Fi 自动切换", 0, 11, 400, u)
		text, action := sceneWifiLink(sp.wifi, sp.wifiDenied)
		panelLabel(dc, col(l.link, r.top, r.bottom), dim(panelAccent, action != sceneWifiUse || !readOnly), text, 2, 11, 400, u)
	case sceneSSIDItem:
		names := sp.match.ssids[sp.key]
		if item.index >= len(names) {
			break
		}
		chip := blend(panelCard, panelInk, .06)
		box := col(l.chip, r.top+at(2), r.bottom-at(2))
		panelRect(dc, box, panelCard, chip, chip, 7*u, 0)
		paintSymbol(dc, symbolWifi, box.left+at(8), cy-at(5), 10*u, panelMuted, chip)
		panelLabel(dc, paintRect{box.left + at(25), box.top, r.left + l.chipRemove[0] - at(4), box.bottom}, panelInk, names[item.index], 0, 12, 400, u)
		if !readOnly {
			paintSymbol(dc, symbolClear, r.left+(l.chipRemove[0]+l.chipRemove[1])/2-at(5), cy-at(5), 10*u, panelMuted, chip)
		}
	case sceneMatchItem:
		settingsFill(dc, paintRect{r.left + l.handle[0], r.top + at(6), r.left + l.remove[1], r.top + at(6) + max(1, at(1))}, colorRef(panelDivider))
		panelLabel(dc, col(l.rule, r.top+at(8), r.bottom), panelMuted, "匹配条件", 0, 11, 400, u)
		panelLabel(dc, col(l.picker, r.top+at(8), r.bottom), panelMuted, "线路或组", 0, 11, 400, u)
	case sceneBindingItem:
		b, ok := c.sceneBinding(sp.key, item.index)
		if !ok {
			break
		}
		movable := !readOnly && !fixed && len(c.mappings[sp.key].bindings) > 1
		handle := uint32(panelMuted)
		if !movable {
			handle = panelDisabled
		}
		paintSymbol(dc, symbolHandle, r.left+(l.handle[0]+l.handle[1])/2-at(6), cy-at(6), 12*u, handle, panelCard)
		panelLabel(dc, col(l.rule, r.top+at(3), r.top+at(24)), panelInk, c.sceneRuleName(b.rule), 0, 13, 600, u)
		source := c.ruleSourceName(b.rule)
		if b.conditions > 0 {
			part := tr("部分匹配 · "+strconv.Itoa(b.conditions)+" 项", "Partial · "+strconv.Itoa(b.conditions)+" items")
			if source != "" {
				source += " · " + part
			} else {
				source = part
			}
		}
		panelLabel(dc, col(l.rule, r.top+at(22), r.bottom-at(3)), panelMuted, source, 0, 10, 400, u)
		t, failed := sceneLatency(b.line)
		s.paintScenePicker(dc, col(l.picker, r.top+at(7), r.bottom-at(7)), c.sceneOutletName(b.line), t, failed, !readOnly, u)
		paintSymbol(dc, symbolMinus, r.left+(l.remove[0]+l.remove[1])/2-at(8), cy-at(8), 16*u, dim(panelDanger, !readOnly && !fixed), panelCard)
	case sceneOtherItem:
		settingsFill(dc, paintRect{r.left + l.handle[0], r.top + at(2), r.left + l.remove[1], r.top + at(2) + max(1, at(1))}, colorRef(panelDivider))
		panelLabel(dc, col([2]int32{l.handle[0], l.rule[1]}, r.top+at(3), r.bottom), panelInk, "其他流量", 0, 12, 400, u)
		box := col(l.picker, r.top+at(9), r.bottom-at(5))
		if sc.subscriptionDefault {
			s.paintScenePicker(dc, box, "订阅出口（只读）", "", false, false, u)
			break
		}
		t, failed := sceneLatency(sc.defaultID)
		s.paintScenePicker(dc, box, c.sceneOutletName(sc.defaultID), t, failed, !readOnly, u)
	case sceneAddRuleItem:
		ink := dim(panelAccent, !readOnly && !fixed)
		end := r.left + l.addRule[1]
		down := end - at(12)
		textRight := down - at(4)
		tw := textExtent(dc, 12, 500, u, "添加规则")
		textLeft := max(r.left+l.addRule[0]+at(16), textRight-tw)
		paintSymbol(dc, symbolAdd, textLeft-at(15), cy-at(5), 10*u, ink, panelCard)
		panelLabel(dc, paintRect{textLeft, r.top, textRight, r.bottom}, ink, "添加规则", 0, 12, 500, u)
		paintSymbol(dc, symbolDown, down, cy-at(4), 9*u, ink, panelCard)
	case sceneFooterItem:
		text, danger := c.sceneNote(sp.key, sp.editable, sp.err, sp.info)
		ink := uint32(panelMuted)
		if danger {
			ink = panelDanger
		}
		wrapLabel(dc, paintRect{r.left + l.label[0], r.top + at(4), r.right - at(20), r.bottom - at(2)}, ink, text, 11, u)
	}
	return 1
}

// paintScenePicker draws the Mac LineTargetPicker: the line or group name,
// its latency (muted, or red when the test failed) and an up-down chevron.
func (s *settingsDialog) paintScenePicker(dc uintptr, box paintRect, name, latency string, failed, enabled bool, u float64) {
	at := func(f float64) int32 { return int32(f*u + .5) }
	if box.right-box.left < at(40) {
		return
	}
	fill := panelCard
	if !enabled {
		fill = panelCardShade
	}
	panelRect(dc, box, panelCard, fill, panelEdge, 6*u, 1)
	left, right := box.left+at(9), box.right-at(22)
	nameRight := min(left+textExtent(dc, 12, 400, u, name)+at(2), right)
	if latency != "" {
		nameRight = min(nameRight, right-textExtent(dc, 11, 400, u, latency)-at(8))
	}
	ink := uint32(panelInk)
	if !enabled {
		ink = panelMuted
	}
	panelLabel(dc, paintRect{left, box.top, max(left, nameRight), box.bottom}, ink, name, 0, 12, 400, u)
	if latency != "" {
		lat := uint32(panelMuted)
		if failed {
			lat = panelDanger
		}
		panelLabel(dc, paintRect{max(left, nameRight) + at(6), box.top, right, box.bottom}, lat, latency, 0, 11, 400, u)
	}
	if enabled {
		cy := (box.top + box.bottom) / 2
		paintSymbol(dc, symbolUpDown, box.right-at(17), cy-at(6), 12*u, panelMuted, fill)
	}
}

func (s *settingsDialog) paintSceneHeader(dc uintptr, r paintRect, n int, v sceneCardHead, expanded, focus bool, u float64) uintptr {
	h := r.bottom - r.top
	r.top += h / 16
	if !expanded {
		r.bottom -= h / 16
	}
	w := r.right - r.left
	if w <= 0 || r.bottom <= r.top {
		return 1
	}
	at := func(f float64) int32 { return int32(f*u + .5) }
	cur := s.rowIndex(s.send(prefsRows, 0x188, 0, 0))
	selected := !expanded && cur >= 0 && n < len(s.sc.items) && s.sc.items[n].row == cur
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
		fill = cardSurface(.5)
	} else {
		tile.cardSegment(9*u, stroke, fill, edge, true, !expanded)
	}
	lay := layoutSceneHead(w, u, textExtent(dc, 13, 500, u, v.name), textExtent(dc, 11, 400, u, v.rules))
	cy := float64(tile.h) / 2
	center := func(c [2]int32, size float64) float64 { return float64(c[0]+c[1])/2 - size*u/2 }
	dim := func(c uint32, on bool) uint32 {
		if on {
			return c
		}
		return blend(c, fill, .55)
	}
	if v.active { // the Mac accent bar of the current scene
		tile.round(4*u, cy-12*u, 3*u, 24*u, 1.5*u, solid(panelAccent))
	}
	chevron := symbolNext
	if expanded {
		chevron = symbolDown
	}
	tile.symbol(chevron, center(lay.chevron, 14), cy-7*u, 14*u, panelMuted, fill)
	tile.symbol(symbolCopy, center(lay.copy, 15), cy-7.5*u, 15*u, dim(panelMuted, v.canCopy), fill)
	if v.showTrash {
		tile.symbol(symbolTrash, center(lay.trash, 16), cy-8*u, 16*u, dim(panelMuted, v.canTrash), fill)
	}
	// Wi-Fi capsules, compressed like the Mac and clipped at the trash.
	type chip struct {
		x, w int32
		name string
	}
	var chips []chip
	if len(v.ssids) > 0 && lay.chips[1] > lay.chips[0] {
		natural := make([]int32, len(v.ssids))
		for i, name := range v.ssids {
			natural[i] = textExtent(dc, 10, 400, u, name) + at(27)
		}
		x := lay.chips[0]
		capsule := blend(fill, panelAccent, .1)
		for i, cw := range sceneChipWidths(natural, lay.chips[1]-lay.chips[0], u) {
			cw = min(cw, lay.chips[1]-x)
			if cw < at(30) {
				break
			}
			tile.round(float64(x), cy-10*u, float64(cw), 20*u, 10*u, solid(capsule))
			tile.symbol(symbolWifi, float64(x)+7*u, cy-5*u, 10*u, panelAccent, capsule)
			chips = append(chips, chip{x, cw, v.ssids[i]})
			x += cw + at(4)
		}
	}
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	col := func(c [2]int32) paintRect { return paintRect{r.left + c[0], r.top, r.left + c[1], r.bottom} }
	glyph := uint32(panelMuted)
	if v.active {
		glyph = panelAccent
	}
	paintIconGlyph(dc, col(lay.icon), glyph, v.glyph, u)
	panelLabel(dc, col(lay.name), panelInk, v.name, 0, 13, 500, u)
	panelLabel(dc, col(lay.rules), panelMuted, v.rules, 0, 11, 400, u)
	for _, c := range chips {
		panelLabel(dc, paintRect{r.left + c.x + at(19), r.top, r.left + c.x + c.w - at(7), r.bottom}, panelAccent, c.name, 0, 10, 400, u)
	}
	return 1
}
