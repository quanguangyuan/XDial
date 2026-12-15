package main

import (
	"errors"
	"maps"
	"math"
	"net/netip"
	"testing"
)

type defaultPath struct {
	luid    uint64
	index   uint32
	nextHop netip.Addr
}

type pathCost struct {
	route, iface uint32
	automatic    bool
}

func (c pathCost) total() uint64 { return uint64(c.route) + uint64(c.iface) }

type ipv4Defaults map[defaultPath]pathCost

func (routes ipv4Defaults) minimum() uint64 {
	cost := uint64(math.MaxUint64)
	for _, c := range routes {
		cost = min(cost, c.total())
	}
	return cost
}

// Windows can adjust automatic interface costs independently of route entries.
// Compare the entire minimum-cost set, including ties. This does not predict
// which path the OS will choose for a specific socket.
func compareDefaults(before, after ipv4Defaults) (int, error) {
	if len(before) == 0 || len(before) != len(after) {
		return 0, errors.New("missing or changed default route count")
	}
	oldMin, newMin := before.minimum(), after.minimum()
	changed := 0
	for path, old := range before {
		current, ok := after[path]
		if !ok || current.route != old.route {
			return 0, errors.New("default route or route metric changed")
		}
		if old.automatic != current.automatic || (!old.automatic && current.iface != old.iface) {
			return 0, errors.New("interface metric setting changed")
		}
		if (old.total() == oldMin) != (current.total() == newMin) {
			return 0, errors.New("minimum-cost default route set changed")
		}
		if old.iface != current.iface {
			changed++
		}
	}
	return changed, nil
}

func TestDefaultRouteCosts(t *testing.T) {
	a := defaultPath{1, 1, netip.MustParseAddr("192.0.2.1")}
	b := defaultPath{2, 2, netip.MustParseAddr("192.0.2.2")}
	before := ipv4Defaults{a: {10, 10, true}, b: {5, 25, true}}
	for _, tc := range []struct {
		name    string
		after   ipv4Defaults
		changes int
		fail    bool
	}{
		{"unchanged", maps.Clone(before), 0, false},
		{"automatic-drift", ipv4Defaults{a: before[a], b: {5, 35, true}}, 1, false},
		{"no-overflow", ipv4Defaults{a: before[a], b: {5, math.MaxUint32, true}}, 1, false},
		{"tie", ipv4Defaults{a: before[a], b: {5, 15, true}}, 0, true},
		{"switch", ipv4Defaults{a: before[a], b: {5, 10, true}}, 0, true},
		{"mode", ipv4Defaults{a: before[a], b: {5, 25, false}}, 0, true},
		{"route-metric", ipv4Defaults{a: before[a], b: {6, 24, true}}, 0, true},
		{"missing", ipv4Defaults{a: before[a]}, 0, true},
		{"next-hop", ipv4Defaults{a: before[a], {2, 2, a.nextHop}: before[b]}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := compareDefaults(before, tc.after)
			if (err != nil) != tc.fail || n != tc.changes {
				t.Fatalf("changed=%d, err=%v", n, err)
			}
		})
	}
	if _, err := compareDefaults(nil, nil); err == nil {
		t.Fatal("missing baseline accepted")
	}
	if _, err := compareDefaults(ipv4Defaults{a: {5, 10, false}}, ipv4Defaults{a: {5, 11, false}}); err == nil {
		t.Fatal("manual metric change accepted")
	}
}
