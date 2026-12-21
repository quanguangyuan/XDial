package main

import "testing"

func TestSelectionReasonMacWording(t *testing.T) {
	for _, c := range []struct {
		ssid, country string
		matched       bool
		want          string
	}{
		{"Office", "", true, "已连上 Wi-Fi「Office」"},
		{"", "cn", true, "网络出口在中国大陆"},
		{"", "CN", false, "网络出口在中国大陆，保持当前选择"},
		{"", "", false, "当前网络没有对应场景，保持当前选择"},
		{"", "ZZ", true, "网络出口在ZZ"},
	} {
		if got := selectionReason(c.ssid, c.country, c.matched); got != c.want {
			t.Fatalf("%+v: %s", c, got)
		}
	}
}
