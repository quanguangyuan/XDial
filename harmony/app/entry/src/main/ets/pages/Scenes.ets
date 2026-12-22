import bridge from 'libxdialbridge.so';
import { Catalog, Choice } from '../Catalog';
import { loadSessionProfile, storeProfile } from '../Profile';

interface Line extends Choice { enabled: boolean }
interface Binding { rule_id: string; line_id: string; partial: number }
interface Scene extends Choice { line_id: string; bindings: Binding[] }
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
  @State editing: boolean = false;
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
  }

  private async open(id: string): Promise<void> {
    if (!this.idle || this.busy) return;
    this.busy = true;
    this.notice = '';
    try {
      const stored = await loadSessionProfile(this.dir);
      if (!stored.version.every((v, i) => v === this.saved.version[i])) throw new Error('Stale');
      const view = JSON.parse(bridge.document(stored.profile, 'editor', id, stored.selection)) as Editor;
      this.lines = view.lines.filter(item => item.enabled);
      this.rules = view.rules.filter(item => item.enabled);
      this.original = view.scenario;
      this.sceneID = id;
      this.name = view.scenario?.name ?? '';
      this.line = view.scenario?.line_id ?? this.lines[0]?.id ?? '';
      this.bindings = view.scenario?.bindings.slice() ?? [];
      this.editing = true;
    } catch {
      this.notice = this.tr('无法读取场景', 'Could not load scenario');
    } finally {
      this.busy = false;
    }
  }

  private commands(remove: boolean): Command[] {
    if (remove) return [{ action: 'delete', id: this.sceneID }];
    if (!this.sceneID) return [{ action: 'create', id: '', name: this.name.trim(), line_id: this.line }];
    const edits: Command[] = [];
    if (this.name.trim() !== this.original?.name) edits.push({ action: 'rename', id: this.sceneID, name: this.name.trim() });
    if (this.line !== this.original?.line_id) edits.push({ action: 'default', id: this.sceneID, line_id: this.line });
    for (const row of this.bindings) {
      const old = this.original?.bindings.find(item => item.rule_id === row.rule_id);
      if (row.line_id !== (old?.line_id ?? '')) {
        edits.push({ action: row.line_id ? 'bind' : 'unbind', id: this.sceneID, rule_id: row.rule_id, line_id: row.line_id });
      }
    }
    return edits;
  }

  private async commit(remove: boolean): Promise<void> {
    if (this.busy || !this.idle || !this.editing) return;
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
      for (const cmd of commands) {
        raw = bridge.document(raw, 'edit', JSON.stringify(cmd), selected);
        selected = 0;
      }
      await storeProfile(this.dir, raw, current);
      this.editing = false;
      await this.reload();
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

  private options(rule: string): SelectOption[] {
    const rows: SelectOption[] = [];
    if (rule) rows.push({ value: this.tr('未绑定', 'Unbound') });
    for (const line of this.lines) rows.push({ value: line.name || line.id });
    return rows;
  }

  private pick(rule: string, index: number): void {
    if (!rule) { this.line = this.lines[index].id; return; }
    const next = this.bindings.filter(item => item.rule_id !== rule);
    next.push({ rule_id: rule, line_id: index ? this.lines[index - 1].id : '', partial: 0 });
    this.bindings = next;
  }

  @Builder
  outlet(label: string, rule: string) {
    Row({ space: 8 }) {
      Text(label).layoutWeight(1).fontColor($r('app.color.ink'))
      Select(this.options(rule)).constraintSize({ maxWidth: '60%' })
        .value(this.lines.find(item => item.id === this.route(rule))?.name || this.route(rule) || this.tr('未绑定', 'Unbound'))
        .onSelect((index: number) => this.pick(rule, index))
    }.width('100%').constraintSize({ minHeight: 48 })
  }

  build() {
    Column({ space: 14 }) {
      if (!this.idle) {
        Text(this.tr('断开连接后可编辑场景', 'Disconnect to edit scenarios')).fontColor($r('app.color.ink_secondary'))
      } else if (!this.editing) {
        ForEach(this.saved.scenarios, (item: Choice) => {
          Row({ space: 12 }) {
            Text(item.name || item.id).layoutWeight(1).fontColor($r('app.color.ink'))
            if (item.id === this.saved.selected) {
              Text(this.tr('当前', 'Current')).fontSize(14).fontColor($r('app.color.accent'))
            }
            Text('›').fontColor($r('app.color.ink_secondary'))
          }.width('100%').constraintSize({ minHeight: 48 }).onClick(() => this.open(item.id))
        }, (item: Choice) => JSON.stringify(item))
        Button(this.tr('新建场景', 'New scenario')).backgroundColor($r('app.color.accent')).onClick(() => this.open(''))
      } else {
        TextInput({ text: this.name, placeholder: this.tr('场景名称', 'Scenario name') })
          .maxLength(80).onChange(value => { this.name = value; })
        this.outlet(this.tr('默认出口', 'Default route'), '')
        if (this.sceneID) {
          ForEach(this.rules, (rule: Line) => {
            this.outlet(rule.name || rule.id, rule.id)
          }, (rule: Line) => rule.id)
        }
        Row({ space: 12 }) {
          Button(this.tr('取消', 'Cancel')).backgroundColor($r('app.color.surface_muted')).fontColor($r('app.color.ink'))
            .onClick(() => { this.editing = false; this.notice = ''; })
          Button(this.tr('保存', 'Save')).backgroundColor($r('app.color.accent'))
            .enabled(!!this.name.trim() && !!this.line).onClick(() => this.commit(false))
        }
        if (this.sceneID && this.sceneID !== this.saved.selected) {
          Button(this.tr('删除场景', 'Delete scenario')).backgroundColor(Color.Transparent)
            .fontColor($r('app.color.danger')).onClick(() => this.remove())
        }
      }
    }.width('100%').padding(16).borderRadius(20).backgroundColor($r('app.color.surface')).enabled(!this.busy)
  }
}
