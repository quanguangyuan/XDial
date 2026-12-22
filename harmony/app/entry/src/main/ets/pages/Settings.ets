import { systemShare } from '@kit.ShareKit';
import { Preferences } from './Preferences';
import { SpeedMode, writeSetting } from '../DisplaySettings';
import { initializeSeed } from '../Seed';
import { ENTERPRISE } from '../PackageMode';
import { localize } from '../Language';
import { dataUseIntro, dataUseSections, NoticeSection } from '../DataUse';
import { Accounts, AccountEditor } from './Accounts';
import { picker } from '@kit.CoreFileKit';
import { bundleManager, common } from '@kit.AbilityKit';
import { Account, Catalog } from '../Catalog';
import { exportProfile, importProfile } from '../Profile';
import { diagnosticReport, ViewState } from '../SessionHost';

class RowArgs {
  title: string = '';
  active: boolean = true;
  action: () => void = () => {};
  glyph?: string;
  icon?: Resource;
  hideChevron?: boolean;
}
class NoteArgs { text: string = ''; }

export enum Pane {
  Diagnostics = '诊断信息',
  Home = '首页',
  Account = 'VPN 账号',
  General = '设置',
  Privacy = '数据使用说明'
}

@Component
export struct Settings {
  private local(value: string): string { return localize(value, this.lang); }
  @Consume lang: string;
  @Prop shortSettings: boolean;
  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }

  private openSettingsGroup(group: string): void {
    if (this.busy) return;
    this.notice = '';
    if (group === 'lines') this.resources = true;
    else if (group === 'diagnostics') this.pane = Pane.Diagnostics;
    else this.pane = Pane.General;
  }

  private isSettingsGroupSelected(group: string): boolean {
    return (group === 'general' && this.pane === Pane.General) ||
      (group === 'diagnostics' && this.pane === Pane.Diagnostics) ||
      (group === 'lines' && this.resources);
  }

  @Prop account: Account;
  openAccount: (item: Account) => void = () => {};
  back: () => void = () => {};
  @Link resources: boolean;
  @Link mode: SpeedMode;
  @Link pane: Pane;
  @Link busy: boolean;
  @Link notice: string;
  @Prop session: ViewState;
  @Prop saved: Catalog;
  @Prop wide: boolean;
  reload: () => Promise<void> = async () => {};
  private dir: string = '';
  @State version: string = '';

  aboutToAppear(): void {
    this.dir = this.getUIContext().getHostContext()!.filesDir;
    this.version = bundleManager.getBundleInfoForSelfSync(bundleManager.BundleFlag.GET_BUNDLE_INFO_DEFAULT).versionName;
  }

  private async importFile(): Promise<void> {
    if (this.busy || !this.session.canStart) return;
    this.busy = true;
    this.notice = '';
    try {
      const files = await new picker.DocumentViewPicker(this.getUIContext().getHostContext()!).select({ maxSelectNumber: 1 });
      if (!files.length || !this.session.canStart) return;
      await importProfile(this.dir, files[0]);
      this.notice = this.tr('已加密保存配置', 'Configuration saved securely');
      await this.reload();
    } catch {
      this.notice = this.tr('导入失败，请检查配置和文件大小（最多 64 KiB）', 'Import failed. Check the configuration and file size (64 KiB maximum).');
    } finally {
      this.busy = false;
    }
  }

  private replace(): void {
    if (!this.saved.scenarios.length) {
      this.importFile();
      return;
    }
    this.getUIContext().showAlertDialog({
      title: this.tr('替换当前配置？', 'Replace configuration?'),
      message: this.tr('新配置通过校验后会替换本机配置及已保存的账号。', 'A valid configuration replaces local settings and saved accounts.'),
      primaryButton: { value: this.tr('取消', 'Cancel'), action: () => {} },
      secondaryButton: { value: this.tr('选择文件', 'Choose file'), action: () => this.importFile() }
    });
  }

  private async exportFile(): Promise<void> {
    if (this.busy) return;
    this.busy = true;
    this.notice = '';
    try {
      const pickerView = new picker.DocumentViewPicker(this.getUIContext().getHostContext()!);
      const files = await pickerView.save({ newFileNames: ['XDial.json'] });
      if (!files.length) return;
      await exportProfile(this.dir, files[0]);
      this.notice = this.tr('已导出配置', 'Configuration exported');
    } catch {
      this.notice = this.tr('无法导出配置', 'Could not export configuration');
    } finally {
      this.busy = false;
    }
  }

  private async reset(): Promise<void> {
    if (this.busy || !this.session.canStart) return;
    this.busy = true;
    this.notice = '';
    try {
      await initializeSeed(this.getUIContext().getHostContext() as common.UIAbilityContext, true);
      await this.reload();
    } catch {
      this.notice = this.tr('恢复失败，请重试', 'Could not reset. Try again.');
    } finally {
      this.busy = false;
    }
  }

  private confirmReset(): void {
    this.getUIContext().showAlertDialog({
      title: this.tr('恢复默认配置？', 'Reset configuration?'),
      message: ENTERPRISE ? this.tr('清除已保存的账号和修改，恢复公司预置。', 'Remove saved accounts and edits and restore the company preset.') :
        this.tr('删除本机配置及已保存的账号，保留偏好设置。', 'Delete the configuration and accounts. Keep preferences.'),
      primaryButton: { value: this.tr('取消', 'Cancel'), action: () => {} },
      secondaryButton: { value: this.tr('恢复', 'Reset'), action: () => this.reset() }
    });
  }

  private async shareReport(): Promise<void> {
    try {
      const ctx = this.getUIContext().getHostContext() as common.UIAbilityContext;
      const data = new systemShare.SharedData({ utd: 'general.plain-text',
        content: diagnosticReport(this.session, this.lang), title: this.tr('XDial 诊断', 'XDial diagnostics') });
      await new systemShare.ShareController(data).show(ctx, {});
    } catch {
      this.notice = '无法打开分享面板';
    }
  }

  private setLanguage(language: string): void {
    try {
      writeSetting(this.dir + '/pref-language', language);
      this.lang = language;
      this.notice = '';
    } catch {
      this.notice = '保存失败，已保留原设置';
    }
  }

  private async privacy(): Promise<void> {
    try {
      const ctx = this.getUIContext().getHostContext() as common.UIAbilityContext;
      await ctx.openLink('https://xindong.github.io/XDial/privacy/');
    } catch {
      this.notice = '无法打开隐私政策';
    }
  }

  @Builder
  settingsRow(args: RowArgs) {
    Row({ space: 8 }) {
      if (args.icon) {
        this.settingsIcon(args.icon, $r('app.color.accent'))
      } else if (args.glyph) {
        this.settingsGlyph(args.glyph)
      }
      Text(args.title).fontColor($r('app.color.ink')).layoutWeight(1)
      if (!args.hideChevron) {
        Text('›').fontSize(20).fontColor($r('app.color.ink_secondary')).accessibilityLevel('no')
      }
    }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16, top: 8, bottom: 8 })
      .backgroundColor($r('app.color.surface')).borderRadius(12).enabled(args.active).opacity(args.active ? 1 : 0.5)
      .accessibilityGroup(true).accessibilityText(args.title).onClick(args.action)
  }

  @Builder
  settingsGlyph(glyph: string) {
    Text(glyph).width(28).textAlign(TextAlign.Center).fontSize(20)
      .fontColor($r('app.color.accent')).accessibilityLevel('no')
  }

  @Builder
  settingsIcon(icon: Resource, tint: Resource) {
    Row() {
      SymbolGlyph(icon).fontSize(20).fontColor([tint]).accessibilityLevel('no')
    }.width(28).justifyContent(FlexAlign.Center)
  }

  @Builder
  settingsHeading(args: NoteArgs) {
    Text(args.text).fontSize(this.wide ? 16 : 14)
      .fontWeight(this.wide ? FontWeight.Bold : FontWeight.Medium)
      .fontColor(this.wide ? $r('app.color.ink') : $r('app.color.ink_secondary'))
      .padding({ left: this.wide ? 0 : 12 })
  }

  @Builder
  settingsDivider() {
    Divider().margin({ left: this.wide ? 0 : 16, right: this.wide ? 0 : 16 })
  }

  @Builder
  footnote(args: NoteArgs) {
    Text(args.text).fontSize(13).fontColor($r('app.color.ink_secondary')).padding({ left: 4, right: 4 })
  }

  @Builder
  settingsContent() {
    Column({ space: 18 }) {
      if (this.saved.accounts.length) {
        Accounts({ items: this.saved.accounts, compact: true, blocked: this.busy, open: this.openAccount })
      }
      Column({ space: 8 }) {
        this.settingsHeading({ text: this.tr('连接', 'Connection') })
        Preferences({ mode: $mode, notice: $notice, status: this.local(this.session.title), wide: this.wide })
        this.footnote({ text: this.tr('打开 XDial 时连接一次。手动断开后，切到后台再回来不会重新连接。',
          'Connect once at launch. Returning after a manual disconnect will not reconnect.') })
      }.width('100%').alignItems(HorizontalAlign.Start)
      Column({ space: 8 }) {
        this.settingsHeading({ text: this.tr('高级', 'Advanced') })
        Column() {
          if (this.saved.scenarios.length) {
            if (!this.wide) {
              this.settingsRow({ title: this.tr('线路与规则', 'Lines & Rules'), icon: $r('sys.symbol.slider_horizontal_2'),
                active: !this.busy, action: () => this.openSettingsGroup('lines') })
              this.settingsDivider()
            }
            this.settingsRow({ title: this.tr('导出配置', 'Export Configuration'), glyph: this.wide ? undefined : '⇧',
              hideChevron: !this.wide, active: !this.busy, action: () => this.exportFile() })
            this.settingsDivider()
          }
          this.settingsRow({ title: this.tr('导入配置', 'Import Configuration'), glyph: this.wide ? undefined : '⇩',
            hideChevron: !this.wide, active: !this.busy && this.session.canStart, action: () => this.replace() })
        }.backgroundColor($r('app.color.surface')).borderRadius(this.wide ? 16 : 22)
        if (this.saved.scenarios.length) {
          this.footnote({ text: this.tr('导出保留服务器地址和规则内容，移除凭据、Wi-Fi 名称和规则来源。部分线路或规则需重新配置。',
            'Exports include server addresses and rules, but omit credentials, Wi-Fi names and rule URLs. Some routes may need reconfiguration.') })
        }
        if (!this.session.canStart) {
          this.footnote({ text: this.tr('断开连接后可导入配置和离线规则。', 'Disconnect to import configurations or offline rules.') })
        }
      }.alignItems(HorizontalAlign.Start).width('100%')
      Column({ space: 8 }) {
        this.settingsHeading({ text: this.tr('帮助', 'Help') })
        Column() {
          if (!this.wide) {
            this.settingsRow({ title: this.tr('诊断信息', 'Diagnostics'), icon: $r('sys.symbol.stethoscope'), active: !this.busy,
              action: () => this.openSettingsGroup('diagnostics') })
            this.settingsDivider()
          }
          this.settingsRow({ title: this.tr('数据使用说明', 'How XDial Uses Data'), glyph: this.wide ? undefined : '☞',
            hideChevron: !this.wide, active: true, action: () => { this.pane = Pane.Privacy; } })
          this.settingsDivider()
          if (!this.wide) {
            this.settingsRow({ title: this.tr('隐私政策', 'Privacy Policy'), glyph: '▤', hideChevron: true, active: true,
              action: () => { this.privacy(); } })
            this.settingsDivider()
          }
          Row({ space: 8 }) {
            if (!this.wide) { this.settingsGlyph('◎') }
            Text(this.tr('语言', 'Language')).fontColor($r('app.color.ink')).layoutWeight(1)
            Text(this.tr('简体中文', 'English')).fontColor($r('app.color.ink_secondary'))
            Text('›').fontSize(20).fontColor($r('app.color.ink_secondary'))
          }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16 })
            .accessibilityGroup(true).accessibilityText(this.tr('语言', 'Language'))
            .bindMenu([
              { value: '简体中文', action: () => this.setLanguage('zh') } as MenuElement,
              { value: 'English', action: () => this.setLanguage('en') } as MenuElement
            ])
          this.settingsDivider()
          Row({ space: 8 }) {
            if (!this.wide) { this.settingsGlyph('ⓘ') }
            Text(this.tr('版本', 'Version')).fontColor($r('app.color.ink')).layoutWeight(1)
            Text(this.version).fontColor($r('app.color.ink_secondary'))
          }.width('100%').constraintSize({ minHeight: 48 }).padding({ left: 16, right: 16, top: 8, bottom: 8 })
        }.backgroundColor($r('app.color.surface')).borderRadius(this.wide ? 16 : 22)
      }.alignItems(HorizontalAlign.Start).width('100%')
      if (this.saved.scenarios.length) {
        Button({ type: ButtonType.Normal }) {
          Row({ space: 8 }) {
            Text('↶').width(28).fontSize(20).fontColor($r('app.color.danger'))
            Text(this.tr('恢复默认配置', 'Restore Default Configuration')).layoutWeight(1).fontColor($r('app.color.danger'))
          }.width('100%')
        }.width('100%').constraintSize({ minHeight: 48 }).backgroundColor($r('app.color.surface')).borderRadius(22)
          .enabled(!this.busy && this.session.canStart).onClick(() => this.confirmReset())
      }
    }.width('100%').alignItems(HorizontalAlign.Start)
  }

  @Builder
  detail() {
    Scroll() {
      Column({ space: 14 }) {
        if (this.notice && !this.resources) {
          Text(this.local(this.notice)).fontSize(15).fontColor($r('app.color.warning'))
        }
        if (this.pane === Pane.General) {
          this.settingsContent()
        } else if (this.pane === Pane.Diagnostics) {
          Column({ space: 18 }) {
            Text(diagnosticReport(this.session, this.lang)).fontColor($r('app.color.ink')).lineHeight(26)
          }.width('100%').alignItems(HorizontalAlign.Start).padding(20).backgroundColor($r('app.color.surface')).borderRadius(20)
        } else if (this.pane === Pane.Account) {
          AccountEditor({ version: this.saved.version, item: this.account, idle: this.session.canStart, busy: $busy, done: async () => {
            await this.reload();
            this.back();
          } })
        } else {
          Column({ space: 20 }) {
            Text(dataUseIntro(this.lang === 'en')).fontColor($r('app.color.ink'))
            ForEach(dataUseSections(this.lang === 'en'), (section: NoticeSection) => {
              Column({ space: 8 }) {
                Text(section.title).fontWeight(FontWeight.Bold)
                ForEach(section.points, (point: string) => {
                  Text(point).fontSize(14).fontColor($r('app.color.ink_secondary'))
                }, (point: string) => point)
              }.alignItems(HorizontalAlign.Start).width('100%')
            }, (section: NoticeSection) => section.title)
          }.alignItems(HorizontalAlign.Start).width('100%').padding(20).backgroundColor($r('app.color.surface')).borderRadius(22)
        }
      }.width('100%').constraintSize({ maxWidth: 620 })
      .padding({ left: this.wide ? 20 : 16, right: this.wide ? 20 : 16, top: 16, bottom: 28 })
    }.width('100%').height('100%').align(Alignment.Top)
  }

  @Builder
  header() {
    Row() {
      if (this.pane === Pane.Account) {
        Text(this.tr('VPN 账号', 'VPN Account')).fontSize(18).fontWeight(FontWeight.Bold).layoutWeight(1).fontColor($r('app.color.ink'))
        Button(this.tr('取消', 'Cancel')).height(44).backgroundColor($r('app.color.surface')).fontColor($r('app.color.accent'))
          .enabled(!this.busy).onClick(this.back)
      } else {
        if (this.pane === Pane.General) {
          Blank().width(84).height(44)
        } else {
          Button({ type: ButtonType.Normal }) {
            Row({ space: 4 }) {
              SymbolGlyph($r('sys.symbol.chevron_left')).fontSize(16).fontColor([$r('app.color.accent')])
              Text(this.tr('设置', 'Settings')).fontSize(15).fontColor($r('app.color.accent'))
            }
          }.width(84).height(44).padding(0).backgroundColor(Color.Transparent).enabled(!this.busy).onClick(this.back)
        }
        Text(this.local(this.pane)).fontWeight(FontWeight.Bold)
          .fontSize(18).fontColor($r('app.color.ink')).textAlign(TextAlign.Center).layoutWeight(1)
        if (this.pane === Pane.Diagnostics) {
          Row() {
            Button({ type: ButtonType.Circle }) {
              Shape() {
                Path().commands('M8 8H5v13h14V8h-3 M12 15V3 M7.5 7.5 12 3l4.5 4.5')
                  .fill(Color.Transparent).stroke($r('app.color.accent')).strokeWidth('1.6px')
                  .strokeLineCap(LineCapStyle.Round).strokeLineJoin(LineJoinStyle.Round)
              }.width(23).height(23).viewPort({ width: '24px', height: '24px' }).accessibilityLevel('no')
            }.width(44).height(44).backgroundColor(Color.Transparent)
              .accessibilityText(this.tr('分享诊断', 'Share diagnostics')).onClick(() => { this.shareReport(); })
          }.width(84).justifyContent(FlexAlign.End)
        } else { Blank().width(84) }
      }
    }.width('100%').padding({ left: 16, right: 16, top: 8 })
  }

  @Builder
  settingsCategory(group: string, glyph: string, zh: string, en: string) {
    Button({ type: ButtonType.Normal }) {
      Row({ space: 12 }) {
        if (group === 'lines') {
          this.settingsIcon($r('sys.symbol.slider_horizontal_2'),
            this.isSettingsGroupSelected(group) ? $r('app.color.surface') : $r('app.color.accent'))
        } else {
          Text(glyph).width(24).textAlign(TextAlign.Center).fontSize(20).accessibilityLevel('no')
        }
        Text(this.tr(zh, en)).layoutWeight(1).fontSize(16)
        if (!this.wide) {
          Text('›').fontSize(20).fontColor($r('app.color.ink_secondary')).accessibilityLevel('no')
        }
      }.width('100%').constraintSize({ minHeight: this.wide && this.shortSettings ? 40 : 48 }).padding({ left: 12, right: 12 })
        .foregroundColor(this.isSettingsGroupSelected(group) ? $r('app.color.surface') : $r('app.color.ink'))
    }.width('100%').padding(0).borderRadius(8)
      .backgroundColor(this.isSettingsGroupSelected(group) ? $r('app.color.accent') : Color.Transparent)
      .accessibilityText(this.tr(zh, en))
      .accessibilityDescription(this.isSettingsGroupSelected(group) ? this.tr('已选择', 'Selected') : '')
      .enabled(!this.busy).onClick(() => { this.openSettingsGroup(group); })
  }
  @Builder
  settingsGroups() {
    Column({ space: this.wide ? 2 : 8 }) {
      if (!this.wide || !this.shortSettings) {
        Text(this.tr('设置', 'Settings')).fontSize(15).fontColor($r('app.color.ink_secondary'))
          .padding({ left: 12, bottom: 4 })
      }
      Column({ space: this.wide ? 2 : 0 }) {
        this.settingsCategory('general', '⚙', '通用', 'General')
        this.settingsCategory('diagnostics', 'ⓘ', '诊断信息', 'Diagnostics')
      }.width('100%').borderRadius(16)
        .backgroundColor(this.wide ? Color.Transparent : $r('app.color.surface'))
      if (this.saved.scenarios.length) {
        this.settingsCategory('lines', '☷', '线路与规则', 'Lines & Rules')
      }
    }.width('100%').alignItems(HorizontalAlign.Start)
      .padding(this.wide ? (this.shortSettings ? 8 : 14) : 20)
  }


  build() {
    Row() {
      if (this.wide && this.pane !== Pane.Account) {
        Scroll() { this.settingsGroups() }
          .width('25%').constraintSize({ minWidth: 156, maxWidth: 235 }).height('100%')
          .align(Alignment.Top).backgroundColor($r('app.color.surface_muted'))
        Divider().vertical(true).color($r('app.color.hairline')).height('100%')
      }
      Column() {
        this.header()
        ForEach([this.pane], (pane: Pane) => {
          Column() { this.detail() }.width('100%').layoutWeight(1)
        }, (pane: Pane) => pane)
      }.layoutWeight(1).height('100%')
    }.width('100%').height('100%').alignItems(VerticalAlign.Top)
  }
}
