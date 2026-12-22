interface StoredResource { id: string; name?: string; type?: string; enabled: boolean }
interface StoredLine extends StoredResource {
  vpn_server?: string; vpn_username?: string; ss_server?: string; ss_port?: number; ss_method?: string
}
interface StoredRule extends StoredResource { url?: string; format?: string; domains?: string[]; cidrs?: string[] }
export interface StoredProfile { lines: StoredLine[]; rule_sets?: StoredRule[] }

export class ResourceDraft {
  id: string = '';
  type: string = '';
  creating: boolean = false;
  enabled: boolean = true;
  name: string = '';
  server: string = '';
  port: string = '';
  username: string = '';
  password: string = '';
  method: string = '';
  url: string = '';
  format: string = 'auto';
  domains: string = '';
  cidrs: string = '';

  load(profile: StoredProfile, lines: boolean, id: string): boolean {
    const line = lines ? profile.lines.find(item => item.id === id) : undefined;
    const rule = lines ? undefined : profile.rule_sets?.find(item => item.id === id);
    const item = line || rule;
    if (!item?.type || item.type === 'direct') return false;
    this.id = id;
    this.type = item.type;
    this.enabled = item.enabled;
    this.name = item.name ?? '';
    if (line) {
      this.server = (line.type === 'vpn' ? line.vpn_server : line.ss_server) || '';
      this.username = line.vpn_username || '';
      this.port = line.ss_port?.toString() ?? '';
      this.method = line.ss_method || '';
    } else if (rule) {
      this.url = rule.url || '';
      this.format = rule.format || 'auto';
      this.domains = (rule.domains || []).join('\n');
      this.cidrs = (rule.cidrs || []).join('\n');
    }
    return true;
  }
}
