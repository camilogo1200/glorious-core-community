export type Timer = { Idle: number; Deep: number };
export type Info = {
  Cable: boolean;
  Receiver: boolean;
  USBID: string;
  ReceiverID: string;
  Firmware: string;
  LED: string;
  ReceiverFirmware: string;
  Profile: number;
  Layer: number;
  Timers: Timer[] | null;
  Warning: string;
};
export type Settings = { Log: boolean; Name: string; Look: string[] | null };
export type Snapshot = { Info: Info; Settings: Settings; Previous: Timer[] | null };
export type Frame = { At: number; Direction: string; Bytes: string; Description: string; Link: string };
export interface DevicePort {
  settings(): Promise<Settings>;
  configure(p: Settings): Promise<void>;
  inspect(): Promise<Snapshot>;
  timer(link: number, deep: boolean, seconds: number): Promise<Snapshot>;
  setWirelessIdle(): Promise<Snapshot>;
  restore(): Promise<Snapshot>;
  factoryReset(id: string, confirmed: boolean): Promise<void>;
  frames(): Promise<Frame[]>;
  clear(): Promise<void>;
}
export class DeviceViewModel {
  info?: Info;
  settings: Settings = { Log: true, Name: '', Look: null };
  previous: Timer[] | null = null;
  link = 0;
  busy = false;
  error = '';
  status = '';
  frames: Frame[] = [];
  ready = false;
  resetting = false;
  resetSent = false;
  resetError = '';
  private listeners = new Set<() => void>();
  constructor(private port: DevicePort, readonly usbSelection: string) {}
  subscribe(fn: () => void) {
    this.listeners.add(fn);
    fn();
  }
  private notify() {
    for (const fn of this.listeners) fn();
  }
  private async execute(task: () => Promise<void>) {
    if (this.busy) return;
    this.busy = true;
    this.error = '';
    this.status = '';
    this.notify();
    try {
      await task();
    } catch (e) {
      this.error = String(e);
    } finally {
      this.busy = false;
      this.notify();
    }
  }
  start() {
    return this.execute(async () => {
      this.settings = await this.port.settings();
      this.ready = true;
    });
  }
  set(p: Partial<Settings>) {
    return this.execute(async () => {
      const next = { ...this.settings, ...p };
      await this.port.configure(next);
      this.settings = next;
    });
  }
  select(link: number) {
    this.link = link;
    this.status = this.error = '';
    this.notify();
  }
  private accept(v: Snapshot) {
    this.info = v.Info;
    this.settings = v.Settings;
    this.previous = v.Previous;
    this.ready = true;
  }
  scan() {
    return this.execute(async () => {
      this.info = undefined;
      this.previous = null;
      this.accept(await this.port.inspect());
      this.frames = await this.port.frames();
    });
  }
  timer(deep: boolean, seconds: number) {
    return this.execute(async () => {
      this.accept(await this.port.timer(this.link, deep, seconds));
      this.status = 'Timer value saved and read back over USB.';
    });
  }
  setWirelessIdle() {
    return this.execute(async () => {
      this.accept(await this.port.setWirelessIdle());
      this.status = 'Both wireless idle timers read back as 2 min. Deep sleep and USB are unchanged.';
    });
  }
  restore() {
    return this.execute(async () => {
      this.accept(await this.port.restore());
      this.status = 'Previous timers restored and verified.';
    });
  }
  async factoryReset(confirmed: boolean) {
    if (!confirmed || this.busy || this.resetSent || !this.usbSelection || !this.info?.Cable) return;
    this.busy = this.resetting = true;
    this.resetError = '';
    this.notify();
    try {
      await this.port.factoryReset(this.usbSelection, confirmed);
      this.resetSent = true;
      this.info = undefined;
      this.previous = null;
    } catch (e) {
      this.resetError = e instanceof Error ? e.message : String(e);
    } finally {
      this.busy = this.resetting = false;
      this.notify();
    }
  }
  async logs(clear = false) {
    if (this.busy) return;
    try {
      if (clear) await this.port.clear();
      this.frames = await this.port.frames();
    } catch (e) {
      this.error = String(e);
    }
    this.notify();
  }
}
