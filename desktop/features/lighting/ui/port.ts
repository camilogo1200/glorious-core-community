export type Light = {
  on: boolean;
  colour: string;
  level: number;
  fx: string;
  cycle: boolean;
  speed: number;
};
export type State = {
  zones: Light[];
  keys: Record<string, Light>;
  sides: Record<string, Light>;
  finish: number;
  light: boolean;
};
export type Status = {
  Profile: number;
  CapsKey: boolean;
  Phase: 'dry' | 'loaded' | 'pending' | 'sending' | 'sent' | 'offline' | 'failed';
  Revision: number;
  Error: string;
};
export type Trial = { Code: string; Colour: string; Level: number };
export type Snapshot = {
  State: State;
  ActiveKeys: State['keys'];
  ActiveSides: State['sides'];
  DefaultKey: Light;
  DefaultSide: Light;
  Status: Status;
  CanUndo: boolean;
};
export type Startup = Snapshot & {
  Codes: string[];
  SideCodes: string[];
  Palette: string[];
  Levels: number[];
  Preview: boolean;
  WavePeriods: Record<string, number>;
};
export type Action =
  | { Action: 'power' | 'zonePower' | 'enable'; Enabled: boolean }
  | { Action: 'brightness' | 'speed' | 'finish'; Value: number }
  | { Action: 'colour' | 'effect'; Text: string }
  | { Action: 'forget' | 'cycle' | 'theme' | 'undo' };
export type Edit = Action & { Code?: string; Zone?: number; Continue?: boolean };
export interface LightingPort {
  videoTiming(): boolean;
  startup(): Promise<Startup>;
  capsLock(): Promise<boolean>;
  enableCapsKey(enabled: boolean): Promise<Status>;
  dryRun(enabled: boolean): Promise<Snapshot>;
  edit(edit: Edit): Promise<Snapshot>;
  status(): Promise<Status>;
  reconnect(): Promise<Status>;
  reapply(): Promise<Status>;
  trial(t: Trial): Promise<void>;
  observe(result: string, observed: string): Promise<void>;
  endTrial(): Promise<void>;
}
