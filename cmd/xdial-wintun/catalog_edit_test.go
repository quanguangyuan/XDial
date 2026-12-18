package main

import (
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

const editFixture = `{
 "schemaVersion":3,"activeProfileID":"global-configuration","editingProfileID":"local",
 "futureRoot":9007199254740993,"runtimeMetadata":{"mobile_automatic":true,"futureMeta":[1,2]},
 "profiles":[{"id":"local","name":"Local","futureRecord":true,"profile":{
  "profile_id":"local","futureProfile":true,
  "lines":[
   {"id":"direct","type":"direct","enabled":true,"futureDirect":true},
   {"id":"free","name":"Free","type":"vpn","enabled":true,"vpn_server":"one.invalid","futureLine":9007199254740993},
   {"id":"off","type":"vpn","enabled":false,"vpn_server":"off.invalid"},
   {"id":"other","type":"tailscale","enabled":true}],
  "rule_sets":[{"id":"r","type":"manual","enabled":false}]
 }}],
 "scenarios":[{"id":"a","name":"A","default_line_id":"direct"},
  {"id":"b","name":"B","default_line_id":"direct","icon":"test","match_ssids":["sample"],"futureScene":true,
   "bindings":[{"rule_set_id":"r","line_id":"other","futureBinding":true}]}],
 "activeScenarioID":"a","scenarioSources":{"a":"local","b":"local"}
}`

func editTestProfile(t *testing.T, lib string) *config.Profile {
	t.Helper()
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		t.Fatal("invalid test library")
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		t.Fatal("invalid projection")
	}
	return p
}
func editTestApply(t *testing.T, lib string, e catalogEdit) string {
	t.Helper()
	out, err := editLibrary(lib, e)
	if err != nil || out == "" {
		t.Fatal("unexpected edit failure")
	}
	editTestProfile(t, out)
	return out
}
func editTestReject(t *testing.T, lib string, e catalogEdit) {
	t.Helper()
	out, err := editLibrary(lib, e)
	if out != "" || err == nil {
		t.Fatal("unsafe edit accepted")
	}
	if strings.Contains(err.Error(), "SENSITIVE") || strings.Contains(err.Error(), ".invalid") || len([]rune(err.Error())) > 40 {
		t.Fatal("unsafe error message")
	}
}
func editTestPreserved(t *testing.T, out string) {
	t.Helper()
	for _, fragment := range []string{`"futureRoot":9007199254740993`, `"futureMeta":[1,2]`, `"futureRecord":true`, `"futureProfile":true`, `"futureDirect":true`, `"futureLine":9007199254740993`, `"futureScene":true`, `"futureBinding":true`} {
		if !strings.Contains(out, fragment) {
			t.Fatal("lost extension field")
		}
	}
	if strings.Contains(out, "identity_profile_id") {
		t.Fatal("runtime owner leaked into storage")
	}
}

func TestEditSceneLifecycle(t *testing.T) {
	lib := editTestApply(t, editFixture, catalogEdit{op: "scene", id: "b", name: "  办公  ", lineID: "free"})
	p := editTestProfile(t, lib)
	s := p.Scenarios[1]
	if p.ActiveScenarioID != "a" || !strings.Contains(lib, `"mobile_automatic":true`) || s.ID != "b" || s.Name != "办公" || s.DefaultLineID != "free" || len(s.Bindings) != 1 || s.Bindings[0].LineID != "other" || s.Icon != "test" || len(s.MatchSSIDs) != 1 {
		t.Fatal("scene edit changed unrelated state")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "select", id: "b"})
	if editTestProfile(t, lib).ActiveScenarioID != "b" || !strings.Contains(lib, `"mobile_automatic":false`) {
		t.Fatal("manual selection failed")
	}
	editTestPreserved(t, lib)
	editTestReject(t, lib, catalogEdit{op: "removeScene", id: "b"})
	lib = editTestApply(t, lib, catalogEdit{op: "removeScene", id: "a"})
	if len(editTestProfile(t, lib).Scenarios) != 1 || !strings.Contains(lib, `"scenarioSources":{"b":"local"}`) {
		t.Fatal("scene ownership not cleaned up")
	}
	add := catalogEdit{op: "scene", name: "New", lineID: "direct"}
	lib = editTestApply(t, editFixture, add)
	p = editTestProfile(t, lib)
	if len(p.Scenarios) != 3 || p.ActiveScenarioID != p.Scenarios[2].ID || p.ActiveScenario().Name != "New" || len(p.ActiveScenario().Bindings) != 0 || !strings.Contains(lib, `"mobile_automatic":false`) {
		t.Fatal("new scene not selected")
	}
	if editTestProfile(t, editTestApply(t, editFixture, add)).ActiveScenarioID == p.ActiveScenarioID {
		t.Fatal("reused scene ID")
	}
	editTestPreserved(t, lib)
}

func TestEditVPNLifecycle(t *testing.T) {
	add := catalogEdit{op: "vpn", name: " New ", server: "test.invalid:443", enabled: true}
	lib := editTestApply(t, editFixture, add)
	p := editTestProfile(t, lib)
	if len(p.Lines) != 5 {
		t.Fatal("missing new VPN")
	}
	line := p.Lines[4]
	if line.ID == "" || line.IdentityProfileID != "local" || line.Type != config.LineTypeVPN || line.Name != "New" || line.VPNServer != add.server || !line.Enabled || strings.Contains(lib, "vpn_password") || strings.Contains(lib, "vpn_username") {
		t.Fatal("invalid new VPN")
	}
	if editTestProfile(t, editTestApply(t, editFixture, add)).Lines[4].ID == line.ID {
		t.Fatal("reused VPN ID")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "vpn", id: "free", name: "Changed", server: "192.0.2.1:8443"})
	updated := editTestProfile(t, lib).FindLine("free")
	if updated == nil || updated.Name != "Changed" || updated.Enabled || updated.VPNServer != "192.0.2.1:8443" {
		t.Fatal("wrong VPN edit")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "removeVPN", id: line.ID})
	if editTestProfile(t, lib).FindLine(line.ID) != nil || !strings.Contains(lib, `"mobile_automatic":true`) {
		t.Fatal("wrong VPN removal")
	}
	editTestPreserved(t, lib)
}

func TestEditCredentials(t *testing.T) {
	for _, field := range []string{`"vpn_username":"SENSITIVE"`, `"vpn_password":"SENSITIVE"`, `"vpn_username":"SENSITIVE","vpn_password":"SENSITIVE"`} {
		lib := strings.Replace(editFixture, `"futureLine"`, field+`,"futureLine"`, 1)
		editTestReject(t, lib, catalogEdit{op: "removeVPN", id: "free"})
		e := catalogEdit{op: "vpn", id: "free", name: "Rename", server: "one.invalid:8443", enabled: true}
		editTestReject(t, lib, e)
		e.server = "one.invalid"
		out := editTestApply(t, lib, e)
		before, after := editTestProfile(t, lib).FindLine("free"), editTestProfile(t, out).FindLine("free")
		if before.VPNUsername != after.VPNUsername || before.VPNPassword != after.VPNPassword || after.Name != "Rename" {
			t.Fatal("credential preservation failed")
		}
	}
}

const editRemote = `{"id":"remote","source":{"url":"https://source.invalid/SENSITIVE","fetchLineID":"free"},"profile":{"lines":[{"id":"sub","type":"vpn","enabled":true,"vpn_server":"sub.invalid"}]}}`

func TestEditRemote(t *testing.T) {
	lib := strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+editRemote+",", 1)
	lib = strings.Replace(lib, `"b":"local"`, `"b":"remote"`, 1)
	lib = strings.Replace(lib, `"editingProfileID":"local"`, `"editingProfileID":"remote"`, 1)
	lib = editTestApply(t, lib, catalogEdit{op: "select", id: "b"})
	lib = editTestApply(t, lib, catalogEdit{op: "select", id: "a"})
	for _, e := range []catalogEdit{
		{op: "scene", id: "b", name: "Change", lineID: "direct"}, {op: "removeScene", id: "b"},
		{op: "vpn", name: "New", server: "new.invalid"}, {op: "vpn", id: "sub", name: "Change", server: "sub.invalid", enabled: true}, {op: "removeVPN", id: "sub"},
		{op: "vpn", id: "free", name: "Change", server: "one.invalid"}, {op: "removeVPN", id: "free"},
	} {
		editTestReject(t, lib, e)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "vpn", id: "off", name: "Local", server: "off.invalid", enabled: true})
	if !strings.Contains(lib, editRemote) || !editTestProfile(t, lib).FindLine("off").Enabled {
		t.Fatal("wrong owner edited")
	}
	lib = strings.Replace(lib, `"editingProfileID":"remote"`, `"editingProfileID":"local"`, 1)
	editTestReject(t, lib, catalogEdit{op: "removeVPN", id: "sub"})
}

func TestEditReferences(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"default", `"default_line_id":"direct"`, `"default_line_id":"free"`},
		{"inactive binding", `"line_id":"other"`, `"line_id":"free"`},
		{"fetch", `"type":"manual"`, `"type":"url","fetch_line_id":"free"`},
		{"condition", `"type":"manual"`, `"type":"group","conditions":[{"id":"c","type":"url","fetch_line_id":"free"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := strings.Replace(editFixture, tc.from, tc.to, 1)
			editTestProfile(t, lib)
			editTestReject(t, lib, catalogEdit{op: "removeVPN", id: "free"})
			editTestReject(t, lib, catalogEdit{op: "vpn", id: "free", name: "Change", server: "one.invalid"})
			editTestApply(t, lib, catalogEdit{op: "vpn", id: "free", name: "Change", server: "one.invalid", enabled: true})
		})
	}
}

func TestEditRejected(t *testing.T) {
	for _, e := range []catalogEdit{
		{op: "SENSITIVE"}, {op: "select"}, {op: "select", id: "missing"}, {op: "removeScene", id: "missing"}, {op: "removeScene", id: "a"},
		{op: "scene", id: "missing", name: "New", lineID: "direct"}, {op: "scene", name: " ", lineID: "direct"}, {op: "scene", name: "New", lineID: "off"}, {op: "scene", name: "New", lineID: "missing"},
		{op: "vpn", name: "Bad", server: "SENSITIVE@gw.invalid"}, {op: "vpn", server: "gw.invalid"}, {op: "vpn", name: "a\nb", server: "gw.invalid"}, {op: "removeVPN"},
	} {
		editTestReject(t, editFixture, e)
	}
	for _, id := range []string{"missing", "direct", "other"} {
		editTestReject(t, editFixture, catalogEdit{op: "removeVPN", id: id})
		editTestReject(t, editFixture, catalogEdit{op: "vpn", id: id, name: "Changed", server: "new.invalid", enabled: true})
	}
	editTestReject(t, strings.Replace(editFixture, `"type":"vpn"`, `"type":"SENSITIVE"`, 1), catalogEdit{op: "select", id: "b"})
}

func TestEditValidVPNServer(t *testing.T) {
	label := strings.Repeat("a", 63)
	maxHost := strings.Repeat(label+".", 3) + label[:61]
	for i, s := range []string{"vpn", "VPN-1.example.invalid:443", "192.0.2.1", "255.255.255.255:65535", "a:1", maxHost, "3com.test"} {
		if !validVPNServer(s) {
			t.Errorf("rejected valid endpoint %d", i)
		}
	}
	for i, s := range []string{"", ":443", "a:", "a:0", "a:65536", "a:+1", "a:-1", "a:443:443", "a:https", "https://vpn.invalid", "user:pass@host", "a/", "a?b", "a#b", `a\b`, "a%20", " a", "a ", "a\n", "a.b:4 3", "[::1]:443", "::1", "[192.0.2.1]:443", "127.1", "127.0.0.256", "01.2.3.4", "0x7f000001", "2130706433", "a_b", "a..b", ".a", "a.", "a.-b", "a-.b", "域名.test", label + "b.test", maxHost + "a"} {
		if validVPNServer(s) {
			t.Errorf("accepted invalid endpoint %d", i)
		}
	}
}

func TestEditEmptyLibrary(t *testing.T) {
	lib := `{"schemaVersion":3,"activeProfileID":"global-configuration","editingProfileID":"local","profiles":[{"id":"local","profile":{}}]}`
	lib = editTestApply(t, lib, catalogEdit{op: "vpn", name: "First VPN", server: "vpn.invalid", enabled: true})
	p := editTestProfile(t, lib)
	if len(p.Lines) != 2 || strings.Contains(lib, `"type":"direct"`) {
		t.Fatal("unexpected stored lines")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "scene", name: "First scene", lineID: p.Lines[1].ID})
	s := editTestProfile(t, lib).ActiveScenario()
	if s == nil || s.DefaultLineID != p.Lines[1].ID || !strings.Contains(lib, `"mobile_automatic":false`) {
		t.Fatal("first scene not selected")
	}
}

func TestEditGroupReferences(t *testing.T) {
	// The core currently rejects VPN group members during library decoding.
	// Exercise the editor's independent reference checks directly.
	for _, group := range []config.Line{{GroupDefault: "free"}, {GroupMembers: []string{"other", "free"}}} {
		if !editReferenced(&config.Profile{Lines: []config.Line{group}}, nil, "free") {
			t.Fatal("missed group reference")
		}
	}
}

func TestEditSceneDefaultProtection(t *testing.T) {
	lib := strings.Replace(editFixture, `"name":"B"`, `"name":"B\u200b"`, 1)
	out := editTestApply(t, lib, catalogEdit{op: "scene", id: "b", name: "B", previousLineID: "direct", lineID: "free"})
	if editTestProfile(t, out).Scenarios[1].Name != "B\u200b" {
		t.Fatal("display label overwrote stored name")
	}
	sc := config.Scenario{ID: "subscene", Name: "Local", DefaultSubscriptionID: "sub"}
	p := config.Profile{Scenarios: []config.Scenario{sc}, Lines: []config.Line{{ID: "free", Type: config.LineTypeVPN, Enabled: true}}}
	draft := editObject{"scenarios": editJSON(p.Scenarios)}
	e := catalogEdit{op: "scene", id: sc.ID, name: "New", lineID: "free"}
	if editScene(draft, &p, e) == nil {
		t.Fatal("subscription fallback overwritten")
	}
	e.lineID = ""
	if err := editScene(draft, &p, e); err != nil || !strings.Contains(string(draft["scenarios"]), `"default_subscription_id":"sub"`) || !strings.Contains(string(draft["scenarios"]), `"name":"New"`) {
		t.Fatal("subscription rename failed")
	}
}
