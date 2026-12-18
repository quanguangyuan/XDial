//go:build !windows

package libbox

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

type testRuleAssets map[string][]byte

func (a testRuleAssets) ReadRuleAsset(name string, limit int64) []byte { return a[name] }

const testAssetManifest = `{"https://rules.example.invalid/list.json":"list.srs"}`

func TestAndroidBundledOfflineStartAndRefresh(t *testing.T) {
	root := t.TempDir()
	raw := strings.Replace(androidRemoteProfile, `"source"`, `"srs"`, 1)
	old := encodeRuleSetBinary(t, []byte(`{"version":3,"rules":[{"domain":["old.invalid"]}]}`))
	fresh := encodeRuleSetBinary(t, []byte(`{"version":3,"rules":[{"domain":["new.invalid"]}]}`))
	assets := testRuleAssets{"manifest.json": []byte(testAssetManifest), "list.srs": old}
	SeedAndroidRuleSets(raw, root, assets)
	item := offlineTestInfo(t, raw, root)
	if item.State != "stale" {
		t.Fatalf("expected usable stale seed, got %s", item.State)
	}
	l := New(nil)
	protector := &testSocketProtector{err: errors.New("no network")}
	l.SetSocketProtector(protector)
	if _, err := l.PrepareAndroidConfig(raw, `["192.0.2.53"]`, root, nil); err != nil || protector.fd != 0 {
		t.Fatalf("offline preparation failed: %v, fd=%d", err, protector.fd)
	}
	profile, err := config.ParseRuntimeProfile([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	pending, err := materializeNERuleSetsWithFetchForRule(profile, root, func(*config.RuleSet) neRuleSetFetcher { t.Fatal("download before commit"); return nil }, nil)
	if err != nil || len(pending) != 1 {
		t.Fatalf("refresh not scheduled: %v %v", pending, err)
	}
	check := func(want []byte) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(root, "xdial-rule-sets", item.CacheKey))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("unexpected cache: %v", err)
		}
	}
	current := func() bool { return true }
	failed := refreshAndroidRuleCopies(context.Background(), pending, func(pendingNERuleSetRefresh) ([]byte, error) { return nil, errors.New("offline") }, current)
	if failed.Failed != 1 {
		t.Fatal(failed)
	}
	check(old)
	success := refreshAndroidRuleCopies(context.Background(), pending, func(pendingNERuleSetRefresh) ([]byte, error) { return fresh, nil }, current)
	if success.Updated != 1 {
		t.Fatal(success)
	}
	SeedAndroidRuleSets(raw, root, assets)
	check(fresh)
	if offlineTestInfo(t, raw, root).State != "valid" {
		t.Fatal("replaced refreshed timestamp")
	}
	// If a refresh wins between the initial read and publication, keep it.
	if err := storeNERuleSetCache(pending[0].LocalPath, old, true); err != nil {
		t.Fatal(err)
	}
	check(fresh)
}

func TestAndroidBundledRulesIgnoreUnusableAssets(t *testing.T) {
	binary := strings.Replace(androidRemoteProfile, `"source"`, `"binary"`, 1)
	valid := encodeRuleSetBinary(t, []byte(`{"version":3,"rules":[{"domain":["a.invalid"]}]}`))
	for _, tc := range []struct {
		name, profile, manifest, file string
		data                          []byte
	}{
		{"public", binary, "", "", nil},
		{"broken manifest", binary, "{", "list.srs", valid},
		{"wrong url", strings.ReplaceAll(binary, "list.json", "other.json"), testAssetManifest, "list.srs", valid},
		{"wrong format", androidRemoteProfile, testAssetManifest, "list.srs", valid},
		{"disabled", strings.Replace(binary, `"type":"url","enabled":true`, `"type":"url","enabled":false`, 1), testAssetManifest, "list.srs", valid},
		{"path traversal", binary, strings.Replace(testAssetManifest, "list.srs", "../list.srs", 1), "../list.srs", valid},
		{"invalid SRS", binary, testAssetManifest, "list.srs", []byte("bad")},
		{"missing", binary, testAssetManifest, "list.srs", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			SeedAndroidRuleSets(tc.profile, root, testRuleAssets{"manifest.json": []byte(tc.manifest), tc.file: tc.data})
			if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
				t.Fatal("unexpected bundled copy", err)
			}
		})
	}
}
