package libbox

// GetRetryOnNetworkChange exposes the handover hint only to the Android host.
func (r *StartupResult) GetRetryOnNetworkChange() bool {
	return r.retryOnNetworkChange
}
