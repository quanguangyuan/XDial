package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

func TestSubscriptionLinkAddRefreshAndSchedule(t *testing.T) {
	lib, e := sampleLibrary()
	if e != nil {
		t.Fatal(e)
	}
	doc := `{"lines":[{"id":"v","name":"First","enabled":true,"type":"vpn","vpn_server":"lab.invalid"}],"scenarios":[{"id":"work","name":"Lab","default_line_id":"v"}],"active_scenario_id":"work"}`
	const link = "https://subscription.example.invalid/x.json"
	id, e := config.NewProfileSourceID()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	parse := func(text string) []byte {
		out, err := importSubscription(text, id, false)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	next, counts, e := subscriptionCandidate(lib, "Lab feed", id, parse(doc), sourceLink{URL: link, RefreshInterval: 21600}, false, now)
	if e != nil || counts.Lines < 1 {
		t.Fatal(e, counts)
	}
	links := sourceLinks(next)
	got, ok := links[id]
	if !ok || got.URL != link || got.Format != "auto" || got.FetchLineID == nil || *got.FetchLineID != "direct" || got.RefreshInterval != 21600 || !got.updated().Equal(now) {
		t.Fatalf("link %+v", got)
	}
	// Mac encodes Date as seconds since 2001-01-01.
	if *got.UpdatedAt != float64(now.Unix()-appleEpoch) {
		t.Fatal("updatedAt epoch", *got.UpdatedAt)
	}
	c, e := projectLibrary(next)
	if e != nil || !c.remoteEditor || c.sourceName(id) != "Lab feed" {
		t.Fatal("catalog", e, c.remoteEditor)
	}
	if due := dueSubscriptions(next, now.Add(5*time.Hour), nil); len(due) != 0 {
		t.Fatal("due early", due)
	}
	if due := dueSubscriptions(next, now.Add(6*time.Hour), nil); len(due) != 1 || due[0] != id {
		t.Fatal("not due", due)
	}
	if due := dueSubscriptions(next, now.Add(6*time.Hour), map[string]time.Time{id: now.Add(7 * time.Hour)}); len(due) != 0 {
		t.Fatal("retry ignored", due)
	}

	later := now.Add(6 * time.Hour)
	refreshed, _, e := subscriptionCandidate(next, "Lab feed", id, parse(strings.Replace(doc, "First", "Second", 1)), got, true, later)
	if e != nil {
		t.Fatal(e)
	}
	runtime, _ := config.ProfileLibraryRuntime(refreshed)
	if !strings.Contains(runtime, "Second") || strings.Contains(runtime, `"First"`) {
		t.Fatal("refresh not applied")
	}
	if l := sourceLinks(refreshed)[id]; !l.updated().Equal(later) || l.RefreshInterval != 21600 || l.URL != link {
		t.Fatalf("refresh link %+v", l)
	}
	weekly, e := withSourceInterval(refreshed, id, 604800)
	if l := sourceLinks(weekly)[id]; e != nil || l.RefreshInterval != 604800 || !l.updated().Equal(later) || l.URL != link {
		t.Fatalf("interval %+v %v", l, e)
	}
	if _, e = withSourceInterval(refreshed, "missing", 0); e != errChanged {
		t.Fatal("missing source", e)
	}
	moved := got
	moved.URL = "https://other.example.invalid/x.json"
	if _, _, e = subscriptionCandidate(next, "Lab feed", id, parse(doc), moved, true, later); e == nil {
		t.Fatal("changed address accepted")
	}
	line := "line-1"
	viaLine := got
	viaLine.FetchLineID = &line
	if _, _, e = subscriptionCandidate(next, "Lab feed", id, parse(doc), viaLine, true, later); e == nil {
		t.Fatal("line fetch bypassed")
	}
	if dueSubscriptions(strings.Replace(refreshed, `"fetchLineID":"direct"`, `"fetchLineID":"line-1"`, 1), later.Add(24*time.Hour), nil) != nil {
		t.Fatal("line-fetched source scheduled")
	}
	secret := strings.Replace(doc, `"vpn_server"`, `"vpn_password":"fixture-only","vpn_server"`, 1)
	if imported, err := importSubscription(secret, "fresh", false); err == nil {
		_, _, e = subscriptionCandidate(lib, "Lab feed", "fresh", imported, sourceLink{URL: link}, false, now)
	} else {
		e = err
	}
	if e == nil || strings.Contains(e.Error(), "fixture-only") {
		t.Fatal("credential subscription", e)
	}
	// A local file cannot overwrite a subscription.
	if _, _, e = previewSource(refreshed, "Lab feed", []byte(doc), id); e == nil {
		t.Fatal("file update of subscription accepted")
	}
}

func TestSubscriptionURLChecks(t *testing.T) {
	for _, bad := range []string{"http://a.example/x", "https://user@a.example/x", "https://a.example/x#f", "ftp://a", "", "https:///x"} {
		if _, e := checkSubscriptionURL(bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	if u, e := checkSubscriptionURL(" https://a.example/x?token=1 "); e != nil || u != "https://a.example/x?token=1" {
		t.Fatal(u, e)
	}
}

func TestSubscriptionFetchJob(t *testing.T) {
	saved := fetchSubscription
	defer func() { fetchSubscription = saved }()
	doc := `{"lines":[{"id":"v","name":"First","enabled":true,"type":"vpn","vpn_server":"lab.invalid"}],"scenarios":[{"id":"work","name":"Lab","default_line_id":"v"}],"active_scenario_id":"work"}`
	calls := 0
	fetchSubscription = func(_ context.Context, link string) ([]byte, error) {
		calls++
		return []byte(doc), nil
	}
	j := fetchJob(context.Background(), subscriptionJob{id: "s1", link: sourceLink{URL: "https://a.example/x"}})
	if j.err != nil || len(j.imported) == 0 || calls != 1 {
		t.Fatal(j.err, calls)
	}
	line := "line-1"
	j = fetchJob(context.Background(), subscriptionJob{id: "s1", link: sourceLink{URL: "https://a.example/x", FetchLineID: &line}})
	if j.err != errLineFetch || calls != 1 {
		t.Fatal("line fetch went direct")
	}
}

func TestSubscriptionSummary(t *testing.T) {
	text := subscriptionSummary(catalog{}, catalog{}, "Feed", importCounts{Lines: 2}, sourceLink{URL: "https://feed.example.invalid/a?token=secret", RefreshInterval: 86400})
	if !strings.Contains(text, "新增订阅 · Feed") || !strings.Contains(text, "feed.example.invalid") || !strings.Contains(text, "每天") || strings.Contains(text, "token") {
		t.Fatal(text)
	}
}
