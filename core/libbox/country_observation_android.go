package libbox

import "github.com/kafeifei/xdial/core/mobile"

// CountryObservation exposes Android's survey policy only to the Android binding.
type CountryObservation struct {
	state mobile.AndroidCountryObservation
}

func NewCountryObservation() *CountryObservation { return &CountryObservation{} }
func (c *CountryObservation) Select(network int64, path, ssid string, mode int64) {
	c.state.Select(network, path, ssid, mode)
}
func (c *CountryObservation) NeedsProbe() bool   { return c.state.NeedsProbe() }
func (c *CountryObservation) Record(code string) { c.state.Record(code) }
func (c *CountryObservation) Ready()             { c.state.Ready() }
func (c *CountryObservation) Country() string    { return c.state.Country() }
func (c *CountryObservation) Clear()             { c.state.Clear() }
