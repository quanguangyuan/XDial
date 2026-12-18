package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Inspect compiler output only. Never persist the generated document, expose
// raw compiler diagnostics or implement matching in the Windows shell.
var errScenario = errors.New("无法编译此场景，请检查线路、规则和当前入口支持的类型")

type previewRule struct {
	Outbound, Server string
	Domains          json.RawMessage `json:"domain_suffix"`
	IPs              json.RawMessage `json:"ip_cidr"`
	Set              json.RawMessage `json:"rule_set"`
	Invert           bool
}

func (r previewRule) category() string {
	kind := "组合或其他条件"
	switch {
	case len(r.Domains) > 0:
		kind = "域名后缀"
	case len(r.IPs) > 0:
		kind = "网段"
	case len(r.Set) > 0:
		kind = "规则集"
	}
	if r.Invert {
		return "排除 · " + kind
	}
	return kind
}
func resolverLabel(tag string) string {
	switch tag {
	case config.TransparentEnterpriseDNSTag:
		return "VPN DNS"
	case config.MobileDirectDNSTag:
		return "直连 DNS"
	case config.MobilePublicDNSTag:
		return "公共 DNS"
	default:
		return "其他解析策略"
	}
}
func previewLabel(name string) string {
	r := []rune(safeLabel(name))
	if len(r) > 36 {
		return string(r[:35]) + "…"
	}
	return string(r)
}
func (c catalog) scenarioPlan(lib, id string, target netip.Prefix) (string, error) {
	if err := c.checkSnapshot(lib); err != nil {
		return "", err
	}
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", errLibrary
	}
	p.ActiveScenarioID = id
	if id == "" || p.ActiveScenario() == nil {
		return "", errScenario
	}
	scope := scopedPreview(p, target)
	full, err := fullPlan(p)
	if err != nil {
		return scope + "\n\n完整场景 · " + errScenario.Error(), nil
	}
	return scope + "\n\n完整场景 · " + full, nil
}
func fullPlan(p *config.Profile) (string, error) {
	plan, err := config.BuildConnectionPlan(p)
	if err != nil {
		return "", errScenario
	}
	data, err := config.GenerateSingBoxFor(p, 0, "", config.PlatformNE, "")
	if err != nil {
		return "", errScenario
	}
	defer clear(data)
	var doc struct {
		Route, DNS struct {
			Final string
			Rules []previewRule
		}
	}
	if json.Unmarshal(data, &doc) != nil || doc.Route.Final == "" || doc.DNS.Final == "" {
		return "", errScenario
	}
	labels := map[string]string{"direct": "直连", "vpn": "VPN"}
	for _, task := range plan.Tasks {
		if task.Kind != config.ConnectionTaskLine {
			continue
		}
		l := p.FindLine(task.ResourceID)
		if l == nil {
			continue
		}
		switch l.Type {
		case config.LineTypeVPN:
			labels["vpn"] = "VPN · " + previewLabel(l.Name)
		case config.LineTypeTailscale:
			labels["tailscale-"+l.ID] = "Tailscale · " + previewLabel(l.Name)
		default:
			labels["proxy-"+l.ID] = previewLabel(l.Name)
		}
	}
	label := func(tag string) string {
		if value := labels[tag]; value != "" {
			return value
		}
		return "其他出口"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · 离线编译，未应用\n默认出口　%s\n默认解析　%s\n", previewLabel(plan.Scenario.Name), label(doc.Route.Final), resolverLabel(doc.DNS.Final))
	if len(plan.Warnings) > 0 {
		fmt.Fprintf(&b, "配置提醒　%d 项，请检查停用或不可用的资源\n", len(plan.Warnings))
	}
	section := func(title string, rows []previewRule, dns bool) {
		fmt.Fprintf(&b, "\n%s\n", title)
		n := 0
		for _, r := range rows {
			if dns && r.Server == "" || !dns && r.Outbound == "" {
				continue
			}
			n++
			if n > 6 {
				continue
			}
			name := label(r.Outbound)
			if dns {
				name = resolverLabel(r.Server)
			}
			fmt.Fprintf(&b, "%d. %s → %s\n", n, r.category(), name)
		}
		if n == 0 {
			b.WriteString("无单独条目\n")
		} else if n > 6 {
			fmt.Fprintf(&b, "另有 %d 项\n", n-6)
		}
	}
	section("路由出口顺序", doc.Route.Rules, false)
	section("DNS 解析顺序", doc.DNS.Rules, true)
	b.WriteString("\n仅离线预览，不切换场景或接管系统 DNS。")
	return b.String(), nil
}
