package mobile

// AndroidCountryObservation is owned by one tunnel session's serial worker.
// Callback revisions invalidate in-flight work, not a completed observation.
type AndroidCountryObservation struct {
	network, mode       int64
	path, ssid, country string
	attempts            int
	refresh             bool
}

const androidCountryBudget = 2

func (c *AndroidCountryObservation) Select(network int64, path, ssid string, mode int64) {
	if c.network != network || c.path != path || c.ssid != ssid || c.mode != mode {
		*c = AndroidCountryObservation{network: network, path: path, ssid: ssid, mode: mode}
	}
}

func (c *AndroidCountryObservation) NeedsProbe() bool {
	return c.attempts < androidCountryBudget && (c.country == "" || c.refresh)
}

func (c *AndroidCountryObservation) Record(code string) {
	if !c.NeedsProbe() {
		return
	}
	c.attempts++
	c.refresh = false
	if code != "" {
		c.country = code
	}
}

// Ready spends any remaining attempt on verifying the preflight result.
// A failed recheck does not invalidate a known region on this same network.
func (c *AndroidCountryObservation) Ready() {
	c.refresh = c.country != "" && c.attempts < androidCountryBudget
}
func (c *AndroidCountryObservation) Country() string { return c.country }
func (c *AndroidCountryObservation) Clear()          { *c = AndroidCountryObservation{} }
