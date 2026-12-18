package mobile

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const testProfile = `{"extension_metadata":{"keep":true},"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"office","match_ssids":["Office"," Office-Guest "],"default_line_id":"direct"},{"id":"home","default_line_id":"direct"},{"id":"abroad","default_line_id":"direct"}],"active_scenario_id":"office"}`

func controller(t *testing.T) *ScenarioController {
	t.Helper()
	c, err := NewScenarioController(testProfile, `{"JP":"home","SG":"missing","*":"abroad"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestPickerMatchesAppleBehavior(t *testing.T) {
	c := controller(t)
	for _, tc := range []struct{ ssid, country, want, reason string }{
		{"Office", "JP", "office", "wifi"}, {" Office-Guest ", "NZ", "office", "wifi"},
		{"office", "JP", "home", "country"}, {"Home", "nz", "abroad", "country"},
		{"", "SG", "", ""}, {"", "日本", "", ""}, {"", "", "", ""}, {"Home", "", "", ""},
	} {
		p := pickScenario(c.scenarios, c.regions, tc.ssid, tc.country)
		if tc.want == "" {
			if p != nil {
				t.Fatalf("unexpected pick %+v", p)
			}
			continue
		}
		if p == nil || p.ScenarioID != tc.want || p.Reason != tc.reason {
			t.Fatalf("%+v got %+v", tc, p)
		}
	}
}
func TestManualOverrideDiscardsLateSurveyAndFailedCandidate(t *testing.T) {
	c := controller(t)
	ticket := c.BeginSurvey()
	if err := c.SetConnected(true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SelectScenario("home"); err != nil {
		t.Fatal(err)
	}
	token := c.state.Pending.Token
	if c.state.Selected != "office" || c.state.Active != "office" || c.state.Automatic {
		t.Fatal("proposal changed active state")
	}
	if _, err := c.CompleteSurvey(ticket, "", "NZ", 1000); err != nil {
		t.Fatal(err)
	}
	if c.state.Pending.ScenarioID != "home" {
		t.Fatal("late survey overwrote user choice")
	}
	candidate, err := c.ProfileForProposal(token)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	json.Unmarshal([]byte(candidate), &document)
	if document["active_scenario_id"] != "home" || document["extension_metadata"] == nil {
		t.Fatal("projection lost data")
	}
	if err := c.Abort(token); err != nil {
		t.Fatal(err)
	}
	if c.state.Selected != "office" || c.state.Active != "office" {
		t.Fatal("failed candidate replaced active session")
	}
	if err := c.Commit(token, 1000); err == nil {
		t.Fatal("stale commit accepted")
	}
}
func TestAutomaticBounceGuardOnlyRecordsSuccessfulCommits(t *testing.T) {
	c := controller(t)
	c.SetConnected(true)
	c.CompleteSurvey(c.BeginSurvey(), "", "JP", 1000)
	c.Abort(c.state.Pending.Token)
	c.CompleteSurvey(c.BeginSurvey(), "", "JP", 1001)
	c.Commit(c.state.Pending.Token, 1001)
	c.CompleteSurvey(c.BeginSurvey(), "Office", "", 61001)
	if c.state.Pending != nil {
		t.Fatal("automatic bounce allowed")
	}
	c.CompleteSurvey(c.BeginSurvey(), "", "NZ", 61002)
	if c.state.Pending == nil || c.state.Pending.ScenarioID != "abroad" {
		t.Fatal("third scenario incorrectly suppressed")
	}
	c.Abort(c.state.Pending.Token)
	c.CompleteSurvey(c.BeginSurvey(), "Office", "", 602002)
	if c.state.Pending == nil || c.state.Pending.ScenarioID != "office" {
		t.Fatal("expired bounce guard persisted")
	}
}
func TestSurveyTicketsAndUnknownTargets(t *testing.T) {
	c := controller(t)
	old := c.BeginSurvey()
	fresh := c.BeginSurvey()
	c.CompleteSurvey(old, "", "JP", 0)
	if c.state.Pending != nil {
		t.Fatal("obsolete survey accepted")
	}
	c.CompleteSurvey(fresh, "", "NZ", 0)
	token := c.state.Pending.Token
	if _, err := c.SelectScenario("home"); err == nil {
		t.Fatal("concurrent transaction accepted")
	}
	c.Abort(token)
	if _, err := c.SelectScenario("missing"); err == nil || !c.state.Automatic {
		t.Fatal("invalid manual target mutated preference")
	}
	if _, err := c.CompleteSurvey(fresh, "", "JP", 0); err != nil || c.state.Pending != nil {
		t.Fatal("consumed survey accepted")
	}
}

func TestIncompleteSelectedScenarioDoesNotBlockPicker(t *testing.T) {
	raw := `{"lines":[{"id":"direct","type":"direct","enabled":true},{"id":"empty","type":"selector","enabled":true}],"scenarios":[{"id":"bad","default_line_id":"empty"},{"id":"good","default_line_id":"direct"}],"active_scenario_id":"bad"}`
	c, err := NewScenarioController(raw, "{}", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.SelectScenario("good"); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkSurveyBounceScope(t *testing.T) {
	for _, tc := range []struct {
		name, path, ssid string
		at               int64
		want             bool
	}{
		{"same network", "wifi:gw1", "Cafe", 601000, false},
		{"unchanged after trim", "wifi:gw1", " Cafe ", 61000, false},
		{"new access point name", "wifi:gw1", "Hotel", 61000, true},
		{"different gateway", "wifi:gw2", "Cafe", 61000, true},
		{"cellular", "cell:", "", 61000, true},
		{"expired", "wifi:gw1", "Cafe", 601001, true},
		{"unavailable path", "", "Hotel", 61000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewScenarioController(testProfile, `{"CN":"office","*":"abroad"}`, true)
			if err != nil {
				t.Fatal(err)
			}
			if err = c.SetConnected(true); err != nil {
				t.Fatal(err)
			}
			raw, err := c.CompleteNetworkSurvey(c.BeginSurvey(), "Cafe", "JP", "wifi:gw1", 1000)
			if err != nil || c.state.Pending == nil {
				t.Fatal(raw, err)
			}
			if strings.Contains(raw, "Cafe") || strings.Contains(raw, "gw1") {
				t.Fatal("network identity leaked")
			}
			if err = c.Commit(c.state.Pending.Token, 1000); err != nil {
				t.Fatal(err)
			}
			raw, err = c.CompleteNetworkSurvey(c.BeginSurvey(), tc.ssid, "CN", tc.path, tc.at)
			if err != nil || (c.state.Pending != nil) != tc.want || c.state.Active != "abroad" {
				t.Fatal(raw, err)
			}
			if tc.want && c.state.Pending.ScenarioID != "office" {
				t.Fatal(raw)
			}
		})
	}
}

func TestNetworkSurveyMatrix(t *testing.T) {
	const profile = `{"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"office","match_ssids":["Office"],"default_line_id":"direct"},{"id":"cn","default_line_id":"direct"},{"id":"hkmo","default_line_id":"direct"},{"id":"abroad","default_line_id":"direct"}],"active_scenario_id":"%s"}`
	for _, start := range []string{"office", "cn", "hkmo", "abroad"} {
		for _, live := range []bool{true, false} {
			for _, tc := range []struct{ ssid, country, want string }{
				{"Office", "CN", "office"}, {"Office", "JP", "office"}, {"", "CN", "cn"}, {"Cafe", "cn", "cn"},
				{"Cafe", "HK", "hkmo"}, {"", "MO", "hkmo"}, {"", "JP", "abroad"}, {"Cafe", "US", "abroad"},
				{"", "", ""}, {"Cafe", "", ""}, {"", "?", ""}, {"office", "CN", "cn"},
			} {
				c, err := NewScenarioController(fmt.Sprintf(profile, start), `{"CN":"cn","HK":"hkmo","MO":"hkmo","*":"abroad"}`, true)
				if err != nil {
					t.Fatal(err)
				}
				if err = c.SetConnected(live); err != nil {
					t.Fatal(err)
				}
				if c.NeedsCountrySurvey(tc.ssid) == (tc.ssid == "Office") {
					t.Fatal(tc)
				}
				_, err = c.CompleteNetworkSurvey(c.BeginSurvey(), tc.ssid, tc.country, "wifi:gw", 1000)
				if err != nil {
					t.Fatal(err)
				}
				if p := c.state.Pending; p != nil {
					if p.ScenarioID == start || c.Commit(p.Token, 1000) != nil {
						t.Fatal(tc, c.Snapshot())
					}
				}
				want := tc.want
				if want == "" {
					want = start
				}
				if c.state.Selected != want || live && c.state.Active != want {
					t.Fatal(start, live, tc, c.Snapshot())
				}
			}
		}
	}
}
