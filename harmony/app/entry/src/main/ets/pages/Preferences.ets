import { Option, enabled, setOption } from '../ConnectionSettings';
import { SpeedMode, saveMode, writeSetting } from '../DisplaySettings';

@Component
export struct Preferences {
  @Consume lang: string;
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
      this.toggle(this.tr('启动时自动连接', 'Connect at launch'), Option.OnOpen, this.onOpen)
      this.toggle(this.tr('掉线后自动重连', 'Reconnect after a drop'), Option.OnDrop, this.reconnectDrop)
      this.toggle(this.tr('换网络后自动连回', 'Reconnect on network change'), Option.OnNetwork, this.onNetwork)
      Divider()
      Row() {
        Text(this.tr('实时速率', 'Live speed')).layoutWeight(1).fontColor($r('app.color.ink'))
        Select([{ value: 'B/s' }, { value: 'bit/s' }, { value: this.tr('隐藏', 'Hidden') }])
          .value(this.speedLabel()).onSelect((index: number) => this.save(() => {
            const mode = [SpeedMode.Bytes, SpeedMode.Bits, SpeedMode.Hidden][index];
            saveMode(this.dir, mode);
            this.mode = mode;
          }))
      }.width('100%').constraintSize({ minHeight: 48 })
      Row() {
        Text(this.tr('语言', 'Language')).layoutWeight(1).fontColor($r('app.color.ink'))
        Select([{ value: '简体中文' }, { value: 'English' }]).value(this.tr('简体中文', 'English'))
          .onSelect((index: number) => this.save(() => {
            const language = index === 0 ? 'zh' : 'en';
            writeSetting(this.dir + '/pref-language', language);
            this.lang = language;
          }))
      }.width('100%').constraintSize({ minHeight: 48 })
    }.width('100%').padding({ left: 16, right: 16, top: 6, bottom: 6 })
      .backgroundColor($r('app.color.surface')).borderRadius(20)
  }
}
