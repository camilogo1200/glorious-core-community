import type { DevicePort, Settings, Snapshot, Frame } from './viewmodel';
import { Call } from '/wails/runtime.js';
function invoke<T>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName('gmmkctl/desktop/features/device/ui.Controller.' + method, ...args);
}
export class WailsDevice implements DevicePort {
  settings = () => invoke<Settings>('Settings');
  configure = (s: Settings) => invoke<void>('Configure', s);
  inspect = () => invoke<Snapshot>('Inspect');
  timer = (link: number, deep: boolean, seconds: number) =>
    invoke<Snapshot>('EditTimer', link, deep, seconds);
  setWirelessIdle = () => invoke<Snapshot>('SetWirelessIdle');
  restore = () => invoke<Snapshot>('Restore');
  factoryReset = (id: string, confirmed: boolean) =>
    Call.ByName<void>('main.Discovery.FactoryReset', id, confirmed);
  frames = () => invoke<Frame[]>('Frames');
  clear = () => invoke<void>('ClearFrames');
}
