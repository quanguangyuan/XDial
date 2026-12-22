import { takeColdLaunch } from '../ConnectionSettings';
import { Intent } from '../Session';
import { common } from '@kit.AbilityKit';
import { initializeSeed } from '../Seed';
import { readLanguage } from '../Language';
import { splitHome } from '../HomeLayout';
import { SpeedMode, readMode } from '../DisplaySettings';
import { Account, Catalog, catalog } from '../Catalog';
import { hasProfile, saveSelection } from '../Profile';
import { SessionHost, ViewState } from '../SessionHost';
import { Monitor, Network } from '../Network';
import { Home } from './Home';
import { AccountEditor } from './Accounts';
import { Scenes } from './Scenes';
import { DiagnosticSheet } from './DiagnosticSheet';
import { SessionHistory, EgressResult } from '../Diagnostics';
import { Settings, Pane, SettingsSheet } from './Settings';

@Entry
@Component
struct Index {
  @Provide lang: string = 'zh';
  @State saved: Catalog = new Catalog();
  @State busy: boolean = false;
  @State notice: string = '';
  @State mode: SpeedMode = SpeedMode.Bytes;
  @State sheetVisible: boolean = false;
  @State sheet: SettingsSheet = SettingsSheet.Resources;
  @State egress: EgressResult = new EgressResult();
  private history: SessionHistory = new SessionHistory();
  @State editing: boolean = false;
  @State pane: Pane = Pane.Home;
  @State widthVp: number = 390;
  @State heightVp: number = 800;
  @State account: Account = new Account();
  private autoStart: boolean = false;
  private accountVersion: Uint8Array = new Uint8Array(0);
  @State net: Network = new Network();
  @State error: string = '';
  @State session: ViewState = new ViewState();
  private monitor: Monitor = new Monitor();
  private host?: SessionHost;
  private dir: string = '';
  private visible: boolean = false;
  private revision: number = 0;
  private foreground: number = 0;

  private openAccount(item: Account): void {
    this.autoStart = false;
    this.accountVersion = this.saved.version;
    this.account = item;
    this.sheet = SettingsSheet.Account;
    this.sheetVisible = true;
  }

  private back(): void {
    this.notice = '';
    if (this.sheetVisible) {
      if (this.editing) this.editing = false;
      else this.sheetVisible = false;
      return;
    }
    this.pane = this.pane === Pane.General ? Pane.Home : Pane.General;
  }

  private required(): Account {
    const i = this.saved.scenarios.findIndex(s => s.id === this.saved.selected);
    const id = this.saved.cards[i]?.account;
    return this.saved.accounts.find(a => a.id === id) || new Account();
  }

  onPageShow(): void {
    this.visible = true;
    this.host?.show();
  }

  onPageHide(): void {
    this.autoStart = false;
    this.visible = false;
    ++this.foreground;
    this.host?.hide();
  }

  onBackPress(): boolean {
    if (this.pane === Pane.Home && !this.sheetVisible) return false;
    if (!this.busy) this.back();
    return true;
  }

  private async refresh(): Promise<void> {
    const revision = ++this.revision;
    this.busy = true;
    try {
      const data = hasProfile(this.dir) ? await catalog(this.dir) : new Catalog();
      if (revision === this.revision) this.saved = data;
    } catch {
      if (revision !== this.revision) return;
      this.saved = new Catalog();
      this.notice = '无法读取配置，请重新导入';
    } finally {
      if (revision === this.revision) {
        this.busy = false;
        this.tryLaunch();
      }
    }
  }

  aboutToAppear(): void {
    const ctx = this.getUIContext().getHostContext()!;
    this.dir = ctx.filesDir;
    const intent = new Intent(this.dir);
    try {
      this.autoStart = takeColdLaunch(this.dir) && !intent.current() && !intent.stopping();
    } catch {
      this.autoStart = false;
    }
    this.lang = readLanguage(this.dir);
    try {
      this.mode = readMode(this.dir);
    } catch {
      this.notice = this.lang === 'en' ? 'Using the default speed unit' : '无法读取偏好，已使用默认速率单位';
    }
    this.host = new SessionHost(this.dir, ctx.applicationInfo.name, state => {
      const stopped = state.canStart && !this.session.canStart;
      this.history.observe(state.title, Date.now());
      this.session = state;
      if (stopped && !this.busy) this.refresh();
      this.tryLaunch();
    });
    this.host.onProbe = (result: EgressResult) => { this.egress = result; };
    this.busy = true;
    const revision = ++this.revision;
    initializeSeed(ctx as common.UIAbilityContext).catch(() => {
      this.notice = this.lang === 'en' ? 'Could not load the company preset' : '企业预置初始化失败';
    }).finally(() => {
      if (revision === this.revision) this.refresh();
    });
    this.host.open();
    this.monitor.start((_event, net) => {
      this.net = net;
      this.error = '';
      this.tryLaunch();
    }, () => { this.error = '无法读取网络状态'; });
  }

  aboutToDisappear(): void {
    ++this.revision;
    this.autoStart = false;
    this.visible = false;
    this.host?.close();
    this.monitor.stop();
  }

  private tryLaunch(): void {
    if (!this.autoStart || !this.visible || !this.session.canStart || this.busy || this.net.index <= 0) return;
    this.autoStart = false;
    if (this.pane === Pane.Home && !this.notice && this.canDial()) this.dial();
  }

  private canDial(): boolean {
    const account = this.required();
    return this.session.canStop || (this.session.canStart && this.saved.scenarios.length > 0 &&
      !this.busy && (!account.id || !!account.user) && !this.error && this.net.index > 0);
  }

  private dial(): void {
    this.autoStart = false;
    if (!this.canDial()) return;
    this.notice = '';
    if (this.session.canStop) this.host?.stop();
    else this.host?.start();
  }

  private reconnect(index: number, ticket: string): void {
    const target = this.saved.scenarios[index - 1]?.id;
    if (!target || this.busy || !this.visible) return;
    const foreground = this.foreground;
    this.host?.reconnect(index, ticket, () => this.resumeScenario(index, target, foreground));
  }

  // Called only after the old VPN process is gone. Do not redial on a late
  // file write, a failed save or a background/foreground round trip.
  private async resumeScenario(index: number, target: string, foreground: number): Promise<void> {
    const revision = ++this.revision;
    const current = (): boolean => this.visible && this.session.canStart &&
      this.foreground === foreground && this.revision === revision;
    this.busy = true;
    try {
      await saveSelection(this.dir, this.saved.version, index, current);
      const stored = await catalog(this.dir);
      if (revision === this.revision) this.saved = stored;
      if (!current() || stored.selected !== target) return;
      this.busy = false;
      if (this.canDial()) this.dial();
    } catch {
      this.notice = '场景保存失败，请重试';
    } finally {
      if (revision === this.revision) this.busy = false;
    }
  }

  private async choose(index: number): Promise<void> {
    this.autoStart = false;
    if (this.busy || this.session.switching || index < 1 || index > this.saved.scenarios.length) return;
    this.notice = '';
    if (this.session.connected) {
      const id = this.saved.cards[index - 1]?.account;
      if (id && !this.saved.accounts.find(item => item.id === id)?.user) {
        this.notice = this.lang === 'en' ? 'Disconnect and set up the VPN account first.' : '请先断开连接并设置该场景的 VPN 账号';
        return;
      }
      this.host?.select(index);
      return;
    }
    if (!this.session.canStart || this.saved.scenarios[index - 1].id === this.saved.selected) return;
    this.busy = true;
    try {
      const revision = this.revision;
      await saveSelection(this.dir, this.saved.version, index, () => this.session.canStart && revision === this.revision);
      await this.refresh();
    } catch {
      this.notice = '场景保存失败，请重试';
    } finally {
      this.busy = false;
    }
  }

  private hint(): string {
    if (this.error) return this.error;
    if (this.net.index <= 0) return '暂无默认网络';
    if (this.session.canStart && !this.saved.scenarios.length && !this.busy) return this.lang === 'en' ? 'Import a configuration first' : '请先导入配置';
    if (this.session.canStart && this.required().id && !this.required().user) return '请先设置 VPN 账号';
    if (this.session.canStart) return '轻点拨盘连接';
    return this.session.canStop ? '轻点拨盘取消' : '';
  }

  @Builder
  settingsSheet() {
    if (this.sheet === SettingsSheet.Account) {
      AccountEditor({ item: this.account, version: this.accountVersion, idle: this.session.canStart,
        busy: $busy, cancel: () => this.back(), done: async () => {
          await this.refresh();
          this.sheetVisible = false;
        } })
    } else if (this.sheet === SettingsSheet.Diagnostics) {
      DiagnosticSheet({ session: this.session, saved: this.saved, history: this.history,
        egress: this.egress, probe: () => this.host?.probeEgress(), back: () => this.back() })
    } else if (this.sheet === SettingsSheet.Resources) {
      Scenes({ editing: $editing, back: () => this.back(), choose: (index: number) => this.choose(index),
        idle: this.session.canStart, selected: this.session.scenarios.selected, saved: this.saved,
        busy: $busy, notice: $notice, reload: () => this.refresh() })
    }
  }

  private dismissSheet(action: DismissSheetAction): void {
    if (this.busy) return;
    this.notice = '';
    if (action.reason === DismissReason.PRESS_BACK && this.editing) {
      this.editing = false;
      return;
    }
    this.editing = false;
    this.sheetVisible = false;
    action.dismiss();
  }

  build() {
    Column() {
      if (this.pane === Pane.Home) {
        Home({ session: this.session, saved: this.saved, wide: splitHome(this.widthVp, this.heightVp),
          widthVp: this.widthVp, heightVp: this.heightVp,
          account: (item: Account) => this.openAccount(item), required: this.required(), mode: this.mode, hint: this.hint(),
          enabledDial: this.canDial(), busy: this.busy, message: this.notice, dial: () => this.dial(),
          reconnect: (index: number, ticket: string) => this.reconnect(index, ticket),
          select: (index: number) => this.choose(index), settings: () => {
            this.autoStart = false;
            this.pane = Pane.General;
          } })
      } else {
        Settings({ sheet: this.sheetVisible ? this.sheet : SettingsSheet.None,
          openSheet: (sheet: SettingsSheet) => {
            this.sheet = sheet;
            this.sheetVisible = true;
          }, mode: $mode, pane: $pane, busy: $busy, notice: $notice,
          saved: this.saved, session: this.session, wide: this.widthVp >= 700, shortSettings: this.heightVp < 430,
          openAccount: (item: Account) => this.openAccount(item), back: () => this.back(),
          reload: () => this.refresh() })
      }
    }.width('100%').height('100%').backgroundColor($r('app.color.canvas'))
    .onAreaChange((_, area) => { this.widthVp = Number(area.width); this.heightVp = Number(area.height); })
      .bindSheet(this.sheetVisible, this.settingsSheet(), {
        height: '96%',
        preferType: SheetType.BOTTOM,
        backgroundColor: $r('app.color.canvas'),
        maskColor: '#66000000',
        showClose: false,
        dragBar: false,
        onWillDismiss: (action: DismissSheetAction) => { this.dismissSheet(action); }
      })
  }
}
