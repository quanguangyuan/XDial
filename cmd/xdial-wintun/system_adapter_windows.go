package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"slices"
	"time"

	tun "github.com/sagernet/sing-tun"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"sslcon/session"
)

const systemCleanupWarning = "无法确认临时网卡和路由已移除。请先检查网络，暂勿再次连接。"

// Operate only on a fresh adapter's LUID. Never use sing-tun's default
// route expansion, global DNS interception or strict routing filters here.
type systemAdapter struct {
	dev          tun.WinTun
	id           winipcfg.LUID
	plan         systemPlan
	added        int
	address, dns bool
}

func (a *systemAdapter) configure(ctx context.Context) bool {
	row, err := a.id.IPInterface(windows.AF_INET)
	if err != nil {
		return false
	}
	row.DadTransmits = 0
	row.ForwardingEnabled = false
	row.UseAutomaticMetric = false
	row.Metric = 1
	row.NLMTU = uint32(a.plan.mtu)
	if row.Set() != nil || a.id.AddIPAddress(netip.PrefixFrom(a.plan.local, 32)) != nil {
		return false
	}
	a.address = true
	for _, p := range a.plan.routes {
		if ctx.Err() != nil || p.Bits() <= 0 || a.id.AddRoute(p, netip.IPv4Unspecified(), 0) != nil {
			return false
		}
		a.added++
	}
	if a.added == 0 || ctx.Err() != nil {
		return false
	}
	a.dns = true
	if a.id.SetDNS(windows.AF_INET, a.plan.dns, nil) != nil {
		return false
	}
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until) && ctx.Err() == nil; time.Sleep(80 * time.Millisecond) {
		if a.health() == nil {
			return true
		}
	}
	return false
}

func (a *systemAdapter) health() error {
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return errSystemRouteLost
	}
	var own, other []netip.Prefix
	for _, row := range rows {
		p := row.DestinationPrefix.Prefix()
		if row.InterfaceLUID == a.id {
			own = append(own, p)
		} else {
			other = append(other, p)
		}
	}
	if err := a.plan.checkRoutes(own, other); err != nil {
		return err
	}
	if _, err = a.id.IPAddress(a.plan.local); err != nil {
		return errSystemDevice
	}
	dns, err := a.id.DNS()
	if err != nil {
		return errSystemDNSChanged
	}
	return a.plan.checkDNS(dns)
}

func (a *systemAdapter) close() error {
	return a.closeWithEngine(nil)
}
func (a *systemAdapter) closeWithEngine(stop func() error) error {
	if dev, ok := a.dev.(*leaseDevice); ok {
		e := dev.Close()
		if stop != nil {
			e = errors.Join(e, stop())
		}
		return e
	}
	if a.dns {
		_ = a.id.FlushDNS(windows.AF_INET)
	}
	for _, p := range a.plan.routes[:a.added] {
		_ = a.id.DeleteRoute(p, netip.IPv4Unspecified())
	}
	if a.address {
		_ = a.id.DeleteIPAddress(netip.PrefixFrom(a.plan.local, 32))
	}
	var err error
	if stop != nil {
		err = stop()
	}
	if e := a.dev.Close(); e != nil {
		err = e
	}
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(80 * time.Millisecond) {
		nics, e := winipcfg.GetIfTable2Ex(0)
		if e != nil || slices.ContainsFunc(nics, func(n winipcfg.MibIfRow2) bool { return n.InterfaceLUID == a.id }) {
			continue
		}
		rows, e := winipcfg.GetIPForwardTable2(windows.AF_INET)
		if e == nil && !slices.ContainsFunc(rows, func(r winipcfg.MibIPforwardRow2) bool { return r.InterfaceLUID == a.id }) {
			return err
		}
	}
	return errCleanup
}

func openSystem(ctx context.Context, s *session.ConnSession, gateway netip.Addr) loginResult {
	return openSystemObserved(ctx, s, gateway, nil, (*systemAdapter).health)
}

func systemWithScope(scope []netip.Prefix) systemOpener {
	return func(ctx context.Context, s *session.ConnSession, gateway netip.Addr) loginResult {
		return openSystemObserved(ctx, s, gateway, scope, (*systemAdapter).health)
	}
}

func openSystemObserved(ctx context.Context, s *session.ConnSession, gateway netip.Addr, scope []netip.Prefix, check func(*systemAdapter) error) loginResult {
	return openDialAdapter(ctx, s, gateway, scope, false, "", check)
}
func openDialAdapter(ctx context.Context, s *session.ConnSession, gateway netip.Addr, scope []netip.Prefix, internet bool, alias string, check func(*systemAdapter) error) loginResult {
	return openAdapter(ctx, s, gateway, scope, internet, alias, check, "")
}
func openAdapter(ctx context.Context, s *session.ConnSession, gateway netip.Addr, scope []netip.Prefix, internet bool, alias string, check func(*systemAdapter) error, packet string) loginResult {
	return openWithBroker(ctx, s, gateway, scope, internet, alias, check, packet, nil, 0)
}
func openWithBroker(ctx context.Context, s *session.ConnSession, gateway netip.Addr, scope []netip.Prefix, internet bool, alias string, check func(*systemAdapter) error, packet string, pipe net.Conn, luid winipcfg.LUID) loginResult {
	failed := loginResult{status: "无法确认本机网络状态，已停止接入。"}
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return failed
	}
	var existing []netip.Prefix
	for _, row := range rows {
		existing = append(existing, row.DestinationPrefix.Prefix())
	}
	p, err := planDial(s, gateway, existing, scope, internet)
	if err != nil {
		if issue, ok := err.(*systemPlanIssue); ok {
			return loginResult{status: issue.advice(), issue: issue}
		}
		return loginResult{status: err.Error()}
	}
	if ctx.Err() != nil {
		return failed
	}
	name := alias
	if name == "" {
		name = "XDial-" + rand.Text()[:18]
	}
	before, err := winipcfg.GetIfTable2Ex(0)
	if err != nil {
		return failed
	}
	found := false
	for _, nic := range before {
		if nic.Alias() == name {
			if pipe == nil || nic.InterfaceLUID != luid {
				return failed
			}
			found = true
		}
	}
	select {
	case <-s.CloseChan:
		return failed
	default:
	}
	a := &systemAdapter{plan: p}
	var lease *leaseDevice
	if pipe != nil {
		if !found {
			return failed
		}
		lease = newLeaseDevice(pipe, name, p.mtu)
		a.dev = lease
		a.id = luid
	} else {
		dev, e := tun.New(tun.Options{Name: name, MTU: uint32(p.mtu), EXP_ExternalConfiguration: true})
		if e != nil {
			return loginResult{status: "无法创建临时 Wintun 网卡，请检查 Windows 驱动和授权。"}
		}
		a.id = winipcfg.LUID(dev.(*tun.NativeTun).LUID())
		a.dev = dev
		if a.id == 0 || slices.ContainsFunc(before, func(n winipcfg.MibIfRow2) bool { return n.InterfaceLUID == a.id }) {
			dev.Close()
			return failed
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		select {
		case <-ctx.Done():
		case <-s.CloseChan:
			cancel(errSystemPeer)
		}
	}()
	var stop func() error
	if packet != "" {
		stop, err = startPacket(ctx, packet, s, gateway, name, a)
	}
	configure := func() bool {
		if lease == nil {
			return a.configure(ctx)
		}
		if lease.activate(newFacts(s, gateway, scope, internet, p)) != nil {
			return false
		}
		go func() {
			select {
			case <-lease.done:
				cancel(errSystemDevice)
			case <-ctx.Done():
			}
		}()
		return true
	}
	if err != nil || ctx.Err() != nil || !configure() || ctx.Err() != nil {
		cancel(nil)
		if a.closeWithEngine(stop) != nil {
			return loginResult{status: systemCleanupWarning}
		}
		return loginResult{status: "临时网卡、内网路由或 DNS 未就绪，已断开。"}
	}
	var w *webSession
	if packet != "" {
		w = watchPacket(ctx, cancel, a, stop)
	} else {
		w = forwardSystem(ctx, p, s, a.dev, func() error { cancel(nil); return a.close() })
	}
	go func() {
		timer := time.NewTicker(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if err := check(a); err != nil {
					cancel(err)
					return
				}
			}
		}
	}()
	return loginResult{status: "请用常用浏览器打开内网完整域名。若打不开且无查询，请检查浏览器安全 DNS 和代理。", session: w}
}
