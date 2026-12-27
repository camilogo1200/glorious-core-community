import { keyColumns } from './preview';

// Successive columns are about 0.38 s apart except for three pairs
// (1/2, 6/7 and 11/12) about 0.07 s apart. A 5:1 fit gives 63 units
// per turn. This models optical timing, not a firmware tick count.
const columnOffsets = [0, 5, 6, 11, 16, 21, 26, 27, 32, 37, 42, 47, 48, 53, 58];
const keyDelays = keyColumns.map((column) => columnOffsets[column] / 63);
// At 30 fps, matching the same keys across 13 and 18 cycles in the
// simultaneous screen/keyboard recording gives 4.724–4.726 s per turn.
const slowPeriodMs = 4725;

// Approximate hue in degrees every 1/24 turn from red. The diffusers
// and key legends show different transitions, especially around blue.
// prettier-ignore
const keyHues = [
  0, 18, 35, 56, 82, 106, 125, 140, 152, 167, 178, 187,
  196, 204, 211, 219, 226, 237, 249, 260, 275, 292, 311, 336, 360,
];
// prettier-ignore
const barHues = [
  0, 22, 47, 67, 91, 116, 133, 147, 158, 173, 180, 185,
  190, 196, 203, 210, 216, 225, 237, 248, 257, 270, 292, 307, 360,
];

// Slow Wave, sampled through the two diffusers in the second recording.
// Each entry averages the two sides at the same point in their own cycle.
// prettier-ignore
const slowBarHues = [
  0, 26, 44, 60, 76, 94, 111, 134, 142, 158, 173, 183,
  190, 197, 203, 209, 218, 229, 243, 259, 273, 286, 297, 305, 360,
];

function sampleHue(hues: number[], turns: number) {
  const sample = (turns - Math.floor(turns)) * (hues.length - 1);
  const i = Math.min(Math.floor(sample), hues.length - 2);
  return (hues[i] + (hues[i + 1] - hues[i]) * (sample - i)) / 360;
}

export function waveKeyHue(slot: number, phase: number) {
  return sampleHue(keyHues, phase - keyDelays[slot]);
}

export function waveBarHue(right: boolean, phase: number, speed: number) {
  // With Esc red at 3.69 s, the right diffuser crosses red at 60.466 s
  // (12 turns + 0.076 s), the left at 88.430 s (18 turns − 0.310 s).
  if (speed === 0) return sampleHue(slowBarHues, phase + (right ? -75 : 300) / slowPeriodMs);
  // Both offsets are relative to the same Esc red pass. At slow speed
  // the left bar precedes Esc by ~470 ms. The right follows Delete by
  // ~245 ms and reaches red ~130 ms before the next Esc pass.
  return sampleHue(barHues, phase + (right ? 130 : 470) / 4730);
}

// This clock drives the preview only. Taps are measured on the same
// monotonic timeline as requestAnimationFrame, independent of USB latency.
export class WaveClock {
  private start = 0;
  private marks: number[] = [];
  private step = -1;
  private period = 0;
  private measured = false;
  private active = false;
  private periods = new Map<number, number>();
  constructor(
    saved: Record<string, number> = {},
    private preferVideo = true,
  ) {
    for (const [step, ms] of Object.entries(saved)) {
      if (ms >= 250 && ms <= 60000) this.periods.set(Number(step), ms);
    }
  }
  get video() {
    return this.step === 0 && this.preferVideo;
  }
  useVideo(enabled: boolean, now: number) {
    if (this.step !== 0 || this.video === enabled) return;
    const phase = this.phase(now),
      aligned = this.marks.length > 0;
    this.preferVideo = enabled;
    this.restorePeriod();
    this.start = now - phase * this.period;
    this.marks = aligned && this.video ? [this.start] : [];
  }
  get speedStep() {
    return this.step;
  }
  get count() {
    return this.marks.length;
  }
  get seconds() {
    return this.period / 1000;
  }
  get hasReference() {
    return this.step === 0 || this.measured;
  }
  get calibrated() {
    return this.measured;
  }
  select(active: boolean, speed: number, now: number) {
    const step = Math.ceil(speed / 5);
    if (this.active === active && this.step === step) return;
    this.active = active;
    this.step = step;
    this.start = now;
    this.marks = [];
    this.restorePeriod();
  }
  private restorePeriod() {
    const saved = this.video ? undefined : this.periods.get(this.step);
    this.measured = saved !== undefined;
    this.period = saved ?? this.estimate();
  }
  private estimate() {
    // At 0%, matching key colours 14 cycles apart took about 66.2 s.
    // Other steps are estimates until measured, retaining the previous
    // fastest preview rate. Keyboard speed steps are 5 percentage points.
    const slowHz = 1000 / slowPeriodMs;
    return 1000 / (slowHz + ((0.4 - slowHz) * this.step) / 20);
  }
  reset(now: number) {
    if (this.video) return;
    this.periods.delete(this.step);
    this.marks = [];
    this.measured = false;
    this.start = now;
    this.period = this.estimate();
  }
  // The first tap aligns the colour. Consecutive passes measure the rate.
  // A missed cycle starts a fresh series without discarding a known rate.
  mark(now: number): number | undefined {
    if (!this.active || !Number.isFinite(now)) return;
    if (this.video) {
      this.marks = [now];
      this.start = now;
      return;
    }
    const last = this.marks.at(-1);
    if (last !== undefined) {
      const interval = now - last;
      if (interval < 250) return;
      if (interval > 60000 || (this.marks.length >= 2 && Math.abs(interval / this.period - 1) > 0.4))
        this.marks = [];
    }
    this.marks.push(now);
    this.start = now;
    if (this.marks.length > 9) this.marks.shift();
    if (this.marks.length >= 2) {
      this.period = (now - this.marks[0]) / (this.marks.length - 1);
      if (this.marks.length >= 4) {
        this.periods.set(this.step, this.period);
        this.measured = true;
        return Math.round(this.period);
      }
    }
  }
  phase(now: number) {
    if (!this.active || !this.period) return 0;
    return (Math.max(0, now - this.start) / this.period) % 1;
  }
}
