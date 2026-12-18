package libbox

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
)

func TestEnterpriseResolverHedgeAndPreference(t *testing.T) {
	servers := anyConnectDNSServers([]string{"10.0.0.1", "10.0.0.2", "10.0.0.2"})
	var slow, fast, canceled atomic.Int32
	r := newEnterpriseResolver(servers, func(ctx context.Context, addr netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		if addr == servers[0] {
			slow.Add(1)
			<-ctx.Done()
			canceled.Add(1)
			return nil, ctx.Err()
		}
		fast.Add(1)
		return new(mDNS.Msg).SetReply(q), nil
	})
	r.hedge = 15 * time.Millisecond
	r.servers[0].delay = time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	start := time.Now()
	for i := 0; i < 2; i++ {
		if _, err := r.Exchange(ctx, new(mDNS.Msg).SetQuestion("example.", mDNS.TypeA)); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) < r.hedge || slow.Load() != 1 || fast.Load() != 2 || canceled.Load() != 1 || len(r.servers) != 2 {
		t.Fatalf("slow=%d fast=%d canceled=%d", slow.Load(), fast.Load(), canceled.Load())
	}
}

func TestEnterpriseResolverSharesOnlyEquivalentQuestions(t *testing.T) {
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var samples atomic.Int32
	r := newEnterpriseResolver(anyConnectDNSServers([]string{"10.0.0.1"}), func(ctx context.Context, _ netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		started <- struct{}{}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return new(mDNS.Msg).SetReply(q), nil
		}
	})
	r.observe = func(_ *enterpriseResolver, _ time.Duration, _ error) { samples.Add(1) }
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	first, cancelFirst := context.WithCancel(ctx)
	defer cancelFirst()
	completed := make(chan error, 5)
	send := func(ctx context.Context, id uint16, kind uint16, cd bool) {
		q := new(mDNS.Msg).SetQuestion("example.", kind)
		q.Id, q.CheckingDisabled = id, cd
		a, err := r.Exchange(ctx, q)
		if err == nil && (a.Id != id || a.Question[0] != q.Question[0]) {
			err = errors.New("incorrect question or transaction ID")
		}
		completed <- err
	}
	go send(first, 1, mDNS.TypeA, false)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("no first query")
	}
	go send(ctx, 2, mDNS.TypeA, false)
	go send(ctx, 3, mDNS.TypeA, false)
	go send(ctx, 4, mDNS.TypeA, true)
	go send(ctx, 5, mDNS.TypeHTTPS, false)
	for {
		r.mu.Lock()
		count := 0
		for _, f := range r.flights {
			count += f.waiters
		}
		flights := len(r.flights)
		r.mu.Unlock()
		if count == 5 {
			if flights != 3 {
				t.Fatalf("flights=%d", flights)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatal("waiters did not join")
		}
		time.Sleep(time.Millisecond)
	}
	cancelFirst()
	if !errors.Is(<-completed, context.Canceled) {
		t.Fatal("first waiter was not canceled")
	}
	close(release)
	for range 4 {
		if err := <-completed; err != nil {
			t.Fatal(err)
		}
	}
	if len(started) != 2 || samples.Load() != 2 {
		t.Fatalf("extra server calls=%d samples=%d", len(started), samples.Load())
	}
}

func TestEnterpriseResolverPenalizesOnlyFailedServer(t *testing.T) {
	servers := anyConnectDNSServers([]string{"10.0.0.1", "10.0.0.2"})
	r := newEnterpriseResolver(servers, func(ctx context.Context, addr netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		if addr == servers[0] {
			return nil, errMobileDNSTimeout
		}
		return new(mDNS.Msg).SetRcode(q, mDNS.RcodeNameError), nil
	})
	r.servers[0].delay = time.Nanosecond
	a, err := r.Exchange(t.Context(), new(mDNS.Msg).SetQuestion("missing.example.", mDNS.TypeA))
	if err != nil || a.Rcode != mDNS.RcodeNameError {
		t.Fatal("negative answer must be preserved")
	}
	if r.order(time.Now())[0] != 1 || r.order(time.Now().Add(time.Minute))[0] != 0 {
		t.Fatal("temporary penalty did not expire")
	}
}

func TestEnterpriseResolverRetriesServerFailureAndRefusedButNotNXDOMAIN(t *testing.T) {
	for _, code := range []int{mDNS.RcodeServerFailure, mDNS.RcodeRefused, mDNS.RcodeNameError} {
		servers := anyConnectDNSServers([]string{"10.0.0.1", "10.0.0.2"})
		var calls atomic.Int32
		r := newEnterpriseResolver(servers, func(_ context.Context, addr netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
			calls.Add(1)
			if addr == servers[0] {
				return new(mDNS.Msg).SetRcode(q, code), nil
			}
			return new(mDNS.Msg).SetReply(q), nil
		})
		a, err := r.Exchange(t.Context(), new(mDNS.Msg).SetQuestion("internal.example.", mDNS.TypeA))
		if err != nil {
			t.Fatal(err)
		}
		if code != mDNS.RcodeNameError && (calls.Load() != 2 || a.Rcode != mDNS.RcodeSuccess) {
			t.Fatal("server failure prevented failover")
		}
		if code == mDNS.RcodeNameError && (calls.Load() != 1 || a.Rcode != code) {
			t.Fatal("NXDOMAIN was retried")
		}
	}
}
