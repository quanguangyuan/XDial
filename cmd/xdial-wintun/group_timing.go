package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/json/badoption"
)

const (
	keepTestURL = iota
	replaceTestURL
	resetTestURL
)

type groupTiming struct {
	interval, address string
	action            int
}

// Parse the same duration syntax and idle bound as the URLTest outbound.
func validTestInterval(value string) bool {
	if value == "" {
		return true
	}
	var d badoption.Duration
	return json.Unmarshal(editJSON(value), &d) == nil && d.Build() > 0 && d.Build() <= C.DefaultURLTestIdleTimeout
}

func validTestURL(value string) bool {
	if strings.ContainsAny(value, "#\\") || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if port := u.Port(); port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return false
		}
	}
	return true
}

// Preserve an existing URL verbatim unless the user explicitly replaces or
// clears it. Never copy it into the tray projection or an error message.
func (v groupTiming) patch(group editObject) error {
	interval, address := strings.TrimSpace(v.interval), strings.TrimSpace(v.address)
	if !validTestInterval(interval) {
		return errors.New("请输入大于零且不超过 30 分钟的间隔，例如 3m。留空使用默认值。")
	}
	if v.action != replaceTestURL && address != "" {
		return errors.New("填写新地址后，请选择“替换地址”或清空输入。")
	}
	switch v.action {
	case keepTestURL:
	case replaceTestURL:
		if !validTestURL(address) {
			return errors.New("请填写有效的 HTTP 或 HTTPS 地址，不含账号、密码或片段。")
		}
		group["group_url"] = editJSON(address)
	case resetTestURL:
		delete(group, "group_url")
	default:
		return editInvalid
	}
	if interval == "" {
		delete(group, "group_interval")
	} else {
		group["group_interval"] = editJSON(interval)
	}
	return nil
}
