export type Reading = {
  At: number;
  Link: string;
  Level: number | null;
  Lights?: number | null;
  Raw: string;
  Error: string;
  Reliable: boolean;
};
export type Page = { Readings: Reading[]; More: boolean };
export type Options = { Keep: boolean; Low: boolean; Critical: boolean; Full: boolean };
export type Live = { Checked: boolean; Options: Options; Latest: Reading[]; Alert: string };
export interface BatteryPort {
  history(before: number): Promise<Page>;
  current(): Promise<Live>;
  refresh(): Promise<void>;
  configure(o: Options): Promise<void>;
  clear(): Promise<void>;
}
export const hour = 3600000;
export const gap = 650000;
export type Point = Reading & { Level: number };
export function isPoint(r: Reading): r is Point {
  return (
    r.Link === 'dongle' && r.Reliable && r.Level != null && r.Level > 0 && r.Level <= 100 && !r.Error
  );
}
export function duration(hours: number | null) {
  if (hours === null) return '—';
  const mins = Math.round(hours * 60);
  if (mins < 60) return mins + ' min';
  return Math.floor(mins / 60) + ' h' + (mins % 60 ? ' ' + (mins % 60) + ' min' : '');
}
export type Interval = { a: Point; b: Point; gap: boolean; usb: boolean };
// USB samples have no charge estimate. Count consecutive cable observations
// even when no receiver or percentage is available.
export function cableTime(rows: Reading[]) {
  const timestamps = new Map<number, boolean>();
  for (const row of rows) timestamps.set(row.At, row.Link === 'cable' || !!timestamps.get(row.At));
  let last = 0,
    total = 0;
  for (const [at, usb] of timestamps) {
    if (usb && last > at && last - at <= gap) total += last - at;
    last = usb ? at : 0;
  }
  return total / hour;
}
export function intervals(rows: Reading[]) {
  const ordered = rows.slice().reverse();
  const points = ordered.filter(isPoint);
  const usb = new Set(ordered.filter((r) => r.Link === 'cable').map((r) => r.At));
  const segments: Interval[] = [];
  let previous: Point | undefined;
  let skipped = false;
  let cabled = false;
  for (const r of ordered) {
    if (r.Link === 'cable') {
      cabled = true;
      continue;
    }
    if (!isPoint(r)) {
      skipped = true;
      continue;
    }
    if (previous && r.At > previous.At) {
      segments.push({
        a: previous,
        b: r,
        gap: skipped || r.At - previous.At > gap,
        usb: cabled || usb.has(r.At) || usb.has(previous.At),
      });
    }
    previous = r;
    skipped = false;
    cabled = false;
  }
  return { points, segments };
}
// Limit forecasts to observed wireless discharge. A rise in charge or a
// missing reading breaks a run, so time off-line never dilutes the rate.
export function usage(segments: Interval[], light?: (level: number) => boolean) {
  let hours = 0,
    drop = 0,
    connected = 0,
    observed = 0;
  for (const { a, b, gap, usb } of segments) {
    if (gap) continue;
    const elapsed = (b.At - a.At) / hour;
    observed += elapsed;
    if (usb) {
      connected += elapsed;
      continue;
    }
    if (b.Level > a.Level) continue;
    if (light && (a.Lights == null || b.Lights == null || !light(a.Lights) || !light(b.Lights)))
      continue;
    hours += elapsed;
    drop += a.Level - b.Level;
  }
  return { hours, connected, observed, rate: hours >= 0.5 && drop >= 2 ? drop / hours : null };
}
export class BatteryViewModel {
  readings: Reading[] = [];
  live?: Live;
  error = '';
  more = false;
  busy = false;
  range = 2;
  private listeners = new Set<() => void>();
  constructor(private readonly port: BatteryPort) {}
  subscribe(fn: () => void) {
    this.listeners.add(fn);
    fn();
  }
  private notify() {
    for (const fn of this.listeners) fn();
  }
  choose(range: number) {
    this.range = range;
    this.notify();
  }
  get report() {
    const now = Date.now(),
      today = new Date();
    today.setHours(0, 0, 0, 0);
    const last = this.live?.Latest ?? [];
    const latest =
      this.live?.Checked || last.length
        ? last
        : this.readings.filter((r) => r.At === this.readings[0]?.At);
    const reading = latest.find(isPoint);
    const fresh = reading && now - reading.At >= 0 && now - reading.At < 600000 ? reading : undefined;
    const cable = latest.some((r) => r.Link === 'cable' && now - r.At < 600000);
    const full = this.readings.find((r) => isPoint(r) && r.Level === 100)?.At;
    const start =
      this.range === 0 ? (full ?? 0) : this.range === 1 ? today.getTime() : now - 7 * 24 * hour;
    const period = this.readings.filter((r) => r.At >= start && r.At <= now);
    const series = intervals(period);
    const usbHours = cableTime(period);
    const stats = usage(series.segments);
    const recent = intervals(this.readings.filter((r) => r.At >= now - 7 * 24 * hour));
    const latestSession: Interval[] = [];
    for (const s of recent.segments.slice().reverse()) {
      if (s.gap || s.usb || s.b.Level > s.a.Level) break;
      latestSession.push(s);
    }
    const rate = usage(latestSession).rate;
    const remaining =
      rate && fresh && !cable && this.live?.Options.Keep && latestSession[0]?.b.At === fresh.At
        ? fresh.Level / rate
        : null;
    const scenario = (level: number) => {
      const measured = usage(recent.segments, (v) => v === level).rate;
      return fresh && measured ? duration(fresh.Level / measured) : '—';
    };
    const source = cable ? 'USB cable' : fresh ? '2.4 GHz receiver' : 'No fresh estimate';
    const level = fresh ? '~' + fresh.Level + '%' : '—';
    const estimate = remaining
      ? 'About ' + duration(remaining) + ' left'
      : cable
        ? 'Connected by USB'
        : fresh
          ? 'Receiver estimate'
          : 'Waiting for a reading';
    const reason = !fresh
      ? 'A fresh 2.4 GHz reading is needed to show charge.'
      : cable
        ? 'Unplug to measure wireless drain.'
        : !this.live?.Options.Keep
          ? 'History is paused.'
          : remaining
            ? 'At the current wireless discharge rate.'
            : 'Forecast needs 30 minutes of wireless readings and a drop of 2%.';
    return {
      ...series,
      usbHours,
      stats,
      remaining,
      full,
      source,
      level,
      estimate,
      reason,
      fresh,
      scenario,
      now,
    };
  }
  async load(append = false, action?: 'refresh' | 'clear' | Options) {
    if (this.busy) return;
    this.busy = true;
    this.notify();
    try {
      if (action === 'refresh') await this.port.refresh();
      else if (action === 'clear') await this.port.clear();
      else if (action) await this.port.configure(action);
      this.live = await this.port.current();
      const rows = append ? this.readings.slice() : [];
      const cutoff = Date.now() - 7 * 24 * hour;
      // Pull full intervals, retaining the original timestamp cursor for older data.
      for (let i = 0; i < 64; i++) {
        const before = rows.at(-1)?.At ?? 0;
        const page = await this.port.history(before);
        rows.push(...page.Readings);
        this.more = page.More;
        if (append || !page.More || !page.Readings.length || rows.at(-1)!.At === before) break;
        if (rows.at(-1)!.At < cutoff && rows.some((r) => isPoint(r) && r.Level === 100)) break;
      }
      this.readings = rows;
      this.error = '';
    } catch (err) {
      this.error = String(err);
    } finally {
      this.busy = false;
      this.notify();
    }
  }
}
