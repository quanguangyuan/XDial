package libbox

import (
	"context"
	"time"
)

// Fixed memory even during a DNS storm. No question, answer, resolver address
// or network identifier goes into diagnostics.
type dnsCounts struct {
	Queries  int    `json:"queries"`
	OK       int    `json:"ok"`
	Timeouts int    `json:"timeouts"`
	Latency  [4]int `json:"latency"` // <=100 ms, <=500 ms, <=1 s, slower
}
type dnsBucket struct {
	second int64
	dnsCounts
}
type dnsWindow [60]dnsBucket

func (w *dnsWindow) record(now time.Time, d time.Duration, err error) {
	second := now.Unix()
	b := &w[second%60]
	if b.second != second {
		*b = dnsBucket{second: second}
	}
	b.Queries++
	if isDiagnosticTimeoutError(err) {
		b.Timeouts++
	}
	if err != nil {
		return
	}
	b.OK++
	switch {
	case d <= 100*time.Millisecond:
		b.Latency[0]++
	case d <= 500*time.Millisecond:
		b.Latency[1]++
	case d <= time.Second:
		b.Latency[2]++
	default:
		b.Latency[3]++
	}
}
func (w *dnsWindow) recent(now time.Time, seconds int64) (total dnsCounts) {
	for i := range w {
		b := &w[i]
		if age := now.Unix() - b.second; age < 0 || age >= seconds {
			continue
		}
		total.Queries += b.Queries
		total.Timeouts += b.Timeouts
		total.OK += b.OK
		for j, n := range b.Latency {
			total.Latency[j] += n
		}
	}
	return
}

type lineHealthSnapshot struct {
	State      string      `json:"state"`
	Minute     dnsCounts   `json:"minute"`
	Servers    []dnsCounts `json:"servers,omitempty"`
	Reason     string      `json:"reason,omitempty"`
	RecoveryMS int64       `json:"recovery_ms,omitempty"`
	Result     string      `json:"result,omitempty"`
}

// Guarded by anyConnectLineRuntime.mu. A network change discards the old
// evidence. Replacing only the bridge keeps the recovery cooldown.
type lineHealth struct {
	owner                   *Libbox
	network                 string
	parent, ctx             context.Context
	cancel                  context.CancelFunc
	stats                   dnsWindow
	last                    time.Time
	failures, successes     int
	checking                bool
	nextCheck, nextRecovery time.Time
	dnsRetryAfter           time.Time
	dnsRetryDelay           time.Duration
	state, reason, result   string
	recoveryMS              int64
}

// Reconnecting interrupts working flows. When a fresh session has working
// IP transport and DNS still times out, space out DNS-only repairs on this network.
// Continue checking the line, and never defer recovery of a broken transport.
func (h *lineHealth) noteDNSRepairFailure(now time.Time) {
	h.dnsRetryDelay = min(5*time.Minute, max(2*time.Minute, 2*h.dnsRetryDelay))
	h.dnsRetryAfter = now.Add(h.dnsRetryDelay)
}

func (h *lineHealth) resetDNSBackoff() {
	h.dnsRetryDelay, h.dnsRetryAfter = 0, time.Time{}
}

func (h *lineHealth) sample(now time.Time, elapsed time.Duration, err error) bool {
	h.stats.record(now, elapsed, err)
	if now.Sub(h.last) > 15*time.Second {
		h.failures, h.successes = 0, 0
	}
	h.last = now
	if err == nil {
		h.failures = 0
		h.successes++
		if h.successes >= 2 {
			h.resetDNSBackoff()
			if h.state != "recovering" {
				h.state = ""
			}
		}
		return false
	}
	h.successes = 0
	if !isDiagnosticTimeoutError(err) {
		h.failures = 0
		return false
	}
	h.failures++
	recent := h.stats.recent(now, 15)
	return h.failures >= 3 || (recent.Queries >= 6 && recent.Timeouts*2 > recent.Queries)
}

func (line *anyConnectLineRuntime) observeDNS(r *enterpriseResolver, elapsed time.Duration, err error) {
	line.mu.Lock()
	defer line.mu.Unlock()
	h := &line.health
	if r != line.dns || h.ctx == nil || h.ctx.Err() != nil {
		return
	}
	now := time.Now()
	if h.sample(now, elapsed, err) && h.network != "" && !h.checking && !now.Before(h.nextCheck) {
		if h.state == "" {
			h.state = "slow"
		}
		line.checkLocked("dns-timeout")
	}
}

func (line *anyConnectLineRuntime) checkLocked(reason string) {
	h := &line.health
	if h.checking || h.ctx == nil || h.ctx.Err() != nil || line.dns == nil {
		return
	}
	h.checking = true
	go h.owner.checkLine(h.ctx, line, line.dns, reason)
}

// Called only on the committed Box under Libbox.mu. Prepared switches have
// their own readiness proof and must not install a competing repair loop.
func (l *Libbox) bindLineHealthLocked(network string) {
	line := l.anyConnectLine
	c := l.activeAnyConnectCapability
	if line == nil || c == nil || l.runtimeCtx == nil {
		return
	}
	c.attachOwner(l, l.activeNetworkReadiness != nil)
	line.mu.Lock()
	defer line.mu.Unlock()
	h := &line.health
	if h.parent == l.runtimeCtx && h.network == network {
		return
	}
	if h.cancel != nil {
		h.cancel()
	}
	changed := h.owner != nil && h.network != network
	pending := h.checking
	if changed {
		*h = lineHealth{nextRecovery: h.nextRecovery}
		line.resetDNSLocked()
	}
	h.parent = l.runtimeCtx
	h.ctx, h.cancel = context.WithCancel(l.runtimeCtx)
	h.owner, h.network, h.checking = l, network, false
	if network == "" {
		if changed {
			h.state = "waiting"
		}
		return
	}
	if changed || pending {
		line.checkLocked("network-change")
	}
}

func (line *anyConnectLineRuntime) healthSnapshot() *lineHealthSnapshot {
	if line == nil {
		return nil
	}
	line.mu.RLock()
	defer line.mu.RUnlock()
	h := &line.health
	now := time.Now()
	s := &lineHealthSnapshot{State: h.state, Minute: h.stats.recent(now, 60), Reason: h.reason, RecoveryMS: h.recoveryMS, Result: h.result}
	if line.bridge == nil && s.State != "waiting" {
		s.State = "recovering"
	}
	if r := line.dns; r != nil {
		r.mu.Lock()
		for i := range r.servers {
			s.Servers = append(s.Servers, r.servers[i].stats.recent(now, 60))
		}
		r.mu.Unlock()
	}
	return s
}

func (l *Libbox) bindActiveHealthLocked() {
	if l.anyConnectLine == nil {
		return
	}
	if l.activeNetworkReadiness != nil {
		l.bindLineHealthLocked(l.activeNetworkReadiness.epoch)
		return
	}
	l.bindLineHealthLocked(l.platform.healthNetwork())
}
