package libbox

// CompleteNetworkSurvey exposes Android's network-aware survey through gomobile.
func (c *ScenarioController) CompleteNetworkSurvey(ticket int64, ssid, country, path string, nowMS int64) (string, error) {
	return c.controller.CompleteNetworkSurvey(ticket, ssid, country, path, nowMS)
}
