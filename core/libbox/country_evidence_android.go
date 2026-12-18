package libbox

import "encoding/json"

// ProbeAndroidUnderlayCountryEvidence reports only fixed service labels, safe
// failure codes, elapsed milliseconds and the validated region. Never raw bodies.
func (l *Libbox) ProbeAndroidUnderlayCountryEvidence(systemDNSJSON string, timeoutMS int) string {
	var evidence outboundCountryEvidence
	if err := l.androidCountry(systemDNSJSON, timeoutMS, &evidence); err != nil && len(evidence.Attempts) == 0 {
		evidence.Attempts = []string{"underlay:" + outboundAddressProbeSafeCode(err)}
	}
	data, _ := json.Marshal(evidence)
	return string(data)
}
