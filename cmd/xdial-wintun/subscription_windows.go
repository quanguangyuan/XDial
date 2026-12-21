package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

// Subscriptions download in the background. Results are applied on the tray
// thread by pollSubscriptions, only while disconnected, and never connect.
var subs struct {
	running bool
	done    chan subscriptionJob
	retry   map[string]time.Time
	checked time.Time
}

func subscriptionIdle() bool {
	return !tray.quitting && !previewOnly() && !tray.previewLocked && tray.canStart() && !tray.homeSession && !recState().desired
}

func startSubscription(j subscriptionJob) bool {
	if subs.running {
		return false
	}
	if subs.done == nil {
		subs.done = make(chan subscriptionJob, 1)
	}
	subs.running = true
	j.dir = tray.options.dir
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		subs.done <- fetchJob(ctx, j)
	}()
	return true
}

// addSubscription follows the Mac 从链接添加订阅: name, HTTPS link and the
// refresh interval; the download is reviewed before it is saved.
func addSubscription() {
	if !subscriptionIdle() || tray.menu {
		if tray.homeSession || recState().desired {
			showError(errLocked)
		}
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	choices := make([]string, len(refreshChoices))
	for i, c := range refreshChoices {
		choices[i] = c.label
	}
	fields := []formField{{Label: "订阅名称"}, {Label: "HTTPS 订阅链接"}, {Label: "自动更新", Choices: choices, Selected: 2}}
	if !actionForm(tray.hwnd, "从链接添加订阅", "直连下载订阅，先预览再写入加密库，不会发起连接。支持 sing-box、Clash 和分享链接格式；含 VPN 用户名或密码的订阅会被拒绝。", fields, "下载并预览") || !subscriptionIdle() {
		return
	}
	link, e := checkSubscriptionURL(fields[1].Value)
	if e != nil {
		showError(e)
		return
	}
	name := strings.TrimSpace(fields[0].Value)
	if name == "" || safeLabel(name) != name || len([]rune(name)) > 80 {
		showError(fmt.Errorf("请填写不超过 80 个字的订阅名称"))
		return
	}
	id, e := config.NewProfileSourceID()
	if e != nil {
		showError(errLibrary)
		return
	}
	direct := "direct"
	j := subscriptionJob{id: id, name: name, manual: true, link: sourceLink{URL: link, FetchLineID: &direct, Format: "auto", RefreshInterval: refreshChoices[max(0, min(fields[2].Selected, len(refreshChoices)-1))].seconds}}
	if !startSubscription(j) {
		showError(fmt.Errorf("正在更新另一个订阅，请稍后再试"))
		return
	}
	message("从链接添加订阅", "正在下载「"+name+"」，完成后会显示预览。", 0x40)
}

// currentSubscription returns the edited source's link, if it has one.
func currentSubscription() (sourceLink, bool) {
	if tray.catalog.editorID == "" || !tray.catalog.remoteEditor {
		return sourceLink{}, false
	}
	store, e := loadStore(tray.options.dir)
	if e != nil {
		return sourceLink{}, false
	}
	lib, e := store.Text()
	if e != nil {
		return sourceLink{}, false
	}
	s, ok := sourceLinks(lib)[tray.catalog.editorID]
	return s, ok
}

// refreshCurrentSubscription is 立即更新 for the edited subscription.
func refreshCurrentSubscription() {
	if !subscriptionIdle() {
		if tray.homeSession || recState().desired {
			showError(errLocked)
		}
		return
	}
	link, ok := currentSubscription()
	if !ok {
		return
	}
	if !link.direct() {
		showError(errLineFetch)
		return
	}
	j := subscriptionJob{id: tray.catalog.editorID, name: tray.catalog.editor, link: link, update: true, manual: true}
	if !startSubscription(j) {
		showError(fmt.Errorf("正在更新另一个订阅，请稍后再试"))
	}
}

// subscriptionSchedule changes how often the edited subscription refreshes.
func subscriptionSchedule() {
	if !subscriptionIdle() || tray.menu {
		if tray.homeSession || recState().desired {
			showError(errLocked)
		}
		return
	}
	link, ok := currentSubscription()
	if !ok {
		return
	}
	items := []menuItem{{title: "自动更新「" + tray.catalog.editor + "」", disabled: true}}
	for _, c := range refreshChoices {
		items = append(items, menuItem{title: c.label, checked: c.seconds == link.RefreshInterval})
	}
	tray.menu = true
	i := pick(items)
	tray.menu = false
	if i < 1 || i >= len(items) || !subscriptionIdle() {
		return
	}
	store, e := loadStore(tray.options.dir)
	if e != nil {
		showError(errLibrary)
		return
	}
	lib, e := store.Text()
	if e != nil || tray.catalog.checkSnapshot(lib) != nil {
		showError(errChanged)
		reloadCatalog()
		return
	}
	next, e := withSourceInterval(lib, tray.catalog.editorID, refreshChoices[i-1].seconds)
	if e == nil {
		e = saveCandidate(store, next)
	}
	if e != nil {
		showError(e)
		return
	}
	reloadCatalog()
}

// pollSubscriptions runs on the tray timer: it applies finished downloads and
// starts the next due automatic refresh while disconnected.
func pollSubscriptions() {
	select {
	case j := <-subs.done:
		subs.running = false
		finishSubscription(j)
	default:
	}
	now := time.Now()
	if subs.running || now.Sub(subs.checked) < time.Minute || !subscriptionIdle() || tray.menu {
		return
	}
	subs.checked = now
	store, e := loadStore(tray.options.dir)
	if e != nil {
		return
	}
	lib, e := store.Text()
	if e != nil {
		return
	}
	due := dueSubscriptions(lib, now, subs.retry)
	if len(due) == 0 {
		return
	}
	id := due[0]
	startSubscription(subscriptionJob{id: id, name: sourceRecordName(lib, id), link: sourceLinks(lib)[id], update: true})
}

func sourceRecordName(lib, id string) string {
	c, e := projectLibrary(lib)
	if e != nil {
		return ""
	}
	return c.sourceName(id)
}

func finishSubscription(j subscriptionJob) {
	defer clear(j.imported)
	fail := func(e error) {
		if subs.retry == nil {
			subs.retry = map[string]time.Time{}
		}
		subs.retry[j.id] = time.Now().Add(subscriptionRetry)
		if j.manual {
			showError(fmt.Errorf("「%s」更新失败：%v", j.name, e))
		}
	}
	if j.err != nil {
		fail(j.err)
		return
	}
	if j.dir != tray.options.dir || !subscriptionIdle() {
		// Connected meanwhile: drop the result; the next idle check retries.
		if j.manual {
			showError(errLocked)
		}
		return
	}
	store, e := loadStore(j.dir)
	if e != nil {
		fail(errLibrary)
		return
	}
	lib, e := store.Text()
	if e != nil {
		fail(errLibrary)
		return
	}
	c, e := projectLibrary(lib)
	if e != nil {
		fail(errLibrary)
		return
	}
	next, counts, e := subscriptionCandidate(lib, j.name, j.id, j.imported, j.link, j.update, time.Now())
	if e != nil {
		fail(e)
		return
	}
	updated, e := projectLibrary(next)
	if e != nil {
		fail(e)
		return
	}
	if j.manual && !j.update {
		tray.menu = true
		ok := message("从链接添加订阅", subscriptionSummary(c, updated, j.name, counts, j.link), 0x124)
		tray.menu = false
		if !ok {
			return
		}
		if !subscriptionIdle() {
			showError(errLocked)
			return
		}
		if now, err := store.Text(); err != nil || now != lib {
			showError(errChanged)
			reloadCatalog()
			return
		}
	}
	if e = saveCandidate(store, next); e != nil {
		fail(e)
		if e == errChanged {
			reloadCatalog()
		}
		return
	}
	delete(subs.retry, j.id)
	tray.catalog = updated
	refreshTray()
	if j.manual && j.update {
		message("立即更新", fmt.Sprintf("已更新「%s」：%d 条线路、%d 条规则。", j.name, counts.Lines, counts.Rules), 0x40)
	}
}
