package libbox

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"

	mDNS "github.com/miekg/dns"
)

// One resolver per bridge and observed network. Never share an answer or
// server preference across a reconnect, and never race a public resolver.
type enterpriseQuery func(context.Context, netip.Addr, []byte, *mDNS.Msg) (*mDNS.Msg, error)
type enterpriseResolver struct {
	mu      sync.Mutex
	servers []enterpriseServer
	query   enterpriseQuery
	hedge   time.Duration
	flights map[string]*enterpriseFlight
	observe func(*enterpriseResolver, time.Duration, error)
}
type enterpriseServer struct {
	address        netip.Addr
	delay          time.Duration
	penalizedUntil time.Time
	stats          dnsWindow
}
type enterpriseFlight struct {
	cancel   context.CancelFunc
	done     chan struct{}
	started  time.Time
	waiters  int
	response *mDNS.Msg
	err      error
}

func newEnterpriseResolver(servers []netip.Addr, query enterpriseQuery) *enterpriseResolver {
	r := &enterpriseResolver{query: query, hedge: 500 * time.Millisecond, flights: make(map[string]*enterpriseFlight)}
	seen := make(map[netip.Addr]bool)
	for _, server := range servers {
		if !seen[server] {
			r.servers = append(r.servers, enterpriseServer{address: server})
			seen[server] = true
		}
	}
	return r
}

// Key on the complete wire request (including flags and EDNS), except ID.
// Every client keeps its own deadline. Only the last departing waiter can
// cancel the shared exchange. No completed answer is cached here.
func (r *enterpriseResolver) Exchange(ctx context.Context, msg *mDNS.Msg) (*mDNS.Msg, error) {
	if msg == nil || len(msg.Question) != 1 || len(r.servers) == 0 {
		return nil, errMobileDNSFailed
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	wire, err := msg.Pack()
	if err != nil {
		return nil, errMobileDNSFailed
	}
	key := string(wire[2:])
	r.mu.Lock()
	f := r.flights[key]
	if f == nil {
		work, cancel := context.WithCancel(context.Background())
		f = &enterpriseFlight{started: time.Now(), cancel: cancel, done: make(chan struct{})}
		r.flights[key] = f
		go r.run(work, key, f, wire, msg.Copy())
	}
	f.waiters++
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		r.mu.Lock()
		f.waiters--
		last := f.waiters == 0 && r.flights[key] == f
		if last {
			delete(r.flights, key)
			f.cancel()
		}
		r.mu.Unlock()
		// Ignore caller cancellations and abbreviated probe deadlines. A
		// full DNS budget spent by the final waiter is one real timeout.
		if last && ctx.Err() == context.DeadlineExceeded && time.Since(f.started) >= mobileDNSQueryTimeout && !isAuxiliaryDNSQuestion(msg.Question[0]) && r.observe != nil {
			r.observe(r, time.Since(f.started), errMobileDNSTimeout)
		}
		return nil, ctx.Err()
	case <-f.done:
		if f.err != nil {
			return nil, f.err
		}
		response := f.response.Copy()
		response.Id = msg.Id
		return response, nil
	}
}

func (r *enterpriseResolver) run(ctx context.Context, key string, f *enterpriseFlight, wire []byte, msg *mDNS.Msg) {
	defer f.cancel()
	start := time.Now()
	aux := isAuxiliaryDNSQuestion(msg.Question[0])
	f.response, f.err = r.race(ctx, wire, msg, aux)
	r.mu.Lock()
	live := r.flights[key] == f
	if live {
		delete(r.flights, key)
	}
	r.mu.Unlock()
	if live && !aux && r.observe != nil {
		sampleErr := f.err
		if f.response != nil && f.response.Rcode == mDNS.RcodeServerFailure {
			sampleErr = errMobileDNSFailed
		}
		r.observe(r, time.Since(start), sampleErr)
	}
	close(f.done)
}

func (r *enterpriseResolver) order(now time.Time) []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	order := make([]int, len(r.servers))
	scores := make([]time.Duration, len(order))
	for i := range r.servers {
		s := &r.servers[i]
		order[i] = i
		scores[i] = s.delay
		if scores[i] == 0 {
			scores[i] = r.hedge
		}
		if now.Before(s.penalizedUntil) {
			scores[i] += 10 * time.Second
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(scores[a], scores[b]) })
	return order
}

func (r *enterpriseResolver) race(ctx context.Context, wire []byte, msg *mDNS.Msg, aux bool) (*mDNS.Msg, error) {
	type result struct {
		index    int
		elapsed  time.Duration
		response *mDNS.Msg
		err      error
	}
	order := r.order(time.Now())
	answers := make(chan result, len(order))
	var workers sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); workers.Wait() }()
	timer := time.NewTimer(r.hedge)
	defer timer.Stop()
	next, active := 0, 0
	launch := func() {
		i := order[next]
		next++
		active++
		timer.Reset(r.hedge)
		workers.Go(func() {
			start := time.Now()
			response, err := r.query(ctx, r.servers[i].address, wire, msg)
			answers <- result{i, time.Since(start), response, err}
		})
	}
	launch()
	failure := errMobileDNSFailed
	var serverFailure *mDNS.Msg
	for active > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			if next < len(order) && active < 2 {
				launch()
			}
		case a := <-answers:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			active--
			// A server-local error (SERVFAIL, or REFUSED by a server that does
			// not serve this zone) must not beat a usable reply from a
			// sibling. Preserve its RCODE if no server can answer. A real
			// negative answer (NXDOMAIN/NODATA) is final.
			if a.err == nil && (a.response.Rcode == mDNS.RcodeServerFailure || a.response.Rcode == mDNS.RcodeRefused) {
				serverFailure = a.response
				a.err = errMobileDNSFailed
			}
			if !aux {
				r.mu.Lock()
				s := &r.servers[a.index]
				now := time.Now()
				s.stats.record(now, a.elapsed, a.err)
				if a.err != nil {
					s.penalizedUntil = now.Add(30 * time.Second)
				} else {
					// A former favorite that lost a head start should not
					// impose that wait on every subsequent question.
					if a.index != order[0] && active > 0 && r.servers[order[0]].delay < r.hedge {
						r.servers[order[0]].delay = r.hedge
					}
					s.penalizedUntil = time.Time{}
					if s.delay == 0 {
						s.delay = a.elapsed
					} else {
						s.delay = (s.delay*3 + a.elapsed) / 4
					}
				}
				r.mu.Unlock()
			}
			if a.err == nil {
				return a.response, nil
			}
			if isDiagnosticTimeoutError(a.err) {
				failure = errMobileDNSTimeout
			}
			if next < len(order) {
				launch()
			}
		}
	}
	if serverFailure != nil {
		return serverFailure, nil
	}
	return nil, failure
}
