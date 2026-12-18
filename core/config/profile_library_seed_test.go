package config

import (
	"strings"
	"testing"
)

const fetchSeed = `{"format":"xdial-mobile-seed","schema_version":1,"revision":3,
 "profile":{"profile_id":"legacy","lines":[{"id":"corp","type":"vpn","vpn_server":"VPN.invalid","enabled":true}],
 "rule_sets":[{"id":"r","type":"url","url":"https://rules.invalid/r","fetch_line_id":"corp"}]},
 "rule_set_fetch_line_history":{"r":["direct"]}}`

func fetchFixture(t *testing.T, extra string) string {
	t.Helper()
	profile := strings.Replace(libraryLegacy, `"rule_sets":[]`, `"rule_sets":[{"id":"r","type":"url","name":"R","enabled":true,"url":"https://rules.invalid/r","format":"srs","extra":42`+extra+`}]`, 1)
	raw, err := NewProfileLibrary(profile)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The revision digest changes even if the only edit is the migration marker.
func fetchRuntime(t *testing.T, raw string) libraryObject {
	t.Helper()
	library, err := decodeLibrary(raw)
	if err != nil {
		t.Fatal(err)
	}
	runtime := library.runtime()
	delete(runtime, "library_revision")
	return runtime
}

func TestSeedFetchUpgrade(t *testing.T) {
	for _, extra := range []string{"", `,"fetch_line_id":"direct"`} {
		original := fetchFixture(t, extra)
		migrated, err := MigrateProfileLibraryFetchLines(original, fetchSeed)
		if err != nil {
			t.Fatal(err)
		}
		expected := fetchRuntime(t, original)
		rules := libraryObjects(expected, "rule_sets")
		rules[0]["fetch_line_id"] = libraryJSON("vpn")
		expected["rule_sets"] = libraryJSON(rules)
		if string(libraryJSON(expected)) != string(libraryJSON(fetchRuntime(t, migrated))) {
			t.Fatal("migration did not change exactly the fetch line")
		}
		after, err := ProfileLibraryRuntime(migrated)
		if err != nil {
			t.Fatal(err)
		}
		edited, err := ApplyProfileLibraryRuntime(migrated, strings.Replace(after, `"fetch_line_id":"vpn"`, `"fetch_line_id":"direct"`, 1))
		if err != nil {
			t.Fatal(err)
		}
		for _, seed := range []string{fetchSeed, strings.Replace(fetchSeed, `"revision":3`, `"revision":2`, 1)} {
			if again, err := MigrateProfileLibraryFetchLines(edited, seed); err != nil || again != edited {
				t.Fatal("replayed migration over edit", err)
			}
		}
	}
}

func TestSeedFetchPreservesLocalChanges(t *testing.T) {
	raw := fetchFixture(t, "")
	for name, doc := range map[string]string{
		"edited URL":        strings.ReplaceAll(raw, "rules.invalid", "user.invalid"),
		"different gateway": strings.ReplaceAll(raw, "vpn.invalid", "other.invalid"),
		"deleted rule":      func() string { r, _ := NewProfileLibrary(libraryLegacy); return r }(),
		"custom line":       fetchFixture(t, `,"fetch_line_id":"vpn"`),
		"imported baseline": strings.Replace(raw, `"profile":{`, `"baseline":{"custom":true},"profile":{`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			seed := fetchSeed
			if name == "custom line" {
				seed = strings.Replace(seed, `"fetch_line_id":"corp"`, `"fetch_line_id":"direct"`, 1)
			}
			before := fetchRuntime(t, doc)
			next, err := MigrateProfileLibraryFetchLines(doc, seed)
			if err != nil {
				t.Fatal(err)
			}
			after := fetchRuntime(t, next)
			if string(libraryJSON(before)) != string(libraryJSON(after)) {
				t.Fatal("unexpected edit", err)
			}
		})
	}
	if next, err := MigrateProfileLibraryFetchLines(raw, strings.Replace(fetchSeed, `"rule_set_fetch_line_history"`, `"other"`, 1)); err != nil || next != raw {
		t.Fatal("missing history", err)
	}
	if _, err := MigrateProfileLibraryFetchLines(raw, strings.Replace(fetchSeed, `["direct"]`, `["unknown"]`, 1)); err == nil {
		t.Fatal("accepted invalid history")
	}
}

func TestSeedFetchUsesLocalVPNIdentity(t *testing.T) {
	seed := &Profile{Lines: []Line{{ID: "corp", Type: LineTypeVPN, VPNServer: "vpn.invalid", Enabled: true}}}
	gateway := Line{ID: "corp", Type: LineTypeVPN, VPNServer: "vpn.invalid", Enabled: true}
	other := gateway
	other.ID = "other"
	disabled := gateway
	disabled.Enabled = false
	another := other
	another.ID = "another"
	for _, tc := range []struct {
		name  string
		lines []Line
		want  string
	}{
		{"exact", []Line{gateway, other}, "corp"},
		{"renamed", []Line{other}, "other"},
		{"disabled", []Line{disabled, other}, ""},
		{"ambiguous", []Line{another, other}, ""},
		{"removed", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := seedFetchLine(seed, &Profile{Lines: tc.lines}, "corp"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSeedFetchGlobalGroups(t *testing.T) {
	for _, kind := range []string{"selector", "urltest"} {
		t.Run(kind, func(t *testing.T) {
			lines := `{"id":"proxy","type":"anytls","enabled":true,"anytls_server":"proxy.invalid","anytls_port":443,"anytls_password":"fixture"},{"id":"group","type":"` + kind + `","enabled":true,"group_members":["proxy"]}`
			seed := strings.Replace(fetchSeed, `"lines":[`, `"lines":[`+lines+",", 1)
			seed = strings.Replace(seed, `"fetch_line_id":"corp"`, `"fetch_line_id":"group"`, 1)
			for _, tc := range []struct{ name, lines, want string }{
				{"available", lines, "group"},
				{"disabled member", strings.Replace(lines, `"enabled":true`, `"enabled":false`, 1), "direct"},
				{"empty", strings.Replace(lines, `["proxy"]`, `[]`, 1), "direct"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					original := strings.Replace(libraryLegacy, `"lines":[`, `"lines":[`+tc.lines+",", 1)
					original = strings.Replace(original, `"rule_sets":[]`, `"rule_sets":[{"id":"r","type":"url","url":"https://rules.invalid/r","enabled":true}]`, 1)
					raw, err := NewProfileLibrary(original)
					if err != nil {
						t.Fatal(err)
					}
					migrated, err := MigrateProfileLibraryFetchLines(raw, seed)
					if err != nil {
						t.Fatal(err)
					}
					runtime, err := ProfileLibraryRuntime(migrated)
					if err != nil {
						t.Fatal(err)
					}
					p, err := ParseRuntimeProfile([]byte(runtime))
					if err != nil {
						t.Fatal(err)
					}
					if got := p.FindRuleSet("r").EffectiveFetchLineID(); got != tc.want {
						t.Fatalf("got %q, want %q", got, tc.want)
					}
				})
			}
		})
	}
}
