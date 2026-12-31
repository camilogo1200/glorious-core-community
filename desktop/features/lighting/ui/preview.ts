import type { Light, State } from './port';

// LEDv104 holds both bars red for 1,000 ticks, then dark for 500.
// Approximate a tick as 1 ms, starting with red when Windows reports Caps Lock.
export function capsLockBlink(since: number | undefined, now: number) {
  if (since === undefined) return;
  const phase = Math.max(0, now - since) % 1500;
  return phase < 1000
    ? { red: true, delay: 1000 - phase }
    : { red: false, delay: 1500 - phase };
}

// Static and Wave share 15 staggered colour columns on the GMMK 3 PRO HE 75 ANSI (LEDv104).
// The columns below describe colours on the 80 caps in clay.glb slot order.
// They are independent of both physical key centres and USB addresses.
// prettier-ignore
export const keyColumns = [
  0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13,       // Esc … F12
  0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, // Backquote … Delete
  0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, // Tab … Page Up
  0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11,     13, 14, // Caps Lock … Page Down
  0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10,     12, 13, 14, // Left Shift … End
  0, 1, 1,       5,          9, 10,     12, 13, 14, // Left Ctrl … Right
] as const;

// Static gradient in degrees, interpolated between the observed columns.
// Esc is red, 4 orange, 7 green, 9 teal, F10 blue. The final two
// columns share the same blue-purple, including the navigation keys.
const staticHues = [0, 7.5, 15, 22.5, 30, 60, 90, 120, 147, 174, 207, 240, 252.3, 264.6, 264.6] as const;
export function staticHue(slot: number) {
  // The two diffusers sample the ends of the base gradient.
  const column = slot < keyColumns.length ? keyColumns[slot] : slot < 90 ? 0 : 14;
  return staticHues[column] / 360;
}

// LEDv104 can show the base key pattern on the bars while their saved
// preset remains Glorious. Never write this visual link back to the profile.
export function barsFollowKeys([keys, bars]: Light[]) {
  if (!keys.on || keys.level === 0 || !bars.on || bars.level === 0 || !bars.cycle) return false;
  if (keys.fx === 'Static' || keys.fx === 'Ripple') return bars.fx === 'Glorious';
  return keys.fx === 'Wave' && keys.cycle && (bars.fx === 'Glorious' || bars.fx === 'Wave');
}

export function previewMoves({ zones, keys, sides }: State) {
  // Ripple schedules frames only while a keypress is travelling across the board.
  const moving = (l: Light) => l.on && l.level > 0 && l.fx !== 'Static' && l.fx !== 'Ripple';
  const [base, bars, badge] = zones;
  return (
    moving(base) ||
    (moving(bars) && !barsFollowKeys(zones)) ||
    moving(badge) ||
    Object.values(keys).some(moving) ||
    Object.values(sides).some(moving)
  );
}

export const hasRipple = (z: Light) => z.on && z.level > 0 && z.fx === 'Ripple';

// LEDv104 advances one ring every 1–21 effect ticks and fades each lamp
// over about 100 ticks. The preview approximates the tick duration.
const tickMs = 1.2;
export const rippleStep = (speed: number) => (21 - Math.ceil(speed / 5)) * tickMs;
export const rippleFade = 100 * tickMs;
export type Ripple = { slot: number; age: number; hue: number };

export class RippleClock {
  private pulses: { slot: number; start: number }[] = [];

  press(slot: number, now: number) {
    if (this.pulses.length === 16) this.pulses.shift();
    this.pulses.push({ slot, start: now });
  }

  clear() {
    this.pulses.length = 0;
  }

  frame(now: number): Ripple[] {
    // Even at the slowest setting a pulse cannot outlive the board diagonal plus its fade.
    const lifetime = 18 * rippleStep(0) + rippleFade;
    while (this.pulses.length && now - this.pulses[0].start >= lifetime) this.pulses.shift();
    return this.pulses.map(({ slot, start }) => ({
      slot,
      age: Math.max(0, now - start),
      hue: (start % 1000) / 1000,
    }));
  }
}

// The model's back edge (function row) has negative Z. Use the same ten
// equal intervals for picking, selection outlines and diffuser samples.
export const barStart = 0.135 - 4.75 / 2;
export const ledLength = 4.75 / 10;
export const sideZ = (i: number) => barStart + ((i % 10) + 0.5) * ledLength;
export function sideIndex(x: number, z: number) {
  return (x < 0 ? 0 : 10) + Math.max(0, Math.min(9, Math.floor((z - barStart) / ledLength)));
}
