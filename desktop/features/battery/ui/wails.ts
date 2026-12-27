import type { BatteryPort, Page, Live, Options } from './viewmodel';
import { Call } from '/wails/runtime.js';
function invoke<T>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName('gmmkctl/desktop/features/battery/ui.Controller.' + method, ...args);
}
export class WailsBattery implements BatteryPort {
  history = (before: number) => invoke<Page>('History', before);
  current = () => invoke<Live>('Current');
  refresh = () => invoke<void>('Refresh');
  configure = (o: Options) => invoke<void>('Preferences', o);
  clear = () => invoke<void>('ClearHistory');
}
