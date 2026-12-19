import { VpnExtensionAbility, vpnExtension, connection } from '@kit.NetworkKit';
import { Want } from '@kit.AbilityKit';
import { fileIo } from '@kit.CoreFileKit';
import { hilog } from '@kit.PerformanceAnalysisKit';
import bridge from 'libxdialbridge.so';
import { refresh } from '../Network';

const LOG_DOMAIN = 0x0000;
const LOG_TAG = 'XDialVPN';
// Acceptance Profile placed in the entry module's files directory by the test environment.
const PROFILE_FILE = 'vpn-profile.json';

class Preparation {
  profile: string = '';
  dns: string[] = [];
  netId: number = 0;
  base: string = '';
}

// System TUN parameters the core derives from the compiled TUN inbound.
// Addresses and routes are CIDR strings already validated by the core.
class Tunnel {
  mtu: number = 0;
  addresses: string[] = [];
  routes: string[] = [];
  dns: string[] = [];
}

// connection.NetAddress.family values.
enum Family { IPv4 = 1, IPv6 = 2 }

function family(address: string): Family {
  return address.includes(':') ? Family.IPv6 : Family.IPv4;
}

function link(cidr: string): connection.LinkAddress {
  const parts = cidr.split('/');
  const address = parts[0];
  return { address: { address, family: family(address) }, prefixLength: Number(parts[1]) } as connection.LinkAddress;
}

function route(cidr: string): connection.RouteInfo {
  const destination = link(cidr);
  return {
    interface: '', destination, gateway: destination.address, hasGateway: false, isDefaultRoute: true
  } as connection.RouteInfo;
}

export default class XDialVpnAbility extends VpnExtensionAbility {
  private vpn?: vpnExtension.VpnConnection;
  private handle: number = 0;
  private closed: boolean = false;

  onCreate(want: Want): void {
    this.connect().catch(async (e: Error) => {
      if (this.closed) return;
      hilog.error(LOG_DOMAIN, LOG_TAG, 'start failed %{public}s', e.message);
      await this.close().catch(() => hilog.error(LOG_DOMAIN, LOG_TAG, 'release failed'));
      try {
        await vpnExtension.stopVpnExtensionAbility(want);
      } catch {
        hilog.error(LOG_DOMAIN, LOG_TAG, 'extension stop failed');
      }
    });
  }

  private async connect(): Promise<void> {
    const vpn = vpnExtension.createVpnConnection(this.context);
    this.vpn = vpn;
    if (canIUse('SystemCapability.Communication.NetManager.Vpn') && typeof vpn.protectProcessNet === 'function') {
      await vpn.protectProcessNet();
    } else {
      throw new Error('VPN process protection unavailable');
    }
    if (this.closed) return;
    const request = new Preparation();
    request.base = this.context.filesDir;
    request.profile = fileIo.readTextSync(request.base + '/' + PROFILE_FILE);
    this.handle = bridge.create();
    const net = refresh(this.handle);
    request.dns = net.dns;
    request.netId = net.netId;
    const tunnel = JSON.parse(await bridge.prepare(this.handle, JSON.stringify(request))) as Tunnel;
    if (this.closed) return;
    const routes = tunnel.routes.map(route);
    const fd = await vpn.create({
      addresses: tunnel.addresses.map(link), routes, dnsAddresses: tunnel.dns, mtu: tunnel.mtu,
      isIPv4Accepted: routes.some(r => r.destination.address.family === Family.IPv4),
      isIPv6Accepted: routes.some(r => r.destination.address.family === Family.IPv6)
    });
    if (this.closed) {
      await vpn.destroy();
      return;
    }
    await bridge.start(this.handle, fd);
    hilog.info(LOG_DOMAIN, LOG_TAG, 'VPN started MTU %{public}d', tunnel.mtu);
  }

  private async close(): Promise<void> {
    if (this.closed) return;
    this.closed = true;
    const id = this.handle;
    this.handle = 0;
    try {
      if (id) {
        try {
          hilog.info(LOG_DOMAIN, LOG_TAG, 'traffic %{public}s', bridge.traffic(id));
        } finally {
          bridge.release(id);
        }
      }
    } finally {
      try {
        await this.vpn?.destroy();
        hilog.info(LOG_DOMAIN, LOG_TAG, 'destroyed');
      } catch {
        hilog.error(LOG_DOMAIN, LOG_TAG, 'destroy failed');
      }
    }
  }

  onDestroy(): void {
    this.close().catch(() => hilog.error(LOG_DOMAIN, LOG_TAG, 'release failed'));
  }
}
