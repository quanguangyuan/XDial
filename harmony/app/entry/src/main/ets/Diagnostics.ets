// Only closed categories and checked numbers may reach the diagnostics surface.
export function networkName(type: string): string {
  switch (type) {
    case 'wifi': return 'Wi-Fi';
    case 'cellular': return '蜂窝网络';
    case 'ethernet': return '以太网';
    case 'other': return '其他网络';
    default: return '—';
  }
}

export function trafficTotal(bytes: number): string {
  if (!Number.isSafeInteger(bytes) || bytes < 0) return '—';
  let value = bytes;
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return value.toFixed(unit === 0 ? 0 : 1) + ' ' + units[unit];
}

export class Diagnostics {
  network: string;
  epoch: number;
  uploaded: string = '—';
  downloaded: string = '—';

  constructor(network: string, epoch: number) {
    this.network = networkName(network);
    this.epoch = epoch;
  }
}

export class SessionEvent {
  title: string;
  time: number;
  constructor(title: string, time: number) {
    this.title = title;
    this.time = time;
  }
}

// Only retain recent, known transitions in memory. Never copy VPN messages or profile data.
export class SessionHistory {
  private events: SessionEvent[] = [];
  private last: string = '';

  observe(title: string, time: number): void {
    if (title === this.last || !['未连接', '正在连接', '正在恢复连接', '已连接', '等待网络', '正在重试',
      '正在断开', '连接失败', '正在切换场景', '连接超时，请检查 VPN 授权', '未获得 VPN 授权或启动失败', '断开请求失败'].includes(title)) return;
    const initial = !this.last && title === '未连接';
    this.last = title;
    if (initial) return;
    this.events.unshift(new SessionEvent(title, time));
    if (this.events.length > 12) this.events.pop();
  }

  recent(): SessionEvent[] { return this.events.slice(); }
}
