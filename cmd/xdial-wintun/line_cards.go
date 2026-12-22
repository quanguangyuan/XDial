package main

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/kafeifei/xdial/core/config"
)

// Settings → 线路 cards, as on the Mac: a collapsed header per line and the
// fields of one expanded card, edited in place. A new line starts as an
// unsaved draft card because the model only accepts complete lines.
// Everything here is platform-neutral; the Win32 side only hosts controls.

type lineCardFieldKind uint8

const (
	cardText lineCardFieldKind = iota
	cardNumber
	cardSecret
	cardChoice
	cardSwitch   // saved immediately
	cardInsecure // display only: Windows rejects insecure TLS lines
	cardAccount  // opens the existing per-line DPAPI account dialog
)

const (
	keepSecretCue = "留空保留原值"
	insecureNote  = "仅自签证书的服务器才需要开启；开启后无法防中间人窃取凭据 · Windows 版暂不支持"
	accountNote   = "用户名和密码只保存在本机，不写入配置"
)

type lineCardField struct {
	label, value, cue, note string
	kind                    lineCardFieldKind
	choices                 []string
	selected                int // choice index; 1 means on for a switch
	readOnly                bool
	// endpointFields index for proxies; 0 name and 1 server for AnyConnect.
	// Display-only rows use -1.
	slot int
}

// Default names of a new line, in lineKinds order (the Mac add menu).
var lineDraftNames = []string{"AnyConnect", "Trojan 节点", "SS 节点", "VMess 节点", "AnyTLS 节点", "Tailscale"}

func lineDraft(k config.LineType) config.Line {
	l := config.Line{Type: k, Enabled: true}
	if i := slices.Index(lineKinds, k); i >= 0 {
		l.Name = lineDraftNames[i]
	}
	switch k {
	case config.LineTypeTrojan:
		l.TrojanPort = 443
	case config.LineTypeShadowsocks:
		l.SSPort, l.SSMethod = 8388, "aes-256-gcm"
	case config.LineTypeVMess:
		l.VMessPort = 443
	case config.LineTypeAnyTLS:
		l.AnyTLSPort = 443
	}
	return l
}

// lineCardFields lists the expanded card in the Mac order. Secret fields
// always start empty; for a saved line, empty keeps the stored value.
func lineCardFields(l config.Line, existing bool) []lineCardField {
	name := lineCardField{label: "名称", value: l.Name, slot: 0}
	insecure := lineCardField{label: "跳过证书验证", kind: cardInsecure, note: insecureNote, readOnly: true, slot: -1}
	if l.AllowInsecure {
		insecure.selected = 1
	}
	switch l.Type {
	case config.LineTypeVPN:
		return []lineCardField{name,
			{label: "服务器", value: l.VPNServer, cue: "vpn.example.com:8443", slot: 1},
			{label: "账号", kind: cardAccount, note: accountNote, slot: -1},
			insecure}
	case config.LineTypeTailscale:
		f := endpointFields(l.Type, l)
		return []lineCardField{name,
			{label: "出口节点", value: f[1].Value, cue: "可留空", slot: 1},
			{label: "MagicDNS", kind: cardSwitch, selected: f[2].Selected, slot: 2, note: "MagicDNS 与节点路由"}}
	}
	if !editableEndpoint(l.Type) {
		return nil
	}
	f := endpointFields(l.Type, l)
	server := lineCardField{label: "服务器", value: f[1].Value, slot: 1}
	port := lineCardField{label: "端口", value: f[2].Value, kind: cardNumber, slot: 2}
	secret := lineCardField{label: "密码", kind: cardSecret, slot: 3}
	if existing {
		secret.cue = keepSecretCue
	}
	switch l.Type {
	case config.LineTypeShadowsocks:
		method := lineCardField{label: "加密方法", kind: cardChoice, choices: ssMethods, selected: f[4].Selected, slot: 4}
		return []lineCardField{name, server, port, method, secret}
	case config.LineTypeVMess:
		secret.label = "UUID"
		return []lineCardField{name, server, port, secret, {label: "Alter ID", value: f[4].Value, kind: cardNumber, slot: 4}}
	}
	sni := lineCardField{label: "SNI", value: f[4].Value, cue: "可留空", slot: 4}
	return []lineCardField{name, server, port, sni, secret, insecure}
}

// Unsupported saved lines stay visible but read-only, like endpointForm.
func lineCardUnsupported(l *config.Line) bool {
	switch {
	case l.Type == config.LineTypeVPN:
		return false
	case !editableEndpoint(l.Type), len(l.NativeOptions) > 0, l.AllowInsecure:
		return true
	}
	return l.Type == config.LineTypeShadowsocks && !slices.Contains(ssMethods, l.SSMethod)
}

// cardChanged reports whether committing would change anything. A typed
// secret always counts; an untouched secret field means keep.
func cardChanged(before, after []lineCardField) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range after {
		if after[i].kind == cardSecret && after[i].value != "" {
			return true
		}
		if after[i].value != before[i].value || after[i].selected != before[i].selected {
			return true
		}
	}
	return false
}

// cardEdit maps a card to the existing model operation. All validation stays
// in setEndpoint, editEndpoint, editVPNOwner and validVPNServer.
func cardEdit(k config.LineType, id string, enabled bool, fields []lineCardField) (catalogEdit, error) {
	if k == config.LineTypeVPN {
		e := catalogEdit{op: "vpn", id: id, enabled: enabled}
		for _, f := range fields {
			switch f.slot {
			case 0:
				e.name = f.value
			case 1:
				e.server = strings.TrimSpace(f.value)
			}
		}
		return e, nil
	}
	if !editableEndpoint(k) {
		return catalogEdit{}, editInvalid
	}
	form := endpointFields(k, config.Line{Type: k})
	for _, f := range fields {
		if f.slot < 0 || f.kind == cardInsecure || f.kind == cardAccount {
			continue
		}
		if f.slot >= len(form) {
			return catalogEdit{}, editInvalid
		}
		if f.kind == cardChoice || f.kind == cardSwitch {
			form[f.slot].Selected = f.selected
		} else {
			form[f.slot].Value = f.value
		}
	}
	return catalogEdit{op: "endpoint", id: id, protocol: k, fields: form}, nil
}

// lineCardLock explains why a card is read-only, or returns "".
func lineCardLock(l lineRow, editable, unsupported bool) string {
	switch {
	case !editable:
		return "连接期间或离线预览时只读"
	case l.remote:
		return "订阅线路只读，可复制为自建副本"
	case unsupported:
		return "此线路含 Windows 版暂不支持的参数，仅可查看"
	}
	return ""
}

// lockCardFields applies the lock and the existing AnyConnect rules: a line
// with saved library credentials, or a disabled referenced line, keeps its server.
func lockCardFields(l lineRow, fields []lineCardField, lock string) {
	for i := range fields {
		if lock != "" {
			fields[i].readOnly = true
		}
		if l.kind == config.LineTypeVPN && fields[i].slot == 1 && (l.protected || l.refs > 0 && !l.enabled) {
			fields[i].readOnly = true
		}
	}
}

// The collapsed header, left to right: chevron, name, info, protocol,
// source, switch, copy and trash. Never a secret; the address is shown as
// on the Mac and only kept by the open settings window.
type lineCard struct {
	name, info, protocol, source string
	enabled, locked, expandable  bool
	// The Mac row accessories: 运行中 while the connection uses the line,
	// the latency label (失败 and 超时 in the danger color) and ↻.
	running, latencyBad, canRetest bool
	latency                        string
	draft                          bool
	showSwitch, canToggle          bool
	showCopy, canCopy              bool
	showTrash, canTrash            bool
}

func lineProtocolLabel(k config.LineType) string {
	switch k {
	case config.LineTypeShadowsocks:
		return "SS"
	case "group", config.LineTypeSelector, config.LineTypeURLTest:
		return "线路组"
	}
	return protocolTitle(k)
}

// editable means disconnected and not a locked preview.
func (c catalog) lineCard(row memberChoice, editable bool, address string) (lineCard, bool) {
	if _, ok := c.settingsSelection(settingsLines, row, editable); !ok {
		return lineCard{}, false
	}
	l := c.lines[row.ordinal-1]
	v := lineCard{name: l.name, info: address, protocol: lineProtocolLabel(l.kind), enabled: l.enabled}
	if v.info == "" && l.kind == config.LineTypeVPN {
		v.info = l.server
	}
	v.locked = l.id == "direct" || l.kind == config.LineTypeDirect
	if !v.locked {
		v.source = "自建"
		if l.remote {
			v.source = "订阅"
		}
	}
	v.expandable = !v.locked && slices.Contains(lineKinds, l.kind)
	v.showSwitch = !v.locked
	v.canToggle = editable && c.settingsQuick(settingsLines, row, editable).op != ""
	v.showCopy = v.expandable
	v.canCopy = editable && !c.remoteEditor
	v.showTrash = v.expandable && !l.remote
	v.canTrash = editable
	return v, true
}

func draftCard(k config.LineType, fields []lineCardField) lineCard {
	v := lineCard{protocol: lineProtocolLabel(k), source: "未保存", enabled: true, expandable: true, draft: true, showTrash: true, canTrash: true}
	for _, f := range fields {
		switch f.slot {
		case 0:
			v.name = f.value
		case 1:
			v.info = f.value
		}
	}
	if strings.TrimSpace(v.name) == "" {
		v.name = "新线路"
	}
	return v
}

// lineAddress is the Mac brief info: server:port, or the AnyConnect server.
func lineAddress(l *config.Line) string {
	host, port := "", 0
	switch l.Type {
	case config.LineTypeVPN:
		host = l.VPNServer
	case config.LineTypeTrojan:
		host, port = l.TrojanServer, l.TrojanPort
	case config.LineTypeShadowsocks:
		host, port = l.SSServer, l.SSPort
	case config.LineTypeVMess:
		host, port = l.VMessServer, l.VMessPort
	case config.LineTypeAnyTLS:
		host, port = l.AnyTLSServer, l.AnyTLSPort
	}
	host = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(host))
	if r := []rune(host); len(r) > 80 {
		host = string(r[:80]) + "…"
	}
	if host == "" || port == 0 {
		return host
	}
	return host + ":" + strconv.Itoa(port)
}

// lineDetail holds what an open settings window shows for one line: the
// collapsed info and the non-secret card values. Secrets never leave the library.
type lineDetail struct {
	address     string
	fields      []lineCardField
	unsupported bool
}

func lineDetails(lib string) (map[string]lineDetail, error) {
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return nil, errLibrary
	}
	p, err := config.ParseRuntimeProfile([]byte(raw))
	if err != nil {
		return nil, errLibrary
	}
	out := make(map[string]lineDetail, len(p.Lines))
	for i := range p.Lines {
		l := &p.Lines[i]
		d := lineDetail{address: lineAddress(l)}
		if slices.Contains(lineKinds, l.Type) {
			d.fields = lineCardFields(*l, true)
			d.unsupported = lineCardUnsupported(l)
		}
		out[l.ID] = d
	}
	return out, nil
}

// One listbox item of the 线路 page. A card is its header item followed,
// when expanded, by one item per field and a footer for errors and notes.
// Listbox items cannot exceed 255 pixels, so a card spans several items.
type lineItem struct {
	row, draft int // index into the visible rows or the drafts, else -1
	field      int // -1 header, len(fields) footer
}

func (it lineItem) header() bool { return it.field < 0 }

// lineItems lays out the visible rows, then the unsaved drafts at the end.
// expanded is a row index (>= 0), a draft index encoded as -2-i, or -1.
func lineItems(rows, drafts, expanded, fields int) []lineItem {
	items := make([]lineItem, 0, rows+drafts+fields+1)
	card := func(row, draft, key int) {
		items = append(items, lineItem{row, draft, -1})
		if key == expanded {
			for f := 0; f <= fields; f++ {
				items = append(items, lineItem{row, draft, f})
			}
		}
	}
	for i := range rows {
		card(i, -1, i)
	}
	for i := range drafts {
		card(-1, i, -2-i)
	}
	return items
}

// Item heights in 1/96 inch: 54 for a header as on the other pages.
func lineItemHeight(it lineItem, f *lineCardField) int {
	switch {
	case it.header():
		return 54
	case f == nil: // footer
		return 34
	case f.note != "" && f.kind != cardSwitch:
		return 52
	}
	return 36
}

// Header columns in 1/96 inch from the card edges. Hidden accessories
// keep their slot so the columns of all cards line up.
type lineHeaderLayout struct {
	chevron, status, name, info, latency, retest, protocol, source, toggle, copy, trash [2]int32
}

func layoutLineHeader(width int32, u float64) lineHeaderLayout {
	at := func(v float64) int32 { return int32(v*u + .5) }
	var l lineHeaderLayout
	right := width - at(10)
	take := func(w float64) [2]int32 {
		r := [2]int32{right - at(w), right}
		right = r[0]
		return r
	}
	l.trash = take(28)
	l.copy = take(28)
	right -= at(4)
	l.toggle = take(40)
	right -= at(8)
	l.source = take(34)
	right -= at(6)
	l.protocol = take(70)
	right -= at(2)
	l.retest = take(24)
	l.latency = take(58)
	l.chevron = [2]int32{at(10), at(32)}
	rest := right - at(8) - l.chevron[1]
	l.name = [2]int32{l.chevron[1] + at(4), l.chevron[1] + rest*40/100}
	l.info = [2]int32{l.name[1] + at(8), right - at(8)}
	return l
}

// withStatus makes room for 运行中 before the name, as on the Mac.
func (l lineHeaderLayout) withStatus(u float64) lineHeaderLayout {
	w := int32(66*u + .5)
	l.status = [2]int32{l.name[0], min(l.name[0]+w, l.name[1])}
	l.name[0] = l.status[1]
	return l
}

// latencyBad reports a label that the Mac shows in the danger color.
func latencyBad(label string) bool { return label == "失败" || label == "超时" }

// The label column and the control box of an expanded field row.
func layoutLineField(width int32, u float64) (label, control [2]int32) {
	at := func(v float64) int32 { return int32(v*u + .5) }
	label = [2]int32{at(42), at(124)}
	control = [2]int32{label[1] + at(4), width - at(22)}
	return
}

// A saved draft, copy or new Tailscale line is the one ID that was absent before.
func lineIDs(c catalog) map[string]bool {
	ids := make(map[string]bool, len(c.lines))
	for _, l := range c.lines {
		ids[l.id] = true
	}
	return ids
}
func newLineID(before map[string]bool, c catalog) string {
	for _, l := range c.lines {
		if !before[l.id] {
			return l.id
		}
	}
	return ""
}

// Footer text of an expanded card: the save error first, then why it is
// read-only, then a protocol hint.
func lineCardFooter(k config.LineType, draft bool, lock, err string) (string, bool) {
	switch {
	case err != "":
		return err, true
	case lock != "":
		return lock, false
	case k == config.LineTypeTailscale:
		return "仅保存出口节点与 MagicDNS 设置。Windows 版暂不支持 Tailscale 登录和接入，使用它的场景无法连接", false
	case draft:
		return "填写完整后按回车或离开卡片即保存", false
	}
	return "", false
}
