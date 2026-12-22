// Android DialView uses a disc radius of 6.6 units and clockwise screen angles.
const DEG = 180 / Math.PI;
const FIRST = 47.5 + Math.asin(2.89 / 4.65) * DEG;
const STEP = 2 * Math.asin(3.39 / 9.3) * DEG;
const STOP = 47.5 - Math.asin(1.82 / 4.65) * DEG;
const SEQUENCE = [1, 0, 3, 2, 0, 4];

export class DialMotion {
  angles: number[] = [5, 4, 3, 2, 1, 0].map((n: number) => (FIRST + n * STEP) / DEG);
  rotation: number = 0;
  active: number = -1;
  private last: number = 0;
  private sequence: number = 0;
  private elapsed: number = 0;

  private limit(): number {
    return (STOP - this.angles[this.active] * DEG + 360) % 360;
  }

  begin(x: number, y: number): void {
    this.last = Math.atan2(y, x) * DEG;
    this.active = this.angles.findIndex((a: number) => {
      const angle = a + this.rotation / DEG;
      return Math.hypot(x - 4.65 * Math.cos(angle), y - 4.65 * Math.sin(angle)) <= 1.65;
    });
  }

  drag(x: number, y: number): void {
    if (this.active < 0) return;
    const angle = Math.atan2(y, x) * DEG;
    const delta = (angle - this.last + 540) % 360 - 180;
    this.last = angle;
    if (Math.hypot(x, y) > 1.2) this.rotation = Math.min(this.limit(), Math.max(0, this.rotation + delta));
  }

  release(): void {
    this.active = -1;
    this.sequence = 0;
    this.elapsed = 0;
  }

  advance(dt: number, working: boolean): void {
    if (this.active < 0 && this.rotation > 0) {
      this.rotation = Math.max(0, this.rotation - 330 * dt);
      return;
    }
    if (!working) return;
    this.elapsed += dt;
    if (this.elapsed < 0.16) return;
    this.active = SEQUENCE[this.sequence];
    const limit = this.limit();
    const duration = 0.22 + limit / 520;
    const t = Math.min(1, (this.elapsed - 0.16) / duration);
    this.rotation = limit * t * t * (3 - 2 * t);
    if (this.elapsed >= duration + 0.26) {
      this.active = -1;
      this.sequence = (this.sequence + 1) % SEQUENCE.length;
      this.elapsed = 0;
    }
  }
}
