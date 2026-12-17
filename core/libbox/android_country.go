package libbox

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// ProbeAndroidUnderlayCountry is a bounded preparation lease, safe even when a
// previous OS TUN remains installed during recovery. Its independent sing-box
// Direct transport uses captured system DNS and protect/bind for every socket.
// No VPN identity, TUN reader, user rules or caller-supplied URL is involved.
func (l *Libbox) ProbeAndroidUnderlayCountry(systemDNSJSON string, timeoutMS int) (string, error) {
	var evidence outboundCountryEvidence
	err := l.androidCountry(systemDNSJSON, timeoutMS, &evidence)
	return evidence.Code, err
}

func (l *Libbox) androidCountry(systemDNSJSON string, timeoutMS int, evidence *outboundCountryEvidence) error {
	started := time.Now()
	defer func() { evidence.DurationMS = time.Since(started).Milliseconds() }()
	if timeoutMS < 100 || timeoutMS > 10000 {
		return fmt.Errorf("country timeout out of range")
	}
	l.mu.Lock()
	if l.running || l.startPreparing || l.cleaning {
		l.mu.Unlock()
		return fmt.Errorf("country survey requires idle runtime")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMS)*time.Millisecond)
	l.startPreparing = true
	l.startPreparationCancel = cancel
	l.startPreparationUsers.Add(1)
	l.mu.Unlock()
	defer func() {
		cancel()
		l.mu.Lock()
		l.startPreparing = false
		l.startPreparationCancel = nil
		l.mu.Unlock()
		l.startPreparationUsers.Done()
	}()
	bootstrap, err := l.newAndroidBootstrap(ctx, systemDNSJSON)
	if err != nil {
		return fmt.Errorf("protected country transport unavailable")
	}
	defer bootstrap.instance.Close()
	return raceAndroidCountry(bootstrap.ctx, evidence, bootstrap.fetchCountry)
}

// The address probe's lineResolved path deliberately requests IPv4. For
// region detection resolve both families on the bootstrap Direct resolver,
// keeping the hostname for TLS and the numeric fallback completely DNS-free.
func (b *androidBootstrap) fetchCountry(ctx context.Context, endpoint outboundAddressProbeEndpoint) ([]byte, error) {
	outbound := b.outbound
	if endpoint.lineResolved {
		addresses, err := b.router.Lookup(ctx, endpoint.destination.Fqdn, adapter.DNSQueryOptions{Transport: b.transport, DisableCache: true})
		if err != nil || len(addresses) == 0 {
			return nil, newOutboundAddressProbeError("dns-failed", fmt.Errorf("country lookup failed"))
		}
		outbound = androidCountryOutbound{Outbound: outbound, addresses: addresses}
		endpoint.lineResolved = false
	}
	return fetchOutboundProbe(ctx, outbound, endpoint, 1)
}

type androidCountryOutbound struct {
	adapter.Outbound
	addresses []netip.Addr
}

func (o androidCountryOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return N.DialParallel(ctx, o.Outbound, network, destination, o.addresses, o.addresses[0].Unmap().Is6(), 0)
}

// Android owns its service list. Only the fixed numeric destination skips DNS.
// Both requests use the same protected bootstrap Direct and absolute deadline.
func raceAndroidCountry(parent context.Context, evidence *outboundCountryEvidence, fetch func(context.Context, outboundAddressProbeEndpoint) ([]byte, error)) error {
	endpoints := [...]struct {
		label  string
		target outboundAddressProbeEndpoint
		parse  func([]byte) (string, error)
	}{
		{"tencent", outboundAddressProbeEndpoint{url: "https://r.inews.qq.com/api/ip2city", destination: M.ParseSocksaddrHostPortStr("r.inews.qq.com", "443"), lineResolved: true}, parseAndroidTencentCountry},
		{"cloudflare-trace", outboundAddressProbeEndpoint{url: "https://1.1.1.1/cdn-cgi/trace", destination: M.ParseSocksaddrHostPortStr("1.1.1.1", "443")}, parseCloudflareCountryCode},
	}
	ctx, cancel := context.WithCancel(parent)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	type result struct {
		index         int
		code, failure string
	}
	results := make(chan result, len(endpoints))
	start := func(i int) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			ep := endpoints[i]
			body, err := fetch(ctx, ep.target)
			r := result{index: i}
			if err != nil {
				r.failure = outboundAddressProbeSafeCode(err)
			} else if r.code, err = ep.parse(body); err != nil {
				r.failure = "invalid-country"
			}
			results <- r
		}()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	start(0)
	stagger := 1500 * time.Millisecond
	if deadline, ok := ctx.Deadline(); ok {
		stagger = min(stagger, time.Until(deadline)/3)
	}
	timer := time.NewTimer(stagger)
	defer timer.Stop()
	pending := []bool{true, false}
	fallback := timer.C
	for pending[0] || pending[1] {
		select {
		case <-ctx.Done():
			for i, active := range pending {
				if active {
					evidence.Attempts = append(evidence.Attempts, endpoints[i].label+":"+outboundAddressProbeSafeCode(ctx.Err()))
				}
			}
			return ctx.Err()
		case <-fallback:
		case r := <-results:
			pending[r.index] = false
			label := endpoints[r.index].label
			if r.failure == "" && ctx.Err() == nil {
				evidence.Code = r.code
				evidence.Endpoint = label
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			evidence.Attempts = append(evidence.Attempts, label+":"+r.failure)
		}
		if fallback != nil && ctx.Err() == nil {
			fallback = nil
			pending[1] = true
			start(1)
		}
	}
	return fmt.Errorf("country observation unavailable")
}
