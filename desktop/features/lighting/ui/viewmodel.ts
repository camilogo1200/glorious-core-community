import { WaveClock } from './wave';
import { barsFollowKeys, hasRipple, RippleClock } from './preview';
import type { Action, Edit, Light, LightingPort, Snapshot, Startup, State, Status, Trial } from './port';
type Selection = { zone: number; slot: number };
type Request = { edit: Edit; selection: Selection };

export class LightingViewModel {
  readonly wave: WaveClock;
  readonly ripples = new RippleClock();
  state: State;
  look: string[] = [];
  setLook(look: string[]) {
    this.look = look;
    this.notify();
  }
  get dry() {
    return this.status.Phase === 'dry';
  }
  async setDry(enabled: boolean) {
    if (this.busy || this.testing) throw new Error('Finish the current edit first.');
    this.saving = true;
    try {
      const next = await this.gateway.dryRun(enabled);
      this.publish(next);
      this.previous = undefined;
    } finally {
      this.saving = false;
      this.notify();
      if (this.queue.length) void this.persist();
    }
  }
  status: Status;
  zone = 0;
  slot = -1;
  canUndo: boolean;
  private snapshot: Snapshot;
  private previous?: Selection;
  private queue: Request[] = [];
  private observers = new Set<() => void>();
  private timer = 0;
  private checkingCapsLock = false;
  capsLockSince?: number;
  saving = false;
  error = '';
  testing = false;
  sending = false;
  ready = false;
  point = 0;
  trial?: Trial;
  constructor(
    private readonly gateway: LightingPort,
    readonly config: Startup,
  ) {
    this.wave = new WaveClock(config.WavePeriods, gateway.videoTiming());
    this.state = config.State;
    this.snapshot = config;
    this.canUndo = config.CanUndo;
    this.status = config.Status;
    this.trackWave();
    this.poll();
  }
  private publish(next: Snapshot) {
    if (this.state.zones.some((z, i) => hasRipple(z) !== hasRipple(next.State.zones[i])))
      this.ripples.clear();
    this.snapshot = next;
    this.state = next.State;
    this.status = next.Status;
    this.canUndo = next.CanUndo;
    this.error = '';
    this.trackWave();
  }
  get barsInheritEffect() {
    const { zones } = this.state;
    return zones[0].fx !== 'Wave' && barsFollowKeys(zones);
  }
  private trackWave() {
    const z = this.state.zones[0];
    this.wave.select(z.on && z.level > 0 && z.fx === 'Wave' && z.cycle, z.speed, performance.now());
  }
  subscribe(view: () => void) {
    this.observers.add(view);
    view();
  }
  private notify() {
    for (const fn of this.observers) fn();
  }
  async enableCapsKey(enabled: boolean) {
    if (this.busy || this.testing || this.dry) throw new Error('Finish the current edit first.');
    this.saving = true;
    try {
      this.status = await this.gateway.enableCapsKey(enabled);
    } finally {
      this.saving = false;
      this.notify();
      this.poll();
      if (this.queue.length) void this.persist();
    }
  }
  // Windows drives the preview and the independent native USB worker.
  async refreshCapsLock() {
    if (this.checkingCapsLock) return;
    this.checkingCapsLock = true;
    try {
      const on = await this.gateway.capsLock();
      if (on !== (this.capsLockSince !== undefined)) {
        this.capsLockSince = on ? performance.now() : undefined;
        this.notify();
      }
      // Notice background transfers even if the toggle happened in the tray.
      if (this.status.CapsKey && !this.busy && !this.dry) {
        const status = await this.gateway.status();
        if (!this.busy && status.Revision >= this.status.Revision && status.Phase !== this.status.Phase) {
          this.status = status;
          this.notify();
          this.poll();
        }
      }
    } catch {
      // Keep the last reading until the next check.
      return;
    } finally {
      this.checkingCapsLock = false;
    }
  }
  get code() {
    return (this.zone === 1 ? this.config.SideCodes : this.config.Codes)[this.slot];
  }
  get sideLED() {
    return this.zone === 1 && this.slot >= 0;
  }
  get individual() {
    return this.slot >= 0 || this.zone === 2;
  }
  get current(): Light {
    if (this.slot < 0) return this.state.zones[this.zone];
    return this.sideLED
      ? (this.state.sides[this.code] ?? this.snapshot.DefaultSide)
      : (this.state.keys[this.code] ?? this.snapshot.DefaultKey);
  }
  get display() {
    const display = {
      ...this.state,
      keys: this.snapshot.ActiveKeys,
      sides: this.snapshot.ActiveSides,
    };
    if (this.trial) {
      const target = this.sideLED ? 'sides' : 'keys';
      display[target] = {
        ...display[target],
        [this.trial.Code]: {
          ...this.current,
          on: true,
          cycle: false,
          fx: 'Static',
          colour: this.trial.Colour,
          level: this.trial.Level,
        },
      };
    }
    return display;
  }
  get busy() {
    return this.saving || ['pending', 'sending'].includes(this.status.Phase);
  }
  pressKey(slot: number) {
    if (this.state.zones.some(hasRipple)) this.ripples.press(slot, performance.now());
    this.select(0, slot);
  }
  select(zone: number, slot = -1) {
    if (this.testing) return;
    this.zone = zone;
    this.slot = slot;
    this.notify();
  }
  // Capture the target when the event occurs. Users can select a different
  // key while a previous command is still crossing the Wails bridge.
  change(action: Action, continuous = false) {
    this.enqueue({ ...action, Zone: this.zone, Code: this.code ?? '', Continue: continuous });
  }
  zonePower(zone: number, enabled: boolean) {
    this.enqueue({ Action: 'zonePower', Zone: zone, Enabled: enabled });
  }
  power(enabled: boolean) {
    this.enqueue({ Action: 'power', Enabled: enabled });
  }
  theme() {
    this.enqueue({ Action: 'theme' });
  }
  finish(value: number) {
    this.enqueue({ Action: 'finish', Value: value });
  }
  undo() {
    if (this.canUndo) this.enqueue({ Action: 'undo' });
  }
  private enqueue(edit: Edit) {
    if (this.testing) return;
    const selection = { zone: this.zone, slot: this.slot };
    const last = this.queue.at(-1);
    // Only collapse consecutive slider changes for this exact target.
    // Never discard a key, effect or undo operation.
    if (
      edit.Continue &&
      last &&
      last.edit.Action === edit.Action &&
      last.edit.Code === edit.Code &&
      last.edit.Zone === edit.Zone
    ) {
      last.edit = { ...edit, Continue: last.edit.Continue };
    } else {
      this.queue.push({ edit, selection });
    }
    if (!this.saving) void this.persist();
  }
  private async persist() {
    this.saving = true;
    while (this.queue.length) {
      const { edit, selection } = this.queue.shift()!;
      try {
        const next = await this.gateway.edit(edit);
        if (edit.Action === 'undo') {
          if (this.previous) Object.assign(this, this.previous);
          this.previous = undefined;
        } else if (!edit.Continue || !this.previous) this.previous = selection;
        this.publish(next);
      } catch (e) {
        this.error = String(e);
      }
      // Keep a drag responsive and publish every committed result.
      if (this.queue.length) this.notify();
    }
    this.saving = false;
    this.notify();
    this.poll();
  }
  private poll() {
    clearTimeout(this.timer);
    if (!this.busy) return;
    this.timer = window.setTimeout(async () => {
      try {
        const status = await this.gateway.status();
        if (!this.saving && status.Revision >= this.status.Revision) this.status = status;
        this.notify();
        this.poll();
      } catch (e) {
        this.error = String(e);
        this.notify();
      }
    }, 225);
  }
  async reconnect() {
    try {
      this.status = await this.gateway.reconnect();
      this.error = '';
      this.poll();
    } catch (e) {
      this.error = String(e);
    }
    this.notify();
  }
  async reapply() {
    if (this.busy || this.dry || this.testing || this.config.Preview) return;
    this.saving = true;
    this.notify();
    try {
      this.status = await this.gateway.reapply();
      this.error = '';
    } catch (e) {
      this.error = String(e);
    } finally {
      this.saving = false;
      this.notify();
      this.poll();
      if (this.queue.length) void this.persist();
    }
  }
  async test() {
    if (this.sending || this.busy || this.slot < 0) return;
    if (!this.testing) this.point = 0;
    this.testing = this.sending = true;
    this.ready = false;
    this.error = '';
    this.trial = {
      Code: this.code,
      Colour: this.config.Palette[Math.floor(this.point / this.config.Levels.length)],
      Level: this.config.Levels[this.point % this.config.Levels.length],
    };
    this.notify();
    try {
      await this.gateway.trial(this.trial);
      this.ready = true;
    } catch (e) {
      this.error = String(e);
    } finally {
      this.sending = false;
      this.notify();
    }
  }
  async observe(result: string, observed: string) {
    if (this.sending || !this.ready) return;
    this.sending = true;
    this.notify();
    try {
      await this.gateway.observe(result, observed);
      this.sending = false;
      this.ready = false;
      if (++this.point === this.config.Palette.length * this.config.Levels.length) await this.end();
      else await this.test();
    } catch (e) {
      this.error = String(e);
      this.sending = false;
      this.notify();
    }
  }
  async end() {
    if (this.sending) return;
    this.sending = true;
    this.ready = false;
    this.notify();
    try {
      await this.gateway.endTrial();
      this.testing = false;
      this.trial = undefined;
      this.error = '';
    } catch (e) {
      this.error = 'Restore failed. ' + String(e);
    } finally {
      this.sending = false;
      this.notify();
    }
  }
}
