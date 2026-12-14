package com.xd.xdial.android;

import java.net.InetAddress;

// Standalone JVM regression test. All addresses are literals.
public final class DirectUnderlayFactsTest {
    private static void check(boolean value, String name) {
        if (!value) throw new AssertionError(name);
    }

    public static void main(String[] args) throws Exception {
        DirectUnderlayFacts facts = new DirectUnderlayFacts();
        check(!facts.ipv4Only(false), "unknown");
        facts.addAddress(InetAddress.getByName("192.0.2.2"));
        facts.addRoute(InetAddress.getByName("0.0.0.0"), 0, false);
        check(!facts.ipv4Only(false), "stacked IPv4 default");
        facts.addRoute(InetAddress.getByName("0.0.0.0"), 0, true);
        facts.addAddress(InetAddress.getByName("fe80::1"));
        facts.addRoute(InetAddress.getByName("fe80::"), 64, true);
        facts.addRoute(InetAddress.getByName("ff00::"), 8, true);
        check(facts.ipv4Only(false), "IPv4 with local IPv6");
        check(!facts.ipv4Only(true), "NAT64");
        for (String route : new String[]{"fd00::/64", "2001:db8::/48", "::/0", "::/1"}) {
            DirectUnderlayFacts split = new DirectUnderlayFacts();
            split.addAddress(InetAddress.getByName("192.0.2.2"));
            split.addRoute(InetAddress.getByName("0.0.0.0"), 0, true);
            String[] cidr = route.split("/");
            split.addRoute(InetAddress.getByName(cidr[0]), Integer.parseInt(cidr[1]), true);
            check(!split.ipv4Only(false), route);
        }
        facts.addAddress(InetAddress.getByName("fd00::2"));
        check(!facts.ipv4Only(false), "ULA address");
    }
}
