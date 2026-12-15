package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestSceneOrderRoundTrip(t *testing.T) {
	for _, lib := range []string{editFixture, autoFixture(t)} {
		old, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		first, second := old.scenes[0].id, old.scenes[1].id
		changed := editTestApply(t, lib, catalogEdit{op: "sceneDown", id: first, index: 0})
		next, err := projectLibrary(changed)
		if err != nil || next.active != old.active || next.automatic != old.automatic || next.scenes[0].id != second || !reflect.DeepEqual(next.mappings, old.mappings) {
			t.Fatal("selection or mapping changed", err)
		}
		a, err := old.policy(lib)
		if err != nil {
			t.Fatal(err)
		}
		b, err := next.policy(changed)
		if err != nil {
			t.Fatal(err)
		}
		for _, ssid := range []string{"sample", "Home", "Lab Office", ""} {
			left, err1 := a.pick(ssid, "US")
			right, err2 := b.pick(ssid, "US")
			if err1 != nil || err2 != nil || left != right {
				t.Fatal("automatic selection changed")
			}
		}
		restored := editTestApply(t, changed, catalogEdit{op: "sceneUp", id: first, index: 1})
		if !reflect.DeepEqual(editTestProfile(t, lib), editTestProfile(t, restored)) || strings.Contains(lib, "futureScene") && !strings.Contains(restored, "futureScene") {
			t.Fatal("round trip")
		}
	}
}
func TestSceneOrderProtection(t *testing.T) {
	for _, e := range []catalogEdit{{op: "sceneUp", id: "a"}, {op: "sceneDown", id: "b", index: 1}, {op: "sceneDown", id: "b"}, {op: "sceneDown", id: "a", index: -1}} {
		editTestReject(t, editFixture, e)
	}
	remote := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	remote = strings.Replace(remote, "\"b\":\"local\"", "\"b\":\"remote\"", 1)
	overlap := strings.Replace(editFixture, "\"name\":\"A\"", "\"name\":\"A\",\"match_ssids\":[\" sample \"]", 1)
	for _, lib := range []string{remote, overlap} {
		editTestReject(t, lib, catalogEdit{op: "sceneDown", id: "a"})
		editTestReject(t, lib, catalogEdit{op: "sceneUp", id: "b", index: 1})
	}
}
