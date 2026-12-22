import { url, util } from '@kit.ArkTS';
import { ResourceEditor, ResourceDraft } from './ResourceEditor';
import bridge from 'libxdialbridge.so';
import { OfflineRules } from './OfflineRules';
import { Catalog, Choice } from '../Catalog';
import { loadSessionProfile, storeProfile } from '../Profile';

class ResourceRowArgs {
  title: string = '';
  subtitle: string = '';
  icon: Resource | string = $r('sys.symbol.circle');
  tint: Resource = $r('app.color.accent');
  enabled: boolean = true;
  disclosure?: boolean;
}
interface RuleSummary extends Line { domains: number; cidrs: number; host: string }
interface Line extends Choice { enabled: boolean; type?: string }
interface StoredLine extends Line {
  vpn_server?: string; vpn_username?: string; ss_server?: string; ss_port?: number; ss_method?: string
}
interface StoredRule extends Line { url?: string; format?: string; domains?: string[]; cidrs?: string[] }
interface StoredProfile { lines: StoredLine[]; rule_sets?: StoredRule[] }
interface Binding { rule_id: string; line_id: string; partial: number }
interface Scene extends Choice { line_id: string; bindings: Binding[]; source_order: boolean }
interface Editor { lines: Line[]; rules: Line[]; scenario?: Scene }
interface Command { action: string; id: string; name?: string; line_id?: string; rule_id?: string }

@Component
export struct Scenes {
  @Consume lang: string;
  @Prop saved: Catalog;
  @Prop idle: boolean;
  @Link busy: boolean;
  @Link notice: string;
  reload: () => Promise<void> = async () => {};
  @Link @Watch('resetScroll') editing: boolean;
  @Prop selected: number;
  @State draft: ResourceDraft = new ResourceDraft();
  @State tab: string = 'lines';
  @State resources: RuleSummary[] = [];
  private scroller: Scroller = new Scroller();
  back: () => void = () => {};
  choose: (index: number) => Promise<void> = async () => {};
  @State name: string = '';
  @State line: string = '';
  @State lines: Line[] = [];
  @State rules: Line[] = [];
  @State bindings: Binding[] = [];
  @State sceneID: string = '';
  private original?: Scene;
  private dir: string = '';

  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }

  aboutToAppear(): void {
    this.dir = this.getUIContext().getHostContext()!.filesDir;
    this.open('', true);
  }

  private resetScroll(): void {
    if (!this.editing) this.draft = new ResourceDraft();
    this.scroller.scrollEdge(Edge.Top);
  }

  private current(): string {
    return this.saved.scenarios[this.selected - 1]?.id || this.saved.selected;
  }

  private protectedRule(id: string): boolean {
    return id === 'xdial-connectivity-direct' || id === 'xdial-connectivity-anyconnect';
  }

  private async open(id: string, list: boolean = false): Promise<void> {
    if (this.busy || (!list && !id && !this.idle)) return;
    this.busy = true;
    this.notice = '';
    try {
      const stored = await loadSessionProfile(this.dir);
      if (!stored.version.every((v, i) => v === this.saved.version[i])) throw new Error('Stale');
      const view = JSON.parse(bridge.document(stored.profile, 'editor', id, stored.selection)) as Editor;
      const profile = JSON.parse(stored.profile) as StoredProfile;
      for (const line of view.lines) line.type = profile.lines.find(item => item.id === line.id)?.type ?? 'direct';
      this.lines = view.lines;
      this.resources = view.rules.map((rule: Line): RuleSummary => {
        const source = profile.rule_sets?.find(item => item.id === rule.id);
        return { id: rule.id, name: rule.name || rule.id, enabled: rule.enabled, type: source?.type,
          domains: source?.domains?.length ?? 0, cidrs: source?.cidrs?.length ?? 0, host: this.resourceHost(source?.url) };
      });
      if (list) return;
      const bound = view.scenario?.bindings ?? [];
      const rows: Line[] = [];
      for (const binding of bound) {
        const item = view.rules.find(rule => rule.id === binding.rule_id);
        if (item) rows.push(item);
      }
      if (!view.scenario?.source_order) {
        for (const rule of view.rules) {
          if (!this.protectedRule(rule.id) && !bound.some(b => b.rule_id === rule.id)) rows.push(rule);
        }
      }
      this.rules = rows;
      this.original = view.scenario;
      this.sceneID = id;
      this.name = view.scenario?.name ?? '';
      this.line = view.scenario?.line_id ?? this.lines.find(l => l.enabled && l.id === 'direct')?.id ??
        this.lines.find(l => l.enabled)?.id ?? '';
      this.bindings = view.scenario?.bindings.slice() ?? [];
      this.editing = true;
    } catch {
      this.notice = this.tr('无法读取场景', 'Could not load scenario');
    } finally {
      this.busy = false;
    }
  }

  private async editResource(id: string): Promise<void> {
    if (this.tab === 'scenarios') { await this.open(id); return; }
    if (!this.idle || this.busy || (this.tab === 'rules' && this.protectedRule(id))) return;
    const lines = this.tab === 'lines';
    const draft = new ResourceDraft();
    this.notice = '';
    if (!id) {
      draft.id = util.generateRandomUUID();
      draft.creating = true;
      draft.type = lines ? 'vpn' : 'manual';
      draft.enabled = !lines;
      draft.method = 'aes-256-gcm';
    } else {
      this.busy = true;
      try {
        const stored = await loadSessionProfile(this.dir);
        if (!stored.version.every((v, i) => v === this.saved.version[i])) throw new Error('Stale');
        const profile = JSON.parse(stored.profile) as StoredProfile;
        const line = lines ? profile.lines.find(item => item.id === id) : undefined;
        const rule = lines ? undefined : profile.rule_sets?.find(item => item.id === id);
        const item = line || rule;
        if (!item?.type || item.type === 'direct') return;
        draft.id = id;
        draft.type = item.type;
        draft.enabled = item.enabled;
        draft.name = item.name;
        if (line) {
          draft.server = (line.type === 'vpn' ? line.vpn_server : line.ss_server) || '';
          draft.username = line.vpn_username || '';
          draft.port = line.ss_port?.toString() ?? '';
          draft.method = line.ss_method || '';
        } else if (rule) {
          draft.url = rule.url || '';
          draft.format = rule.format || 'auto';
          draft.domains = (rule.domains || []).join('\n');
          draft.cidrs = (rule.cidrs || []).join('\n');
        }
      } catch {
        this.notice = this.tr('无法读取配置', 'Cannot load configuration');
        return;
      } finally {
        this.busy = false;
      }
    }
    this.draft = draft;
    this.editing = true;
  }

  private async saveResource(remove: boolean): Promise<void> {
    if (this.busy || !this.editing || !this.idle || !this.draft.id) return;
    this.busy = true;
    this.notice = '';
    try {
      const stored = await loadSessionProfile(this.dir);
      const current = (): boolean => this.idle && stored.version.every((v, i) => v === this.saved.version[i]);
      if (!current()) throw new Error('Stale');
      const action = (this.tab === 'lines' ? 'line_' : 'rule_') + (remove ? 'delete' : 'edit');
      const next = bridge.document(stored.profile, action, JSON.stringify(this.draft), stored.selection);
      await storeProfile(this.dir, next, current);
      this.editing = false;
      await this.reload();
      await this.open('', true);
      if (!this.notice) this.notice = remove ? this.tr('已删除', 'Deleted') : this.tr('已保存', 'Saved');
    } catch {
      this.notice = remove ? this.tr('无法删除，请先解除引用。', 'Remove references before deleting.') :
        this.tr('请检查名称和配置。更换服务器或账号后需重新输入密码。', 'Check the settings. Enter the password again after changing the server or account.');
    } finally {
      this.busy = false;
    }
  }

  private confirmDeleteResource(): void {
    this.getUIContext().showAlertDialog({
      title: this.tab === 'lines' ? this.tr('删除线路？', 'Delete Line?') : this.tr('删除规则？', 'Delete Rule?'),
      message: this.draft.name,
      primaryButton: { value: this.tr('取消', 'Cancel'), action: () => {} },
      secondaryButton: { value: this.tr('删除', 'Delete'), action: () => this.saveResource(true) }
    });
  }

  private commands(remove: boolean): Command[] {
    if (remove) return [{ action: 'delete', id: this.sceneID }];
    const edits: Command[] = [];
    if (!this.sceneID) {
      edits.push({ action: 'create', id: '', name: this.name.trim(), line_id: this.line });
    } else {
      if (this.name.trim() !== this.original?.name) edits.push({ action: 'rename', id: this.sceneID, name: this.name.trim() });
      if (this.line !== this.original?.line_id) edits.push({ action: 'default', id: this.sceneID, line_id: this.line });
    }
    for (const row of this.bindings) {
      const old = this.original?.bindings.find(item => item.rule_id === row.rule_id);
      if (row.line_id !== (old?.line_id ?? '')) {
        edits.push({ action: row.line_id ? 'bind' : 'unbind', id: this.sceneID, rule_id: row.rule_id, line_id: row.line_id });
      }
    }
    return edits;
  }

  private async commit(remove: boolean): Promise<void> {
    if (this.busy || !this.idle || !this.editing || (remove && this.sceneID === this.current())) return;
    const commands = this.commands(remove);
    if (!commands.length) { this.editing = false; return; }
    this.busy = true;
    this.notice = '';
    try {
      const stored = await loadSessionProfile(this.dir);
      const current = (): boolean => this.idle && stored.version.every((v, i) => v === this.saved.version[i]);
      if (!current()) throw new Error('Stale');
      let raw = stored.profile;
      // Apply the saved index exactly once. Deleting an earlier row shifts the indices.
      let selected = stored.selection;
      let target = this.sceneID;
      for (const cmd of commands) {
        cmd.id = target;
        raw = bridge.document(raw, 'edit', JSON.stringify(cmd), selected);
        selected = 0;
        if (cmd.action === 'create') {
          const choices = (JSON.parse(bridge.document(raw, 'editor', '', 0)) as Catalog).scenarios;
          target = choices[choices.length - 1].id;
        }
      }
      await storeProfile(this.dir, raw, current);
      this.editing = false;
      await this.reload();
      if (!this.notice) this.notice = remove ? this.tr('已删除', 'Deleted') : this.tr('已保存', 'Saved');
    } catch {
      this.notice = remove ? this.tr('无法删除，请检查自动选择条件。', 'Check automatic conditions before deleting.') :
        this.tr('保存失败，请检查名称和出口。', 'Could not save. Check the name and routes.');
    } finally {
      this.busy = false;
    }
  }

  private remove(): void {
    this.getUIContext().showAlertDialog({
      title: this.tr('删除场景？', 'Delete scenario?'), message: this.name,
      primaryButton: { value: this.tr('取消', 'Cancel'), action: () => {} },
      secondaryButton: { value: this.tr('删除', 'Delete'), action: () => this.commit(true) }
    });
  }

  private route(rule: string): string {
    return rule ? this.bindings.find(item => item.rule_id === rule)?.line_id ?? '' : this.line;
  }

  private pick(rule: string, line: string): void {
    if (this.busy || !this.idle || this.protectedRule(rule)) return;
    if (!rule) { this.line = line; return; }
    const next = this.bindings.filter(item => item.rule_id !== rule);
    next.push({ rule_id: rule, line_id: line, partial: 0 });
    this.bindings = next;
  }

  private options(rule: string): MenuElement[] {
    const rows: MenuElement[] = [];
    if (rule) rows.push({ value: this.tr('跟随默认', 'Use Default'), action: () => this.pick(rule, '') });
    for (const line of this.lines) {
      if (line.enabled) rows.push({ value: line.name || line.id, action: () => this.pick(rule, line.id) });
    }
    return rows;
  }

  private summary(index: number): string {
    const card = this.saved.cards[index];
    if (!card?.target) return this.tr('还没有设置出口', 'No exit set yet');
    const target = card.target === '直连' ? this.tr('直连', 'Direct') : card.target;
    return card.bindingCount ? card.bindingCount.toString() + this.tr(' 条分流规则，其余走', ' rules, otherwise via ') + target :
      this.tr('全部流量走', 'All traffic via ') + target;
  }

  private async useScene(): Promise<void> {
    if (!this.idle || this.busy || !this.sceneID || this.current() === this.sceneID) return;
    const index = this.saved.scenarios.findIndex(s => s.id === this.sceneID);
    if (index >= 0) await this.choose(index + 1);
  }

  @Builder
  outlet(label: string, rule: string, active: boolean) {
    Button({ type: ButtonType.Normal }) {
      Row({ space: 8 }) {
        if (this.protectedRule(rule)) {
          SymbolGlyph($r('sys.symbol.lock_shield_fill')).fontSize(16).fontColor([$r('app.color.accent')])
        }
        Text(label).layoutWeight(1).fontSize(16).fontColor($r('app.color.ink'))
        Text(this.lines.find(item => item.id === this.route(rule))?.name || this.route(rule) || this.tr('跟随默认', 'Use Default'))
          .fontSize(15).fontColor($r('app.color.ink_secondary')).constraintSize({ maxWidth: '45%' }).textAlign(TextAlign.End)
        SymbolGlyph($r('sys.symbol.chevron_down')).fontSize(12).fontColor([$r('app.color.ink_secondary')])
      }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16, top: 8, bottom: 8 })
    }.width('100%').padding(0).backgroundColor(Color.Transparent)
      .enabled(this.idle && !this.busy && active && !this.protectedRule(rule)).bindMenu(this.options(rule), { placement: Placement.BottomRight })
  }

  private tabTitle(): string {
    if (this.tab === 'lines') return this.tr('线路', 'Lines');
    if (this.tab === 'rules') return this.tr('规则', 'Rules');
    return this.tr('场景', 'Scenes');
  }

  private editorTitle(create: boolean): string {
    if (this.tab === 'lines') return create ? this.tr('新建线路', 'New Line') : this.tr('编辑线路', 'Edit Line');
    if (this.tab === 'rules') return create ? this.tr('新建规则', 'New Rule') : this.tr('编辑规则', 'Edit Rule');
    return create ? this.tr('新建场景', 'New Scenario') : this.tr('编辑场景', 'Edit Scenario');
  }

  @Builder
  header() {
    Row() {
      Button({ type: ButtonType.Normal }) {
        Row({ space: 4 }) {
          SymbolGlyph($r('sys.symbol.chevron_left')).fontSize(16).fontColor([$r('app.color.accent')])
          Text(this.editing ? this.tabTitle() : this.tr('设置', 'Settings')).fontSize(15).fontColor($r('app.color.accent'))
        }
      }.width(84).height(44).padding(0).backgroundColor(Color.Transparent).enabled(!this.busy).onClick(this.back)
      Text(this.editing ? this.editorTitle(this.tab === 'scenarios' ? !this.sceneID : this.draft.creating) :
        this.tr('线路与规则', 'Lines & Rules')).fontSize(18).fontWeight(FontWeight.Bold).fontColor($r('app.color.ink'))
        .textAlign(TextAlign.Center).layoutWeight(1).maxLines(1).textOverflow({ overflow: TextOverflow.Ellipsis })
      Row() {
        if (this.editing) {
          Button(this.tr('保存', 'Save')).type(ButtonType.Capsule).height(36)
            .backgroundColor($r('app.color.surface')).fontColor($r('app.color.accent'))
            .enabled(this.idle && !this.busy && (this.tab === 'scenarios' ? !!this.name.trim() && !!this.line : !!this.draft.name.trim()))
            .onClick(() => { if (this.tab === 'scenarios') this.commit(false); else this.saveResource(false); })
        } else {
          Button({ type: ButtonType.Circle }) {
            SymbolGlyph($r('sys.symbol.plus')).fontSize(24).fontColor([$r('app.color.accent')]).accessibilityLevel('no')
          }.width(44).height(44).backgroundColor(Color.Transparent).accessibilityText(this.editorTitle(true))
            .enabled(this.idle && !this.busy).onClick(() => this.editResource(''))
        }
      }.width(84).justifyContent(FlexAlign.End)
    }.width('100%')
  }

  @Builder
  resourceTab(group: string, label: string) {
    Button(label).type(ButtonType.Normal).height(36).layoutWeight(1).padding(0).borderRadius(8)
      .backgroundColor(this.tab === group ? $r('app.color.surface') : Color.Transparent)
      .fontColor(this.tab === group ? $r('app.color.accent') : $r('app.color.ink'))
      .fontWeight(this.tab === group ? FontWeight.Medium : FontWeight.Normal)
      .accessibilityDescription(this.tab === group ? this.tr('已选择', 'Selected') : '')
      .enabled(!this.busy).onClick(() => { this.tab = group; this.notice = ''; this.resetScroll(); })
  }

  @Builder
  list() {
    Column() {
      ForEach(this.saved.scenarios, (item: Choice, index: number) => {
        if (index) { Divider().margin({ left: 50, right: 16 }) }
        Button({ type: ButtonType.Normal }) {
          this.resourceRow({ title: item.name || item.id, subtitle: this.summary(index),
            icon: this.current() === item.id ? $r('sys.symbol.checkmark_circle_fill') : $r('sys.symbol.circle'),
            tint: this.current() === item.id ? $r('app.color.success') : $r('app.color.ink_secondary'),
            enabled: true, disclosure: true })
        }.width('100%').padding(0).backgroundColor(Color.Transparent).enabled(!this.busy)
          .accessibilityDescription(this.current() === item.id ? this.tr('当前场景', 'Current Scenario') : '')
          .onClick(() => this.open(item.id))
      }, (item: Choice, index: number) => JSON.stringify([item, this.saved.cards[index], this.current()]))
    }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
  }

  @Builder
  heading(label: string) {
    Text(label).fontSize(14).fontColor($r('app.color.ink_secondary')).padding({ left: 14, right: 14 }).margin({ top: 12 })
  }

  @Builder
  action(destructive: boolean) {
    Button({ type: ButtonType.Normal }) {
      Row({ space: 10 }) {
        SymbolGlyph(destructive ? $r('sys.symbol.trash') : $r('sys.symbol.checkmark_circle')).fontSize(18)
          .fontColor([destructive ? $r('app.color.danger') : $r('app.color.accent')])
        Text(destructive ? this.tr('删除场景', 'Delete Scenario') :
          this.sceneID === this.current() ? this.tr('当前场景', 'Current Scenario') : this.tr('设为当前场景', 'Use This Scenario'))
          .layoutWeight(1).fontSize(16).fontColor(destructive ? $r('app.color.danger') : $r('app.color.accent'))
      }.width('100%')
    }.width('100%').height(48).padding({ left: 16, right: 16 }).backgroundColor($r('app.color.surface')).borderRadius(22)
      .enabled(!this.busy && this.sceneID !== this.current()).opacity(this.sceneID === this.current() ? 0.5 : 1)
      .onClick(() => { if (destructive) this.remove(); else this.useScene(); })
  }

  @Builder
  editor() {
    this.heading(this.tr('基本信息', 'Basics'))
    Column() {
      Row({ space: 12 }) {
        Text(this.tr('场景名称', 'Scenario name')).fontSize(16).fontColor($r('app.color.ink'))
        TextInput({ text: this.name }).height(48).layoutWeight(1).fontSize(16).textAlign(TextAlign.End)
          .padding(0).borderRadius(0).backgroundColor(Color.Transparent).fontColor($r('app.color.ink'))
          .accessibilityText(this.tr('场景名称', 'Scenario name')).enabled(this.idle && !this.busy)
          .onChange(value => { this.name = value; })
      }.width('100%').padding({ left: 16, right: 16 })
      Divider().margin({ left: 16, right: 16 })
      this.outlet(this.tr('默认出口', 'Default Exit'), '', true)
    }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
    this.heading(this.tr('分流绑定', 'Rule Bindings'))
    Column() {
      if (!this.rules.length) {
        Text(this.tr('暂无规则绑定', 'No rule bindings')).fontColor($r('app.color.ink_secondary')).padding(16)
      }
      ForEach(this.rules, (rule: Line, index: number) => {
        if (index) { Divider().margin({ left: 16, right: 16 }) }
        this.outlet((rule.name || rule.id) + (this.original?.bindings.find(row => row.rule_id === rule.id)?.partial ?
          this.tr('（部分条件）', ' (partial conditions)') : ''), rule.id, rule.enabled)
      }, (rule: Line) => rule.id)
    }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
    if (this.original?.source_order) { this.heading(this.tr('匹配顺序沿用导入配置', 'Match order follows the imported configuration')) }
    if (!this.idle) {
      this.heading(this.tr('断开连接后才能修改场景。', 'Disconnect to edit this scenario.'))
    } else if (this.sceneID) {
      this.action(false)
      this.action(true)
    }
  }

  private resourceHost(address?: string): string {
    if (!address) return '';
    try { return url.URL.parseURL(address).host; } catch (e) { return ''; }
  }

  @Builder
  resourceRow(args: ResourceRowArgs) {
    Row({ space: 12 }) {
      Row() {
        if (typeof args.icon === 'string') {
          Shape() {
            Path().commands(args.icon).fill(Color.Transparent)
              .stroke(args.tint).strokeWidth('1.6px').strokeLineCap(LineCapStyle.Round).strokeLineJoin(LineJoinStyle.Round)
          }.width(20).height(20).viewPort({ width: '24px', height: '24px' }).accessibilityLevel('no')
        } else {
          SymbolGlyph(args.icon).fontSize(20).fontColor([args.tint]).accessibilityLevel('no')
        }
      }.width(22).justifyContent(FlexAlign.Center)
      Column({ space: 4 }) {
        Text(args.title).fontSize(16).fontColor($r('app.color.ink'))
        if (args.subtitle) { Text(args.subtitle).fontSize(13).fontColor($r('app.color.ink_secondary')) }
      }.alignItems(HorizontalAlign.Start).layoutWeight(1)
      if (!args.enabled) {
        Text(this.tr('停用', 'Off')).fontSize(13).fontColor($r('app.color.ink_secondary'))
      }
      if (args.disclosure) {
        SymbolGlyph($r('sys.symbol.chevron_right')).fontSize(13)
          .fontColor([$r('app.color.ink_secondary')]).accessibilityLevel('no')
      }
    }.width('100%').constraintSize({ minHeight: 56 }).padding({ left: 16, right: 16, top: 10, bottom: 10 })
      .accessibilityGroup(true)
  }

  @Builder
  resourceEmpty(icon: Resource, title: string) {
    Column({ space: 12 }) {
      SymbolGlyph(icon).fontSize(32).fontColor([$r('app.color.ink_secondary')]).accessibilityLevel('no')
      Text(title).fontSize(18).fontWeight(FontWeight.Bold).fontColor($r('app.color.ink'))
    }.width('100%').constraintSize({ minHeight: 176 }).justifyContent(FlexAlign.Center)
      .backgroundColor($r('app.color.surface')).borderRadius(22)
  }

  private lineIcon(type: string): Resource | string {
    switch (type) {
      case 'direct': return $r('sys.symbol.arrow_right');
      case 'vpn':
        return 'M3 21V3h11v18H3z M14 9h7v12h-7 M7 7h3 M7 11h3 M7 15h3 M17 13h1 M17 17h1';
      case 'tailscale': return $r('sys.symbol.arrowshape_3_triangle_path');
      default:
        return 'M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20z ' +
          'M12 2c-3 2-4.5 5.7-4.5 10S9 20 12 22 M12 2c3 2 4.5 5.7 4.5 10s-1.5 8-4.5 10 M3 8h18 M3 16h18';
    }
  }

  private lineType(type: string): string {
    switch (type) {
      case 'direct': return 'Direct';
      case 'vpn': return 'AnyConnect';
      case 'shadowsocks': return 'Shadowsocks';
      case 'trojan': return 'Trojan';
      case 'tailscale': return 'Tailscale';
      case 'vmess': return 'VMess';
      default: return type;
    }
  }

  @Builder
  linesSettings() {
    Column({ space: 12 }) {
      if (this.lines.length) {
        Column() {
          ForEach(this.lines, (line: Line, index: number) => {
            if (index) { Divider().margin({ left: 50, right: 16 }) }
            if (line.type !== 'direct') {
              Button({ type: ButtonType.Normal }) {
                this.resourceRow({ title: line.name || line.id, subtitle: this.lineType(line.type ?? ''), icon: this.lineIcon(line.type ?? ''),
                  tint: line.type === 'tailscale' ? $r('app.color.warning') : $r('app.color.accent'),
                  enabled: line.enabled, disclosure: true })
              }.width('100%').padding(0).backgroundColor(Color.Transparent).enabled(this.idle && !this.busy)
                .onClick(() => { this.editResource(line.id); })
            } else {
              this.resourceRow({ title: line.type === 'direct' && (!line.name || line.name === 'direct') ? this.tr('直连', 'Direct') : line.name,
                subtitle: this.lineType(line.type ?? ''), icon: this.lineIcon(line.type ?? ''),
                tint: $r('app.color.accent'), enabled: line.enabled })
            }
          }, (line: Line) => JSON.stringify(line))
        }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
      } else {
        this.resourceEmpty($r('sys.symbol.arrowshape_3_triangle_path'), this.tr('暂无线路', 'No lines'))
      }
    }.width('100%').alignItems(HorizontalAlign.Start)
  }

  private ruleSummary(rule: RuleSummary): string {
    if (rule.type === 'url') return rule.host || this.tr('远程规则集', 'Remote rule set');
    return this.tr(rule.domains + ' 个域名 · ' + rule.cidrs + ' 个 CIDR',
      rule.domains + ' domains · ' + rule.cidrs + ' CIDRs');
  }

  @Builder
  rulesSettings() {
    Column({ space: 18 }) {
      if (this.resources.length) {
        Column() {
          ForEach(this.resources, (rule: RuleSummary, index: number) => {
            if (index) { Divider().margin({ left: 50, right: 16 }) }
            Button({ type: ButtonType.Normal }) {
              this.resourceRow({ title: rule.name, subtitle: this.ruleSummary(rule), icon: this.protectedRule(rule.id) ? $r('sys.symbol.lock_shield_fill') :
                  (rule.enabled ? $r('sys.symbol.checkmark_circle_fill') : $r('sys.symbol.circle')),
                tint: this.protectedRule(rule.id) ? $r('app.color.accent') :
                  (rule.enabled ? $r('app.color.success') : $r('app.color.ink_secondary')),
                enabled: rule.enabled, disclosure: !this.protectedRule(rule.id) })
            }.width('100%').padding(0).backgroundColor(Color.Transparent).enabled(this.idle && !this.busy && !this.protectedRule(rule.id))
              .onClick(() => { this.editResource(rule.id); })
          }, (rule: RuleSummary) => JSON.stringify(rule))
        }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
      } else {
        this.resourceEmpty($r('sys.symbol.list_bullet_square'), this.tr('暂无规则', 'No rules'))
      }
      OfflineRules({ idle: this.idle, busy: $busy, notice: $notice })
    }.width('100%').alignItems(HorizontalAlign.Start)
  }

  build() {
    Column({ space: 8 }) {
      this.header()
      if (!this.editing) {
        Row({ space: 3 }) {
          this.resourceTab('lines', this.tr('线路', 'Lines'))
          this.resourceTab('rules', this.tr('规则', 'Rules'))
          this.resourceTab('scenarios', this.tr('场景', 'Scenes'))
        }.width('100%').padding(3).borderRadius(11).backgroundColor($r('app.color.hairline'))
      }
      if (this.notice) { Text(this.notice).fontColor($r('app.color.warning')).fontSize(14) }
      Scroll(this.scroller) {
        Column({ space: 10 }) {
          if (this.editing && this.tab !== 'scenarios') {
            ResourceEditor({ resourceGroup: this.tab, resourceDraft: $draft, idle: this.idle, busy: this.busy,
              remove: () => this.confirmDeleteResource() })
          } else if (this.editing) {
            this.editor()
          } else if (this.tab === 'scenarios') {
            if (this.saved.scenarios.length) {
              this.list()
            } else {
              this.resourceEmpty($r('sys.symbol.square_grid_2x2'), this.tr('暂无场景', 'No scenes'))
            }
          } else if (this.tab === 'rules') {
            this.rulesSettings()
          } else {
            this.linesSettings()
          }
        }.width('100%').alignItems(HorizontalAlign.Start).padding({ top: 8, bottom: 28 })
      }.width('100%').layoutWeight(1).align(Alignment.Top)
    }.width('100%').height('100%').padding({ top: 8, left: 16, right: 16 })
  }
}
