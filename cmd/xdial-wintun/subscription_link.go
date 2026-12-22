package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/subscription"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

// sourceLink is the Mac ProfileSource as Swift's default JSONEncoder writes
// it: non-optional fields are always present and dates are seconds since
// 2001-01-01. Keeping the exact shape lets both apps share one library.
type sourceLink struct {
	URL             string   `json:"url"`
	FetchLineID     *string  `json:"fetchLineID,omitempty"`
	NodesOnly       bool     `json:"nodesOnly"`
	Format          string   `json:"format"`
	RefreshInterval float64  `json:"refreshInterval"`
	UpdatedAt       *float64 `json:"updatedAt,omitempty"`
}

const (
	appleEpoch        = 978307200
	subscriptionLimit = 4 << 20
	subscriptionRetry = 15 * time.Minute
)

var refreshChoices = []struct {
	label   string
	seconds float64
}{{"手动更新", 0}, {"每 6 小时", 21600}, {"每天", 86400}, {"每周", 604800}}

func refreshLabel(seconds float64) string {
	for _, c := range refreshChoices {
		if c.seconds == seconds {
			return c.label
		}
	}
	return fmt.Sprintf("每 %.0f 小时", seconds/3600)
}

func (s sourceLink) updated() time.Time {
	if s.UpdatedAt == nil {
		return time.Time{}
	}
	return time.Unix(appleEpoch, 0).Add(time.Duration(*s.UpdatedAt * float64(time.Second)))
}

func appleSeconds(t time.Time) *float64 {
	v := float64(t.UnixMilli())/1000 - appleEpoch
	return &v
}

// direct reports whether the Mac would fetch this source with URLSession.
// Any other fetch Line must carry the request; Windows does not bypass it.
func (s sourceLink) direct() bool {
	return s.FetchLineID == nil || *s.FetchLineID == "" || *s.FetchLineID == "direct"
}

var errSubscriptionURL = errors.New("请填写 HTTPS 订阅链接")

func checkSubscriptionURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 4096 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", errSubscriptionURL
	}
	return raw, nil
}

// sourceLinks reads every record's link from the library.
func sourceLinks(lib string) map[string]sourceLink {
	var doc struct {
		Profiles []struct {
			ID     string          `json:"id"`
			Source json.RawMessage `json:"source"`
		} `json:"profiles"`
	}
	out := map[string]sourceLink{}
	if json.Unmarshal([]byte(lib), &doc) != nil {
		return out
	}
	for _, p := range doc.Profiles {
		var s sourceLink
		if len(p.Source) > 0 && string(p.Source) != "null" && json.Unmarshal(p.Source, &s) == nil && s.URL != "" {
			out[p.ID] = s
		}
	}
	return out
}

// withSourceSchedule records the refresh schedule and the update time on a
// record's existing link, keeping every other field the Mac app wrote.
func withSourceSchedule(lib, id string, interval float64, now time.Time) (string, error) {
	return editSourceLink(lib, id, interval, &now)
}

// withSourceInterval changes only how often a subscription refreshes.
func withSourceInterval(lib, id string, interval float64) (string, error) {
	return editSourceLink(lib, id, interval, nil)
}

func editSourceLink(lib, id string, interval float64, now *time.Time) (string, error) {
	var doc map[string]json.RawMessage
	var profiles []map[string]json.RawMessage
	if json.Unmarshal([]byte(lib), &doc) != nil || json.Unmarshal(doc["profiles"], &profiles) != nil {
		return "", errLibrary
	}
	found := false
	for _, p := range profiles {
		var pid string
		var source map[string]json.RawMessage
		if json.Unmarshal(p["id"], &pid) != nil || pid != id {
			continue
		}
		if json.Unmarshal(p["source"], &source) != nil || source == nil {
			return "", errChanged
		}
		source["refreshInterval"], _ = json.Marshal(interval)
		if now != nil {
			source["updatedAt"], _ = json.Marshal(*appleSeconds(*now))
		}
		var e error
		if p["source"], e = json.Marshal(source); e != nil {
			return "", errLibrary
		}
		found = true
	}
	if !found {
		return "", errChanged
	}
	var e error
	if doc["profiles"], e = json.Marshal(profiles); e != nil {
		return "", errLibrary
	}
	out, e := json.Marshal(doc)
	if e != nil {
		return "", errLibrary
	}
	if _, e = config.ProfileLibrarySummary(string(out)); e != nil {
		return "", errLibrary
	}
	return string(out), nil
}

// dueSubscriptions lists the sources whose automatic update is due.
func dueSubscriptions(lib string, now time.Time, retry map[string]time.Time) []string {
	var due []string
	for id, s := range sourceLinks(lib) {
		if s.RefreshInterval <= 0 || !s.direct() || now.Before(retry[id]) {
			continue
		}
		if now.Sub(s.updated()) >= time.Duration(s.RefreshInterval*float64(time.Second)) {
			due = append(due, id)
		}
	}
	return due
}

// fetchSubscription downloads one HTTPS document with the shared strict
// fetcher: no redirect to plain HTTP, a 4 MiB cap and UTF-8 text only.
var fetchSubscription = func(ctx context.Context, link string) ([]byte, error) {
	var d net.Dialer
	data, e := subscription.FetchStrictBytesWithNetworkContext(ctx, link, subscriptionLimit, net.DefaultResolver.LookupNetIP, d.DialContext)
	if e != nil {
		return nil, errors.New("无法获取订阅，请检查链接及当前网络；原配置已保留")
	}
	if len(data) == 0 || !utf8.Valid(data) {
		return nil, errors.New("订阅为空或不是 UTF-8 文本")
	}
	return data, nil
}

// importSubscription parses a fetched document the way the Mac app does,
// including Clash, share links and native sing-box files, and downloads the
// rule sources it references directly.
var importSubscription = func(text, id string, nodesOnly bool) ([]byte, error) {
	out, e := libbox.ImportProfile(text, "auto", id, nodesOnly)
	if e != nil || out == "" {
		return nil, errors.New("无法解析订阅内容；原配置已保留")
	}
	return []byte(out), nil
}

// subscriptionJob is one download and parse, run off the UI thread. The
// library is only read and written back on the UI thread.
type subscriptionJob struct {
	id, name string
	link     sourceLink
	update   bool
	manual   bool
	dir      string
	imported []byte
	err      error
	at       time.Time
}

// fetchJob downloads and parses one subscription.
func fetchJob(ctx context.Context, j subscriptionJob) subscriptionJob {
	if !j.link.direct() {
		j.err = errLineFetch
		return j
	}
	data, e := fetchSubscription(ctx, j.link.URL)
	if e != nil {
		j.err = e
		return j
	}
	defer clear(data)
	j.imported, j.err = importSubscription(string(data), j.id, j.link.NodesOnly)
	return j
}

var errLineFetch = errors.New("这个订阅设为经指定线路下载，Windows 版暂只支持直连下载；请在 Mac 上更新")

// subscriptionCandidate applies a parsed subscription as a new source or as
// a refresh from its recorded link. It does not save.
func subscriptionCandidate(lib, name, id string, imported []byte, link sourceLink, update bool, now time.Time) (string, importCounts, error) {
	var counts importCounts
	invalid := errors.New("无法导入此订阅，请检查名称和订阅内容")
	name = strings.TrimSpace(name)
	if name == "" || safeLabel(name) != name || len([]rune(name)) > 80 {
		return "", counts, invalid
	}
	if !link.direct() {
		return "", counts, errLineFetch
	}
	if update {
		recorded, ok := sourceLinks(lib)[id]
		if !ok || recorded.URL != link.URL || !recorded.direct() {
			return "", counts, errChanged
		}
	}
	p, e := config.ParseProfile(imported)
	if e != nil {
		return "", counts, invalid
	}
	for _, l := range p.Lines {
		if l.Type == config.LineTypeVPN && (l.VPNUsername != "" || l.VPNPassword != "") {
			return "", counts, errors.New("订阅里含有 VPN 用户名或密码，已拒绝导入")
		}
	}
	preview, e := config.PreviewProfileLibraryRemoteImport(lib, string(imported), name, id, update, link.URL, "direct")
	if e != nil || json.Unmarshal([]byte(preview), &counts) != nil {
		return "", counts, invalid
	}
	next, e := config.CommitProfileLibraryPreview(lib, preview)
	if e != nil {
		return "", counts, errChanged
	}
	next, e = withSourceSchedule(next, id, link.RefreshInterval, now)
	return next, counts, e
}

// sourceName returns a record's display name.
func (c catalog) sourceName(id string) string {
	for _, s := range c.sources {
		if s.ID == id {
			return s.Name
		}
	}
	return ""
}

// saveCandidate writes exactly the reviewed candidate.
func saveCandidate(store *windowsdesktop.Store, next string) error {
	if e := store.Save(next); e != nil {
		if errors.Is(e, windowsdesktop.ErrConflict) {
			return errChanged
		}
		return errors.New("保存失败，原配置未替换")
	}
	return nil
}

// subscriptionSummary reuses the import preview with the subscription's own
// action line, the host it came from and its refresh schedule.
func subscriptionSummary(before, after catalog, name string, counts importCounts, link sourceLink) string {
	text := importSummary(before, after, name, counts, "")
	text = strings.Replace(text, "新增本地来源", "新增订阅", 1)
	text = strings.Replace(text, "文件含线路", "订阅含线路", 1)
	host := ""
	if u, e := url.Parse(link.URL); e == nil {
		host = safeLabel(u.Hostname())
	}
	return strings.Replace(text, "编辑来源将切换到新来源。", fmt.Sprintf("来自 %s，%s。编辑来源将切换到新订阅。", host, refreshLabel(link.RefreshInterval)), 1)
}
