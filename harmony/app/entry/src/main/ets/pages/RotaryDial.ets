import { displaySync } from '@kit.ArkGraphics2D';
import { DialMotion } from '../DialMotion';

@Component
export struct RotaryDial {
  @Prop @Watch('reset') phase: string;
  @Prop diameter: number;
  @State rotation: number = 0;
  @State active: number = -1;
  @State arc: number = 0;
  @State pressed: boolean = false;
  private motion: DialMotion = new DialMotion();
  private clock?: displaySync.DisplaySync;
  private last: number = 0;

  private unit(): number { return this.diameter * 0.43 / 6.6; }
  private lit(): boolean { return this.phase === 'connected' || this.phase === 'attention'; }
  private tint(): ResourceColor {
    return this.phase === 'connected' ? '#259474' : this.phase === 'attention' ? '#B66C26' : $r('app.color.accent');
  }

  aboutToAppear(): void { this.reset(); }
  aboutToDisappear(): void { this.stop(); }

  private stop(): void {
    this.clock?.stop();
    this.clock?.off('frame');
    this.clock = undefined;
    this.last = 0;
  }

  private reset(): void {
    this.motion.release();
    this.pressed = false;
    this.active = -1;
    if (this.motion.rotation || this.phase === 'working') this.animateDial();
  }

  private animateDial(): void {
    if (this.clock) return;
    this.clock = displaySync.create();
    this.clock.on('frame', (frame: displaySync.IntervalInfo) => {
      const dt = this.last ? Math.min(0.05, (frame.timestamp - this.last) / 1e9) : 0;
      this.last = frame.timestamp;
      const working = this.phase === 'working';
      this.motion.advance(dt, working);
      this.rotation = this.motion.rotation;
      this.active = this.motion.active;
      if (working) this.arc = (frame.timestamp / 1e6 % 1600) * 0.225;
      else if (this.rotation === 0) this.stop();
    });
    this.clock.start();
  }

  private touch(event: TouchEvent): void {
    if (this.phase === 'working') return;
    if (event.type === TouchType.Up || event.type === TouchType.Cancel || event.touches.length !== 1) {
      this.reset();
      return;
    }
    const x = (event.touches[0].x - this.diameter / 2) / this.unit();
    const y = (event.touches[0].y - this.diameter / 2) / this.unit();
    if (event.type === TouchType.Down) {
      this.pressed = true;
      this.motion.begin(x, y);
      if (this.motion.active >= 0) this.stop();
    } else if (event.type === TouchType.Move) {
      this.motion.drag(x, y);
      this.rotation = this.motion.rotation;
      this.active = this.motion.active;
    }
  }

  @Builder
  stopBar(extra: number) {
    Row().width(2.82 * this.unit() + extra).height(1.2 * this.unit() + extra).borderRadius(this.unit())
      .backgroundColor(extra ? this.tint() : this.lit() ? Color.White : $r('app.color.dial_ink'))
      .opacity(extra ? 1 : this.lit() ? 0.94 : 0.4).rotate({ angle: 47.5 })
      .translate({ x: 3.27 * this.unit(), y: 3.57 * this.unit() })
  }

  build() {
    Stack() {
      Row().width('95.5%').height('95.5%').borderRadius(this.diameter)
        .backgroundColor(this.tint()).opacity(this.lit() ? 0.30 : this.phase === 'working' ? 0.20 : 0.047)
        .shadow({ radius: this.unit() * 0.6, color: this.tint() })
      Row().width('95.5%').height('95.5%').borderRadius(this.diameter)
        .border({ width: Math.max(2.5, this.diameter * 0.012), color: this.lit() ? this.tint() : $r('app.color.dial_ink') })
        .opacity(this.lit() ? 1 : this.phase === 'working' ? 0.20 : 0.07)
      if (this.phase === 'working') {
        Shape() {
          Path().commands('M50 3 A47 47 0 0 1 96.89 53.28').fill(Color.Transparent)
            .stroke(this.tint()).strokeWidth('1.2px').strokeLineCap(LineCapStyle.Round)
        }.width('100%').height('100%').viewPort({ width: '100px', height: '100px' }).rotate({ angle: this.arc })
      }
      Row().width('86%').height('86%').borderRadius(this.diameter)
        .backgroundColor(this.lit() ? this.tint() : $r('app.color.dial_face'))
        .shadow({ radius: this.unit() * 0.4, offsetY: this.unit() * 0.2, color: '#24000000' })
      Stack() {
        ForEach(this.motion.angles, (a: number, i: number) => {
          Row().width(this.unit() * 2.2).height(this.unit() * 2.2).borderRadius(this.unit() * 1.1)
            .backgroundColor(this.lit() ? Color.White : this.active === i ? this.tint() : $r('app.color.dial_ink'))
            .opacity(this.lit() ? this.active === i ? 0.43 : 0.94 : this.active === i ? 1 : 0.16)
            .translate({ x: this.unit() * 4.65 * Math.cos(a), y: this.unit() * 4.65 * Math.sin(a) })
        })
      }.width('100%').height('100%').rotate({ angle: this.rotation })
      if (this.lit()) { this.stopBar(5) }
      this.stopBar(0)
      Stack() {
        Shape() {
          Path().commands('M17.42 5.07 A8.8 8.8 0 1 1 6.58 5.07 M12 2 V11').fill(Color.Transparent)
            .stroke(this.lit() ? Color.White : this.tint()).strokeWidth('2.2px').strokeLineCap(LineCapStyle.Round)
        }.width(this.unit() * 2.4).height(this.unit() * 2.4).viewPort({ width: '24px', height: '24px' })
      }.width(this.unit() * 4.8).height(this.unit() * 4.8).borderRadius(this.diameter)
        .backgroundColor(this.lit() ? '#33FFFFFF' : $r('app.color.dial_face'))
        .border({ width: 1, color: this.lit() ? '#61FFFFFF' : $r('app.color.hairline') })
        .shadow({ radius: this.unit() * 0.28, offsetY: this.unit() * 0.14, color: '#23000000' })
    }.width(this.diameter).height(this.diameter)
      .scale({ x: this.pressed ? 0.955 : 1, y: this.pressed ? 0.955 : 1 })
      .animation({ duration: 220, curve: Curve.EaseOut })
      .onTouch((e: TouchEvent) => this.touch(e))
      .priorityGesture(PanGesture({ distance: 6 }).onActionStart(() => { this.pressed = false; }))
  }
}
