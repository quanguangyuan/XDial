package main

import (
	"net/netip"

	"github.com/kafeifei/xdial/core/config"
)

// Both processes derive this order from the same reviewed packet profile.
// The worker never accepts an outbound tag, URL or credentials from the tray.
type connectionLines struct {
	lines map[string]config.Line
	urls  map[string]string
	inUse []string
	shown []shownLine
}

func lineInputs(p *config.Profile) (map[string]config.Line, map[string]string) {
	lines := make(map[string]config.Line, len(p.Lines))
	urls := map[string]string{}
	for _, l := range p.Lines {
		lines[l.ID] = l
		if l.IsGroup() && l.GroupURL != "" {
			for _, id := range l.GroupMembers {
				if urls[id] == "" {
					urls[id] = l.GroupURL
				}
			}
		}
	}
	return lines, urls
}

func reviewedLines(raw string) (*connectionLines, error) {
	p, err := config.ParseRuntimeProfile([]byte(raw))
	if err != nil {
		return nil, err
	}
	lines, urls := lineInputs(p)
	return &connectionLines{lines: lines, urls: urls, inUse: inUseLines(p), shown: connectedLines(p)}, nil
}

type outboundProber interface {
	ProbeOutboundIPForFamily(string, string, int) (string, error)
	TestOutbound(string, string, int) (int, error)
}

const (
	probeAddress uint32 = 1 << iota
	probeLatency
)

// One request per slot, followed by one reply. No variable-length fields.
type probeRequest struct{ index, flags uint32 }
type probeReply struct {
	ipv4 [4]byte
	ms   uint32
}

func (c *connectionLines) query(eng outboundProber, q probeRequest) (reply probeReply) {
	if eng == nil || uint64(q.index) >= uint64(len(c.shown)) || q.flags & ^(probeAddress|probeLatency) != 0 {
		return
	}
	l := c.shown[q.index]
	if l.tag == "" {
		return
	}
	if q.flags&probeAddress != 0 {
		if ip, err := eng.ProbeOutboundIPForFamily(l.tag, "ipv4", 6000); err == nil {
			if a, e := netip.ParseAddr(ip); e == nil && a.Is4() {
				reply.ipv4 = a.As4()
			}
		}
	}
	if q.flags&probeLatency != 0 {
		if ms, err := eng.TestOutbound(l.tag, c.urls[l.id], 5000); err == nil && ms > 0 {
			reply.ms = uint32(ms)
		}
	}
	return
}
