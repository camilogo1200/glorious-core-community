import type { Edit, LightingPort, Snapshot, Startup, Status, Trial } from './port';
import { Call } from '/wails/runtime.js';

function invoke<T>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName('gmmkctl/desktop/features/lighting/ui.Controller.' + method, ...args);
}
export class WailsLighting implements LightingPort {
  // A display preference for this WebView. The measurements themselves
  // stay in SQLite per keyboard, profile and hardware speed step.
  videoTiming() {
    try {
      return localStorage.getItem('waveTimingSource') !== 'taps';
    } catch {
      return true;
    }
  }
  startup = () => invoke<Startup>('Startup');
  capsLock = () => invoke<boolean>('CapsLock');
  enableCapsKey = (enabled: boolean) => invoke<Status>('EnableCapsKey', enabled);
  dryRun = (enabled: boolean) => invoke<Snapshot>('DryRun', enabled);
  status = () => invoke<Status>('Status');
  edit = (input: Edit) => invoke<Snapshot>('Edit', input);
  reconnect = () => invoke<Status>('Reconnect');
  reapply = () => invoke<Status>('Reapply');
  trial = (t: Trial) => invoke<void>('Trial', t);
  observe = (result: string, observed: string) => invoke<void>('Observe', result, observed);
  endTrial = () => invoke<void>('EndTrial');
}
