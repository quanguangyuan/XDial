class RowArgs {
  title: string = '';
  active: boolean = true;
  action: () => void = () => {};
  glyph?: string;
  icon?: Resource;
  hideChevron?: boolean;
}
class ToggleArgs { title: string = ''; on: boolean = false; change: (on: boolean) => void = () => {}; }
class NoteArgs { text: string = ''; }
class EditorValueArgs { label: string = ''; value: string = ''; picker?: boolean; }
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
}
class ResourceField {
  label: string = '';
  value: string = '';
  change: (value: string) => void = () => {};
  type?: InputType;
  multiline?: boolean;
  placeholder?: string;
}

@Component
export struct ResourceEditor {
  @Consume lang: string;
  @Prop resourceGroup: string;
  @Link resourceDraft: ResourceDraft;
  @Prop idle: boolean;
  @Prop busy: boolean;
  remove: () => void = () => {};
  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }
  private canEditResources(): boolean { return this.idle && !this.busy; }

  @Builder
  toggleRow(args: ToggleArgs) {
    Row() {
      Text(args.title).layoutWeight(1)
      Toggle({ type: ToggleType.Switch, isOn: args.on })
        .selectedColor($r('app.color.accent'))
        .accessibilityText(args.title).onChange(args.change)
    }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16, top: 8, bottom: 8 })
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

  private resourceTypeLabel(kind: string): string {
    if (this.resourceGroup === 'lines') return this.lineType(kind);
    switch (kind) {
      case 'url': return 'URL';
      case 'manual': return this.tr('手动', 'Manual');
      case 'application': return this.tr('应用', 'Application');
      case 'group': return this.tr('组合', 'Group');
      case 'native': return this.tr('原生', 'Native');
      default: return kind;
    }
  }

  private resourceTypeOptions(): MenuElement[] {
    const types = this.resourceGroup === 'lines' ? ['vpn', 'shadowsocks'] : ['manual', 'url'];
    return types.map((kind: string): MenuElement => ({
      value: this.resourceTypeLabel(kind),
      action: () => {
        if (this.resourceDraft.type !== kind) {
          this.resourceDraft.type = kind;
          this.resourceDraft.password = '';
          this.resourceDraft.server = '';
        }
      }
    }));
  }

  private ruleFormatLabel(format: string): string {
    switch (format) {
      case 'srs':
      case 'binary': return 'sing-box .srs';
      case 'json':
      case 'source': return 'sing-box .json';
      case 'text': return this.tr('纯文本列表', 'Plain Text List');
      default: return this.tr('自动', 'Auto');
    }
  }

  private ruleFormatOptions(): MenuElement[] {
    return ['auto', 'srs', 'json', 'text'].map((format: string): MenuElement => ({
      value: this.ruleFormatLabel(format),
      action: () => { this.resourceDraft.format = format; }
    }));
  }

  @Builder
  editorHeading(args: NoteArgs) {
    Text(args.text).fontSize(14).fontWeight(FontWeight.Medium).fontColor($r('app.color.ink_secondary'))
      .padding({ left: 14, right: 14 }).margin({ top: 12 })
  }

  @Builder
  editorNote(note: string) {
    Text(note).fontSize(13).fontColor($r('app.color.ink_secondary')).padding({ left: 14, right: 14 })
  }

  @Builder
  editorDivider() {
    Divider().color($r('app.color.hairline')).margin({ left: 16, right: 16 })
  }

  @Builder
  editorValue(args: EditorValueArgs) {
    Row({ space: 8 }) {
      if (args.label) { Text(args.label).fontSize(16).fontColor($r('app.color.ink')).layoutWeight(1) }
      Text(args.value).fontSize(15).fontColor($r('app.color.ink_secondary'))
      if (args.picker) { SymbolGlyph($r('sys.symbol.chevron_down')).fontSize(12)
          .fontColor([$r('app.color.ink_secondary')]).accessibilityLevel('no') }
    }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16, top: 8, bottom: 8 })
  }

  @Builder
  editorAction(args: RowArgs, destructive: boolean = false) {
    Button({ type: ButtonType.Normal }) {
      Row({ space: 10 }) {
        if (destructive || args.icon) {
          SymbolGlyph(destructive ? $r('sys.symbol.trash') : args.icon).fontSize(18)
            .fontColor([destructive ? $r('app.color.danger') : $r('app.color.accent')]).accessibilityLevel('no')
        }
        Text(args.title).fontSize(16).layoutWeight(1).textAlign(TextAlign.Start)
          .fontColor(destructive ? $r('app.color.danger') : $r('app.color.accent'))
      }.width('100%')
    }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16 })
      .backgroundColor(Color.Transparent).enabled(args.active).opacity(args.active ? 1 : 0.5).onClick(args.action)
  }

  @Builder
  resourceField(field: ResourceField) {
    if (field.multiline) {
      TextArea({ text: field.value, placeholder: field.placeholder || field.label }).height(112)
        .backgroundColor(Color.Transparent).borderRadius(0).padding({ left: 16, right: 16, top: 12, bottom: 12 })
        .fontSize(15).fontFamily('monospace').fontColor($r('app.color.ink'))
        .placeholderColor($r('app.color.ink_secondary')).accessibilityText(field.label)
        .enabled(this.canEditResources()).onChange(field.change)
    } else {
      Row({ space: 12 }) {
        Text(field.label).fontSize(16).fontColor($r('app.color.ink')).constraintSize({ maxWidth: '48%' })
        TextInput({ text: field.value, placeholder: field.placeholder }).type(field.type || InputType.Normal).height(48).layoutWeight(1)
          .fontSize(16).textAlign(TextAlign.End).fontColor($r('app.color.ink'))
          .padding(0).borderRadius(0).backgroundColor(Color.Transparent)
          .accessibilityText(field.label).enabled(this.canEditResources()).onChange(field.change)
      }.width('100%').padding({ left: 16, right: 16 })
    }
  }

  build() {
    Column({ space: 8 }) {
      this.editorHeading({ text: this.tr('基本信息', 'Basics') })
      Column() {
        this.resourceField({ label: this.tr('名称', 'Name'), value: this.resourceDraft.name,
          change: (value: string) => { this.resourceDraft.name = value; } })
        this.editorDivider()
        if (this.resourceDraft.creating) {
          Button({ type: ButtonType.Normal }) {
            this.editorValue({ label: this.tr('类型', 'Type'), value: this.resourceTypeLabel(this.resourceDraft.type), picker: true })
          }.width('100%').padding(0).backgroundColor(Color.Transparent)
            .enabled(this.canEditResources()).bindMenu(this.resourceTypeOptions(), { placement: Placement.BottomRight })
        } else {
          this.editorValue({ label: this.tr('类型', 'Type'), value: this.resourceTypeLabel(this.resourceDraft.type) })
        }
        this.editorDivider()
        Column() {
          this.toggleRow({ title: this.tr('启用', 'Enabled'), on: this.resourceDraft.enabled,
            change: (enabled: boolean) => { this.resourceDraft.enabled = enabled; } })
        }.width('100%').enabled(this.canEditResources())
      }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface'))
      if (this.resourceDraft.type === 'vpn' || this.resourceDraft.type === 'shadowsocks') {
        this.editorHeading({ text: this.lineType(this.resourceDraft.type) })
        Column() {
          this.resourceField({ label: this.tr('服务器', 'Server'), value: this.resourceDraft.server,
            change: (value: string) => { this.resourceDraft.server = value; } })
          this.editorDivider()
          if (this.resourceDraft.type === 'vpn') {
            this.resourceField({ label: this.tr('用户名', 'Username'), value: this.resourceDraft.username,
              change: (value: string) => { this.resourceDraft.username = value; } })
          } else {
            this.resourceField({ label: this.tr('端口', 'Port'), value: this.resourceDraft.port, type: InputType.Number,
              change: (value: string) => { this.resourceDraft.port = value; } })
            this.editorDivider()
            this.resourceField({ label: this.tr('加密方法', 'Method'), value: this.resourceDraft.method,
              change: (value: string) => { this.resourceDraft.method = value; } })
          }
          this.editorDivider()
          this.resourceField({ label: this.tr('密码', 'Password'), value: this.resourceDraft.password, type: InputType.Password,
            placeholder: this.resourceDraft.creating ? '' : this.tr('留空保留原密码', 'Leave blank to keep password'),
            change: (value: string) => { this.resourceDraft.password = value; } })
        }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface'))
      } else if (this.resourceDraft.type === 'manual') {
        this.editorHeading({ text: this.tr('域名（每行一个）', 'Domains (one per line)') })
        Column() {
          this.resourceField({ label: this.tr('域名', 'Domains'), placeholder: 'example.com', value: this.resourceDraft.domains,
            multiline: true, change: (value: string) => { this.resourceDraft.domains = value; } })
        }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface'))
        this.editorHeading({ text: this.tr('IP CIDR（每行一个）', 'IP CIDRs (one per line)') })
        Column() {
          this.resourceField({ label: 'IP CIDR', placeholder: '192.0.2.0/24', value: this.resourceDraft.cidrs,
            multiline: true, change: (value: string) => { this.resourceDraft.cidrs = value; } })
        }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface'))
      } else if (this.resourceDraft.type === 'url') {
        this.editorHeading({ text: this.tr('远程规则', 'Remote Rule') })
        Column() {
          this.resourceField({ label: 'URL', value: this.resourceDraft.url,
            change: (value: string) => { this.resourceDraft.url = value; } })
          this.editorDivider()
          Button({ type: ButtonType.Normal }) {
            this.editorValue({ label: this.tr('格式', 'Format'), value: this.ruleFormatLabel(this.resourceDraft.format), picker: true })
          }.width('100%').padding(0).backgroundColor(Color.Transparent)
            .enabled(this.canEditResources()).bindMenu(this.ruleFormatOptions(), { placement: Placement.BottomRight })
        }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface'))
        this.editorNote(this.tr('请输入 HTTPS 地址。', 'Enter an HTTPS URL.'))
      }
      if (!this.resourceDraft.creating) {
        Column() {
          this.editorAction({
            title: this.resourceGroup === 'lines' ? this.tr('删除线路', 'Delete Line') : this.tr('删除规则', 'Delete Rule'),
            active: this.canEditResources(), action: () => { this.remove(); }
          }, true)
        }.width('100%').borderRadius(22).backgroundColor($r('app.color.surface')).margin({ top: 16 })
      }
    }.width('100%').alignItems(HorizontalAlign.Start)
  }
}
