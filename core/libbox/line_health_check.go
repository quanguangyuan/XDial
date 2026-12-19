package libbox

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/kafeifei/xdial/core/recovery"
	mDNS "github.com/miekg/dns"
	M "github.com/sagernet/sing/common/metadata"
)

// Probe a fixed public address over both exact outbounds, independently of
// the tunnel's resolver. Never replay a user's question outside its Line.
// A valid DNS response (including NXDOMAIN) is proof of resolver reachability.
type lineProof struct{ direct, vpn, dns error }

func (p lineProof) onlyDNSTimedOut() bool {
	return p.direct == nil && p.vpn == nil && isDiagnosticTimeoutError(p.dns)
}

func probeResult(err error) string {
	switch {
	case err == nil:
		return "ok"
	case isDiagnosticTimeoutError(err):
		return "timeout"
	default:
		return "failed"
	}
}

func (p lineProof) verdict(passive bool) string {
	if p.dns == nil && p.vpn == nil {
		return ""
	}
	if p.direct != nil && p.dns != nil {
		return "waiting"
	}
	if isDiagnosticTimeoutError(p.dns) && (passive || recovery.IsTransient(p.vpn)) {
		return "unavailable"
	}
	return "slow"
}

func (l *Libbox) healthProof(ctx context.Context, r *enterpriseResolver) lineProof {
	var p lineProof
	var wg sync.WaitGroup
	check := func(tag string) error {
		out, work, release, _, err := l.borrowRunningOutbound(tag, 4000)
		if err != nil {
			return err
		}
		defer release()
		work, cancel := context.WithCancel(work)
		defer cancel()
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
		l.mu.Lock()
		probe := l.probeOutboundAddressFunc
		l.mu.Unlock()
		if probe == nil {
			probe = probeOutboundAddress
		}
		primary := outboundAddressProbeEndpointsByFamily["ipv4"][0]
		if tag == "vpn" {
			_, err = probe(work, out, primary, 1)
			return err
		}
		// Reserve half of Direct's four seconds for an independent HTTPS
		// target. A blocked trace service alone must not park recovery.
		if _, err = probe(work, out, primary, 2); err == nil || work.Err() != nil {
			return err
		}
		_, err = probe(work, out, outboundAddressProbeEndpoint{
			url:              "https://" + alternateHTTPSProbeTarget.String() + "/",
			destination:      M.SocksaddrFrom(alternateHTTPSProbeTarget, 443),
			reachabilityOnly: true,
		}, 1)
		return err
	}
	wg.Go(func() { p.direct = check("direct") })
	wg.Go(func() { p.vpn = check("vpn") })
	wg.Go(func() {
		work, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		request := new(mDNS.Msg).SetQuestion("checkip.amazonaws.com.", mDNS.TypeA)
		wire, err := request.Pack()
		if err != nil {
			p.dns = err
			return
		}
		response, err := r.race(work, wire, request, false)
		p.dns = err
		if response != nil && response.Rcode == mDNS.RcodeServerFailure {
			p.dns = errMobileDNSFailed
		}
	})
	wg.Wait()
	return p
}

func (l *Libbox) checkLine(ctx context.Context, line *anyConnectLineRuntime, r *enterpriseResolver, reason string) {
	var proof *lineProof
	defer func() { l.publishHealth(ctx, line, reason, true, proof) }()
	// Coalesce interface churn. A later binding cancels the old batch.
	if reason == "network-change" && !waitHealth(ctx, 500*time.Millisecond) {
		return
	}
	gate := l.recoveryGate.state()
	waits := 0
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return
		}
		// A closed gate (sleep, no usable Underlay) only postpones the check.
		// Resume it when the host reports the network usable again.
		if !l.recoveryGate.openSince(gate) {
			proof = nil
			if !line.setHealth(ctx, r, "waiting", nil) {
				return
			}
			l.publishHealth(ctx, line, reason, false, proof)
			var err error
			if gate, err = l.recoveryGate.awaitOpen(ctx, nil); err != nil {
				return
			}
			attempt = -1
			continue
		}
		result := l.healthProof(ctx, r)
		proof = &result
		state := result.verdict(reason == "dns-timeout")
		if !line.setHealth(ctx, r, state, proof) || state == "" || state == "slow" {
			return
		}
		if state == "waiting" {
			l.publishHealth(ctx, line, reason, false, proof)
			// Direct is down too: keep re-checking (slower after the first
			// pause) until the network returns or a new binding cancels us.
			delay := 5 * time.Second
			if waits > 0 {
				delay = 15 * time.Second
			}
			if !waitHealth(ctx, delay) {
				return
			}
			// A new direct success needs two fresh tunnel failures.
			waits++
			attempt = -1
			continue
		}
		if attempt == 0 && !waitHealth(ctx, time.Second) {
			return
		}
	}
	start := time.Now()
	work := l.beginHealthRecovery(ctx, line, r, gate.closures, reason, start)
	if work == nil {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-work.done:
	}
	line.mu.RLock()
	current := line.dns
	line.mu.RUnlock()
	state := "unavailable"
	proof = nil
	if !l.recoveryGate.state().open {
		state = "waiting"
	} else if work.err == nil && current != nil && ctx.Err() == nil {
		result := l.healthProof(ctx, current)
		proof = &result
		state = result.verdict(true)
	}
	line.mu.Lock()
	defer line.mu.Unlock()
	h := &line.health
	if h.ctx != ctx || line.dns != current {
		return
	}
	if h.successes >= 2 && work.err == nil && current != nil {
		state = ""
	}
	h.state = state
	h.recoveryMS = time.Since(start).Milliseconds()
	now := time.Now()
	h.nextRecovery = now.Add(time.Minute)
	if state == "unavailable" && proof != nil && proof.onlyDNSTimedOut() {
		h.noteDNSRepairFailure(now)
	} else if state == "" {
		h.resetDNSBackoff()
	}
	h.result = "failed"
	if state == "" {
		h.result = "ok"
		h.failures = 0
	}
}

// publishHealth reports the current state. A check that stays parked (waiting
// for the network) publishes without finishing, so observers see "waiting"
// while the check is still alive.
func (l *Libbox) publishHealth(ctx context.Context, line *anyConnectLineRuntime, reason string, finish bool, proof *lineProof) {
	l.mu.Lock()
	line.mu.Lock()
	h := &line.health
	if h.ctx != ctx || ctx.Err() != nil || l.anyConnectLine != line || !l.running || l.cleaning {
		line.mu.Unlock()
		l.mu.Unlock()
		return
	}
	if finish {
		h.checking = false
		h.nextCheck = time.Now().Add(10 * time.Second)
	}
	state, cb := h.state, l.cb
	line.mu.Unlock()
	l.mu.Unlock()
	if cb == nil {
		return
	}
	if state == "" {
		state = "ok"
	}
	event := map[string]any{
		"status": "line_health", "line_type": "vpn", "health": state, "reason": reason,
		"attempt": 0, "max_attempts": maxAnyConnectReconnectAttempts,
	}
	if proof != nil {
		event["direct_probe"] = probeResult(proof.direct)
		event["tunnel_probe"] = probeResult(proof.vpn)
		event["dns_probe"] = probeResult(proof.dns)
	}
	payload, _ := json.Marshal(event)
	cb.OnStatusChanged(string(payload))
}

func waitHealth(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// setHealth reports whether this check may continue to the next probe or repair.
// A DNS-only cooldown leaves the failed verdict visible to the UI.
func (line *anyConnectLineRuntime) setHealth(ctx context.Context, r *enterpriseResolver, state string, proof *lineProof) bool {
	line.mu.Lock()
	defer line.mu.Unlock()
	h := &line.health
	if ctx.Err() != nil || h.ctx != ctx || r != line.dns {
		return false
	}
	if h.successes >= 2 && state != "" {
		h.state = ""
		return false
	}
	h.state = state
	if state == "" {
		h.failures = 0
		h.resetDNSBackoff()
	}
	return proof == nil || !proof.onlyDNSTimedOut() || !time.Now().Before(h.dnsRetryAfter)
}

// Commit the repair decision under the same locks as switch publication
// and session replacement. Never tear down a new session for old evidence.
func (l *Libbox) beginHealthRecovery(ctx context.Context, line *anyConnectLineRuntime, r *enterpriseResolver, closures uint64, reason string, now time.Time) *anyConnectRecovery {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.activeAnyConnectCapability
	gate := l.recoveryGate.state()
	if !gate.open || gate.closures != closures || !l.running || l.cleaning ||
		l.switchPreparing || l.preparedSwitch != nil || l.switchCommitInProgress ||
		c == nil || l.anyConnectLine != line {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped || c.recovery != nil || c.ownerCtx == nil || c.ownerCtx.Err() != nil ||
		c.line != line || c.session == nil || c.bridge == nil {
		return nil
	}
	if c.networkManaged && (l.activeNetworkReadiness == nil || l.activeNetworkReadiness.epoch != l.networkEpoch || c.networkEpoch != l.networkEpoch) {
		return nil
	}
	line.mu.Lock()
	defer line.mu.Unlock()
	h := &line.health
	if ctx.Err() != nil || h.ctx != ctx || r != line.dns || h.successes >= 2 || now.Before(h.nextRecovery) {
		return nil
	}
	h.nextRecovery = now.Add(time.Minute)
	h.state, h.reason, h.result, h.recoveryMS = "recovering", reason, "", 0
	return c.startRecoveryLocked()
}
