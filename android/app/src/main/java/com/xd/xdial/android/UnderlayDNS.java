package com.xd.xdial.android;

import java.net.Inet6Address;
import java.net.InetAddress;

/** Reports the captured Underlay's resolvers as dialable addresses.
 * A link-local IPv6 resolver is reachable only through its link, but Android
 * may report it without a scope (seen right after Wi-Fi joins while cellular is
 * up). Unscoped, connect() fails with EINVAL. The captured network's interface
 * index is that link; a numeric zone avoids interface-name lookups that Android
 * denies to apps. */
final class UnderlayDNS {
 private UnderlayDNS(){}
 static String address(InetAddress server,int interfaceIndex){
  String host=server.getHostAddress();
  if(!(server instanceof Inet6Address)||!server.isLinkLocalAddress()||interfaceIndex<=0)return host;
  int zone=host.indexOf('%');
  return (zone<0?host:host.substring(0,zone))+"%"+interfaceIndex;
 }
}
