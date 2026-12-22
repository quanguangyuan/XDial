import { Option, enabled, setOption } from '../ConnectionSettings';
import { SpeedMode, saveMode } from '../DisplaySettings';

@Component
export struct Preferences {
  @Consume lang: string;
  @Prop status: string;
  @Prop wide: boolean;
  @Link mode: SpeedMode;
  @Link notice: string;
  @State onOpen: boolean = false;
  @State reconnectDrop: boolean = true;
  @State onNetwork: boolean = true;
  private dir: string = '';

  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }

  aboutToAppear(): void {
    this.dir = this.getUIContext().getHostContext()!.filesDir;
    this.read();
  }

  private read(): void {
    this.onOpen = enabled(this.dir, Option.OnOpen);
    this.reconnectDrop = enabled(this.dir, Option.OnDrop);
    this.onNetwork = enabled(this.dir, Option.OnNetwork);
  }

  private save(change: () => void): void {
    try {
      change();
      this.notice = '';
    } catch {
      this.notice = '保存失败，已保留原设置';
    }
    this.read();
  }

  @Builder
  toggle(label: string, option: Option, on: boolean) {
    Row({ space: 8 }) {
      Text(label).fontColor($r('app.color.ink')).layoutWeight(1)
      Toggle({ type: ToggleType.Switch, isOn: on }).selectedColor($r('app.color.accent')).accessibilityText(label)
        .onChange(value => this.save(() => setOption(this.dir, option, value)))
    }.width('100%').constraintSize({ minHeight: 48 })
  }

  private speedLabel(): string {
    if (this.mode === SpeedMode.Hidden) return this.tr('隐藏', 'Hidden');
    return this.mode === SpeedMode.Bytes ? 'B/s' : 'bit/s';
  }

  build() {
    Column() {
      this.toggle(this.tr('打开 XDial 后自动连接', 'Connect when XDial opens'), Option.OnOpen, this.onOpen)
      Divider()
      this.toggle(this.tr('掉线后自动重连', 'Reconnect after a drop'), Option.OnDrop, this.reconnectDrop)
      Divider()
      this.toggle(this.tr('换网络后自动连回', 'Reconnect on network change'), Option.OnNetwork, this.onNetwork)
      Divider()
      Row() {
        Text(this.tr('实时速率', 'Live speed')).layoutWeight(1).fontColor($r('app.color.ink'))
        Text(this.speedLabel()).fontColor($r('app.color.ink_secondary'))
        SymbolGlyph($r('sys.symbol.chevron_down')).fontSize(12).fontColor([$r('app.color.ink_secondary')])
      }.width('100%').constraintSize({ minHeight: 48 }).accessibilityGroup(true)
        .bindMenu([SpeedMode.Bytes, SpeedMode.Bits, SpeedMode.Hidden].map((mode: SpeedMode): MenuElement => ({
          value: mode === SpeedMode.Hidden ? this.tr('隐藏', 'Hidden') : mode === SpeedMode.Bytes ? 'B/s' : 'bit/s',
          action: () => this.save(() => { saveMode(this.dir, mode); this.mode = mode; })
        })), { placement: Placement.BottomRight })
      if (!this.wide) {
        Divider()
        Row({ space: 8 }) {
          Text(this.tr('当前状态', 'Current status')).layoutWeight(1).fontColor($r('app.color.ink'))
          Text(this.status).fontColor($r('app.color.ink_secondary'))
        }.width('100%').constraintSize({ minHeight: 48 })
      }
    }.width('100%').padding({ left: 16, right: 16 }).backgroundColor($r('app.color.surface')).borderRadius(this.wide ? 16 : 22)
  }
}
