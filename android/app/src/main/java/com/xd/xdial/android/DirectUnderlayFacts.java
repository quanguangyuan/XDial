package com.xd.xdial.android;

import java.net.Inet4Address;
import java.net.Inet6Address;
import java.net.InetAddress;

/** Address and route facts from one physical Android Network observation. */
final class DirectUnderlayFacts {
    private boolean ipv4Address;
    private boolean ipv4Default;
    private boolean usableIPv6;

    void addAddress(InetAddress ip) {
        if (ip.isAnyLocalAddress() || ip.isLoopbackAddress() || ip.isMulticastAddress() || ip.isLinkLocalAddress()) return;
        if (ip instanceof Inet6Address) usableIPv6 = true;
        if (ip instanceof Inet4Address) ipv4Address = true;
    }

    void addRoute(InetAddress network, int prefix, boolean onBaseInterface) {
        if (network instanceof Inet4Address) {
            // A CLAT stacked interface's IPv4 default cannot establish native IPv4.
            if (prefix == 0 && onBaseInterface) ipv4Default = true;
            return;
        }
        if (network.isLinkLocalAddress() && prefix >= 10) return;
        if (network.isMulticastAddress() && prefix >= 8) return;
        if ((network.isLoopbackAddress() || network.isAnyLocalAddress()) && prefix == 128) return;
        usableIPv6 = true;
    }

    boolean ipv4Only(boolean hasNat64Prefix) {
        return ipv4Address && ipv4Default && !usableIPv6 && !hasNat64Prefix;
    }
}
