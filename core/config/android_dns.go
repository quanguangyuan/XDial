package config

import "maps"

// Keep each Direct AAAA response at the original rule's priority so earlier
// routed domains, MagicDNS, and subscription rejects retain ownership.
func applyAndroidDirectIPv4Only(dns map[string]interface{}) {
	rules, _ := dns["rules"].([]map[string]interface{})
	var result []map[string]interface{}
	for _, rule := range rules {
		if rule["server"] == mobilePublicDNSTag {
			predicate := maps.Clone(rule)
			delete(predicate, "server")
			// Inversion applies only to the original domain predicate.
			result = append(result, map[string]interface{}{
				"type": "logical", "mode": "and",
				"rules":  []map[string]interface{}{{"query_type": "AAAA"}, predicate},
				"action": "predefined", "rcode": "NOERROR",
			})
		}
		result = append(result, rule)
	}
	if dns["final"] == mobilePublicDNSTag {
		// All other query types continue to dns.final. A route rule with only
		// a server and strategy has no match predicate in sing-box 1.13.
		result = append(result, map[string]interface{}{"query_type": "AAAA", "action": "predefined", "rcode": "NOERROR"})
	}
	if len(result) > 0 {
		dns["rules"] = result
	}
}
