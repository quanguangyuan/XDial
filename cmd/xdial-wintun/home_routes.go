package main

import (
	"github.com/kafeifei/xdial/core/config"
	"go4.org/netipx"
	"net/netip"
	"strings"
)

// Only an explicitly reviewed saved-account dial can request public IPv4.
// Legacy dialogs and CLI keep their private-only validation.
const internetMarker = "+ipv4:"

func dialSpace(publicOnly bool) *netipx.IPSet {
	var b netipx.IPSetBuilder
	b.AddPrefix(netip.MustParsePrefix("0.0.0.0/0"))
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"} {
		b.RemovePrefix(netip.MustParsePrefix(s))
	}
	if publicOnly {
		for _, p := range privateRanges {
			b.RemovePrefix(p)
		}
	}
	set, _ := b.IPSet()
	return set
}

var dialPublic = dialSpace(true)
var dialIPv4 = dialSpace(false)

// Only literal IPv4 rules are available offline. Exclude explicit direct
// addresses in binding order. DNS and downloaded sets cannot be inferred.
func internetPayload(p *config.Profile, sel systemSelection) (string, error) {
	sc := p.ActiveScenario()
	if sc == nil || sc.ID != sel.scene || sc.DefaultLineID != sel.line || sel.line == "" || sel.line == "direct" || sc.DefaultSubscriptionID != "" {
		return "", errSceneUnsupported
	}
	var denied netipx.IPSetBuilder
	for i := len(sc.Bindings) - 1; i >= 0; i-- {
		b := sc.Bindings[i]
		r := p.FindRuleSet(b.RuleSetID)
		if r == nil || (b.LineID != "direct" && b.LineID != sel.line) || r.Invert {
			return "", errSceneUnsupported
		}
		if !r.Enabled {
			continue
		}
		for _, s := range r.CIDRs {
			prefix, err := netip.ParsePrefix(s)
			if err != nil {
				return "", errSceneUnsupported
			}
			if !prefix.Addr().Is4() {
				continue
			}
			if b.LineID == "direct" {
				denied.AddPrefix(prefix.Masked())
			} else {
				denied.RemovePrefix(prefix.Masked())
			}
		}
	}
	denied.Intersect(dialIPv4)
	set, err := denied.IPSet()
	if err != nil || len(set.Prefixes()) > maxScenePrefixes {
		return "", errSceneLimit
	}
	payload := sel.server
	if len(set.Prefixes()) > 0 {
		payload = scopedGateway(payload, set.Prefixes())
	}
	return internetMarker + payload, nil
}

func dialGateway(slot, raw string) (server string, scope []netip.Prefix, internet bool, err error) {
	if strings.HasPrefix(raw, packetMarker) {
		host, e := packetServer(slot, raw)
		return host, nil, true, e
	}
	body, on := strings.CutPrefix(raw, internetMarker)
	if !on {
		server, scope, err = parseGateway(raw)
		return
	}
	if !validSlot(slot) {
		return "", nil, false, errChanged
	}
	host, tail, has := strings.Cut(body, "\n")
	if !validVPNServer(host) {
		return "", nil, false, errChanged
	}
	var exclude netipx.IPSetBuilder
	if has {
		count := 0
		for part := range strings.SplitSeq(tail, "\n") {
			prefix, e := netip.ParsePrefix(part)
			count++
			if e != nil || count > maxScenePrefixes || !dialIPv4.ContainsPrefix(prefix) {
				return "", nil, false, errChanged
			}
			exclude.AddPrefix(prefix)
		}
		set, e := exclude.IPSet()
		if e != nil || scopedGateway(host, set.Prefixes()) != body {
			return "", nil, false, errChanged
		}
		scope = set.Prefixes()
	}
	return host, scope, true, nil
}
