import { hardware, profileFinishes } from '../../../frontend/finishes';
import type { DeviceViewModel, Timer, Frame } from './viewmodel';
export interface LightingSettings {
  readonly dry: boolean;
  readonly busy: boolean;
  readonly testing: boolean;
  readonly look: string[];
  readonly state: { light: boolean; finish: number };
  readonly status: { Phase: string; Error: string; CapsKey: boolean };
  readonly error: string;
  setDry(on: boolean): Promise<void>;
  enableCapsKey(on: boolean): Promise<void>;
  reapply(): Promise<void>;
  setLook(look: string[]): void;
  theme(): void;
  reconnect(): Promise<void>;
  subscribe(fn: () => void): void;
}
const $ = (id: string) => document.getElementById(id)!;
const btn = (id: string) => $(id) as HTMLButtonElement;
const input = (id: string) => $(id) as HTMLInputElement;
const modal = (id: string) => $(id) as HTMLDialogElement;
const select = (id: string) => $(id) as HTMLSelectElement;
const links = ['2.4 GHz', 'Bluetooth', 'USB cable'];
const format = (n: number, deep = false) =>
  n === 65535
    ? deep ? 'CORE default (65535)' : 'Max (65535)'
    : !n ? (deep ? '0 (raw)' : 'CORE off (0)') : n % 60 ? n + ' s' : n / 60 + ' min';
function describe(previous: Timer, now: Timer | undefined, i: number) {
  const changes = [];
  if (previous.Idle !== now?.Idle) changes.push('Idle ' + format(previous.Idle));
  if (i !== 2 && previous.Deep !== now?.Deep) changes.push('Deep sleep ' + format(previous.Deep, true));
  return changes.length ? [links[i], ...changes].join(' · ') : '';
}
function item(tag: string, content: string, cls = '') {
  const el = document.createElement(tag);
  el.textContent = content;
  el.className = cls;
  return el;
}
function details(id: string, rows: [string, string][]) {
  $(id).replaceChildren(...rows.flatMap(([key, value]) => [item('dt', key), item('dd', value || '—')]));
}
function options(el: HTMLSelectElement, current: number | undefined, deep: boolean) {
  el.replaceChildren();
  if (current === undefined) {
    el.add(new Option('Unavailable', ''));
    return;
  }
  const values = [1, 2, 5, 7, 10, 15, 20, 28, 30, 45, 60, 90, 120, 180, 240, 360].map((m) => m * 60);
  const off = deep ? 65535 : 0;
  if (current !== off && !values.includes(current)) values.push(current);
  values.sort((a, b) => a - b);
  values.push(off);
  for (const n of values)
    el.add(new Option(format(n, deep), String(n), false, n === current));
}
function wirelessSummary(timers: Timer[] | null | undefined, selected: number) {
  const el = $('timeline');
  el.replaceChildren();
  if (!timers) {
    el.append(item('small', 'Connect by USB to read the current timers.'));
    return;
  }
  for (const [i, timer] of timers.slice(0, 2).entries()) {
    const block = item('div', links[i], selected === i ? 'selected' : '');
    block.append(item('span', format(timer.Idle)));
    el.append(block);
  }
}
function displayFrames(frames: Frame[]) {
  const out = $('frames');
  out.replaceChildren();
  if (!frames.length)
    out.append(item('small', 'No frames recorded in this session. Refresh to read the device.'));
  for (const row of frames) {
    const block = document.createElement('details'),
      head = document.createElement('summary');
    head.append(
      item('time', new Date(row.At).toLocaleTimeString([], { hour12: false })),
      item('b', row.Direction === 'recv' ? '←' : row.Direction === 'skip' ? '◇' : '→', row.Direction),
      item('code', row.Bytes.slice(0, 29)),
      item('span', row.Description),
    );
    block.append(
      head,
      item('small', row.Link + ' · ' + (row.Direction === 'skip' ? 'Dry run' : row.Direction)),
      item('code', row.Bytes),
    );
    out.append(block);
  }
}
const looks: [string, string[]][] = [
  ['Plain clay', profileFinishes[0]],
  ['Black', ['#2A2B31', '#202126', '#17181C', '#1B1B1F', '#101013']],
  ['Silver · Armor Grey', ['#A3A5AD', '#C9CBD3', '#1B1B1F', ...hardware]],
  ['White · Atomic', ['#34333F', '#EFEFF2', '#1B1B1F', '#1B1B1F', '#1B1B1F']],
  ['Punk Red · Pixel Punk', ['#25252B', '#D9252E', '#B81D26', '#D9252E', '#D4AF37']],
];
function appearance(vm: DeviceViewModel, light: LightingSettings, go: (page: string) => void) {
  const presets = $('lookPresets'),
    parts = $('parts');
  const current = () =>
    vm.settings.Look?.length ? vm.settings.Look : profileFinishes[light.state.finish];
  for (const [name, colours] of looks) {
    const pick = document.createElement('button');
    pick.textContent = name;
    const dots = item('span', '', 'swatchRow');
    for (const hex of colours) {
      const dot = item('i', '');
      dot.style.background = hex;
      dots.append(dot);
    }
    pick.prepend(dots);
    pick.onclick = () => void vm.set({ Look: colours });
    presets.append(pick);
  }
  const controls = ['Keycaps', 'Top case', 'Bottom case', 'Knob', 'Badge'].map((part, i) => {
    const label = item('label', part),
      el = document.createElement('input');
    el.type = 'color';
    el.setAttribute('aria-label', part);
    el.onchange = () => {
      const next = [...current()];
      next[i] = el.value.toUpperCase();
      void vm.set({ Look: next });
    };
    label.append(el);
    parts.append(label);
    return el;
  });
  function toggle(open: boolean) {
    if (light.testing) return;
    $('keyboardMenu').hidePopover();
    go('lighting');
    $('lookEditor').hidden = !open;
    $('editor').hidden = open;
    for (const id of ['zones', 'master', 'undo']) $(id).inert = open;
    if (open) controls.forEach((c, i) => (c.value = current()[i]));
  }
  $('customize').onclick = $('openLook').onclick = () => toggle(true);
  $('doneLook').onclick = () => toggle(false);
  $('defaultLook').onclick = () => void vm.set({ Look: [] });
  vm.subscribe(() => {
    const colors = vm.settings.Look || [];
    if (colors.join() !== light.look.join()) light.setLook(colors);
    controls.forEach((c, i) => {
      c.value = current()[i];
      c.disabled = vm.busy;
    });
    Array.from(presets.children).forEach((el, i) => {
      el.classList.toggle('chosen', looks[i][1].join() === current().join());
      (el as HTMLButtonElement).disabled = vm.busy;
    });
  });
  $('finish').addEventListener('click', (e) => {
    if (!light.dry && e.target instanceof HTMLButtonElement && light.look.length)
      void vm.set({ Look: [] });
  });
}
function recovery(vm: DeviceViewModel, light: LightingSettings, allDevices: () => void) {
  const dialog = modal('resetDialog'),
    accept = input('acceptReset'),
    cancel = btn('cancelReset'),
    send = btn('sendReset'),
    reapply = btn('reapplyLighting');
  let showReapply = false;
  function unavailable() {
    if (light.dry) return 'Leave dry run to send changes over USB.';
    if (light.testing || light.busy) return 'Finish lighting changes and LED tests first.';
    if (vm.busy) return 'Checking the keyboard…';
    if (!vm.usbSelection || !vm.info?.Cable)
      return 'Select a wired keyboard to send changes. Open Factory reset for the manual shortcut.';
    return '';
  }
  function render() {
    const reason = unavailable();
    reapply.disabled = !!reason || vm.resetSent;
    const hint = $('recoveryHint');
    if (vm.busy || light.dry || $('device').hidden) showReapply = false;
    const failed = showReapply && !light.busy && (light.error || light.status.Phase === 'failed');
    hint.classList.toggle('warning', !!failed);
    if (failed)
      hint.textContent = light.error || light.status.Error || 'USB transfer failed. Check the connection.';
    else if (showReapply && light.busy) hint.textContent = 'Sending key, badge and side lighting…';
    else if (showReapply && light.status.Phase === 'sent')
      hint.textContent = 'Lighting sent via USB. Check the LEDs on the keyboard.';
    else hint.textContent = reason || 'Replace the active profile’s lighting with the settings saved on this PC.';

    $('resetTitle').textContent = vm.resetSent
      ? 'Reset request sent'
      : vm.resetting ? 'Sending factory reset…' : 'Reset to factory settings?';
    $('resetDetails').hidden = vm.resetting || vm.resetSent;
    $('resetConsent').hidden = !!reason;
    send.hidden = vm.resetSent || vm.resetting;
    send.disabled = !accept.checked || !!reason || vm.resetSent;
    cancel.disabled = vm.resetting;
    cancel.textContent = vm.resetSent ? 'Back to devices' : reason && !vm.resetting ? 'Close' : 'Cancel';
    const status = $('resetStatus');
    status.classList.toggle('warning', !!vm.resetError);
    status.textContent = vm.resetSent
      ? 'Select the keyboard again when it reconnects. Check the keys and LEDs on the keyboard to verify the result.'
      : vm.resetting
        ? 'Keep the USB cable connected. The keyboard may take several seconds to restart.'
        : vm.resetError || reason;
    status.hidden = !status.textContent;
  }
  reapply.onclick = () => {
    if (unavailable()) return;
    showReapply = true;
    void light.reapply();
  };
  $('openReset').onclick = () => {
    accept.checked = false;
    vm.resetError = '';
    $('resetName').textContent = $('modelName').textContent;
    render();
    dialog.showModal();
  };
  accept.onchange = render;
  cancel.onclick = () => dialog.close();
  dialog.oncancel = (e) => {
    if (vm.resetting) e.preventDefault();
  };
  dialog.onclose = () => {
    if (vm.resetSent) allDevices();
  };
  send.onclick = async () => {
    if (!accept.checked || unavailable() || vm.resetSent) return;
    const request = vm.factoryReset(accept.checked);
    accept.checked = false;
    await request;
    cancel.focus();
  };
  vm.subscribe(render);
  light.subscribe(render);
}
export function device(vm: DeviceViewModel, light: LightingSettings, go: (page: string) => void, allDevices: () => void) {
  const icon = $('keyboardPicker').querySelector('svg')!.cloneNode(true);
  $('modelIcon').append(icon);
  let shown: Frame[] | undefined;
  function renderCapsKey() {
    input('capsKey').checked = light.status.CapsKey;
    input('capsKey').disabled =
      !vm.usbSelection || !vm.info?.Cable || vm.busy || light.dry || light.testing || light.busy ||
      !['loaded', 'sent'].includes(light.status.Phase);
  }
  const profile = () =>
    vm.info?.Profile
      ? vm.info.Profile + ' · ' + (vm.info.Layer === 0 ? 'Base layer' : 'Layer ' + vm.info.Layer)
      : '—';
  function render() {
    const info = vm.info,
      local = vm.settings,
      busy = vm.busy,
      keyboardName = local.Name || 'GMMK 3 PRO HE 75';
    $('keyboardPicker').querySelector('strong')!.textContent = keyboardName;
    $('menuModel').textContent = keyboardName;
    $('modelName').textContent = local.Name || 'GMMK 3 PRO HE 75 Wireless';
    const specs: [string, string][] = [
      ['Firmware', info?.Firmware || '—'],
      ['LED controller', info?.LED || (info?.Firmware ? 'Unavailable' : '—')],
      ['USB ID', info?.USBID || '—'],
      ['Active profile', profile()],
      ['Receiver firmware', info?.ReceiverFirmware || '—'],
      ['Receiver ID', info?.ReceiverID || '—'],
    ];
    details('deviceSpecs', specs);
    $('connections').replaceChildren();
    for (const [label, sub, ok, off] of [
      ['USB cable', 'Charging, lighting and sleep timers', info?.Cable, 'Disconnected'],
      ['2.4 GHz receiver', 'Battery estimates', info?.Receiver, 'Disconnected'],
      ['Bluetooth', 'Typing only · Control is unsupported', false, 'Unavailable'],
    ] as const) {
      const line = item('div', '', 'line'),
        desc = item('div', label);
      desc.append(item('small', sub));
      const status = !info && busy && label !== 'Bluetooth' ? 'Checking…' : ok ? 'Connected' : off;
      line.append(desc, item('span', status, 'statusPill' + (ok ? ' connected' : '')));
      $('connections').append(line);
    }
    $('deviceError').textContent = vm.error || (busy ? 'Reading device…' : info?.Warning || '');
    input('frameLog').checked = local.Log;
    input('frameLog').disabled = !vm.ready || busy;
    for (const id of ['inspect', 'reloadTimers', 'rename', 'customize']) btn(id).disabled = busy;
    if (shown !== vm.frames) {
      displayFrames(vm.frames);
      shown = vm.frames;
    }
    details('timerDevice', [
      ['Connection', info?.Cable ? 'USB cable' : 'Offline'],
      ['Firmware', info?.Firmware || '—'],
      ['Profile', profile()],
    ]);
    Array.from($('links').children).forEach((el, i) => {
      el.classList.toggle('active', vm.link === i);
      (el as HTMLButtonElement).disabled = busy;
    });
    const t = info?.Timers?.[vm.link];
    wirelessSummary(info?.Timers, vm.link);
    btn('wirelessIdle').disabled = busy || light.dry || !info?.Cable || !info.Timers ||
      info.Timers.slice(0, 2).every((timer) => timer.Idle === 120);
    $('idleHint').textContent = vm.link === 2
      ? 'Some firmware does not report a USB timeout.'
      : t?.Idle === 0
        ? 'CORE requests standby off. Behavior varies by firmware state.'
        : 'Time since the last key press';
    $('deepHint').textContent = vm.link === 2
      ? 'Available on wireless links only.'
      : t?.Deep === 65535
        ? '65535 is a stored value. No sleep delay is confirmed.'
        : 'The firmware may ignore this value.';
    options(select('idleTimer'), t?.Idle, false);
    options(select('deepTimer'), vm.link === 2 ? undefined : t?.Deep, true);
    select('idleTimer').disabled = busy || !t || light.dry;
    select('deepTimer').disabled = busy || !t || vm.link === 2 || light.dry;
    btn('restoreTimers').disabled = busy || !vm.previous || light.dry;
    $('previousTimers').textContent = vm.previous
      ? vm.previous
          .map((p, i) => describe(p, info?.Timers?.[i], i))
          .filter(Boolean)
          .join('\n')
      : 'No changes in this session.';
    $('timerStatus').textContent =
      vm.error ||
      (busy
        ? 'Reading and verifying timers…'
        : light.dry
          ? 'Leave dry run to edit sleep timers.'
          : vm.status || info?.Warning || '');
    $('timerStatus').classList.toggle('warning', !!vm.error);
    $('lookMessage').textContent = vm.error;
    input('dryRun').disabled = busy || light.testing || light.busy;
    renderCapsKey();
  }
  $('inspect').onclick = $('reloadTimers').onclick = () => void vm.scan();
  Array.from($('links').children).forEach(
    (el, i) => ((el as HTMLButtonElement).onclick = () => vm.select(i)),
  );
  select('idleTimer').onchange = () => void vm.timer(false, +select('idleTimer').value);
  select('deepTimer').onchange = () => void vm.timer(true, +select('deepTimer').value);
  btn('wirelessIdle').onclick = () => void vm.setWirelessIdle();
  $('restoreTimers').onclick = () => void vm.restore();
  input('frameLog').onchange = () => void vm.set({ Log: input('frameLog').checked });
  $('clearFrames').onclick = () => void vm.logs(true);
  input('lightMode').onchange = () => light.theme();
  input('capsKey').onchange = async () => {
    try {
      await light.enableCapsKey(input('capsKey').checked);
      render();
    } catch (e) {
      $('deviceError').textContent = String(e);
      renderCapsKey();
    }
  };
  input('dryRun').onchange = async () => {
    try {
      await light.setDry(input('dryRun').checked);
      await vm.logs();
    } catch (e) {
      $('deviceError').textContent = String(e);
      input('dryRun').checked = light.dry;
    }
  };
  light.subscribe(() => {
    renderCapsKey();
    input('lightMode').checked = light.state.light;
    input('dryRun').checked = light.dry;
    for (const b of $('finish').querySelectorAll('button'))
      b.disabled = light.dry && !!light.look.length;
    input('dryRun').disabled = light.testing || light.busy || vm.busy;
    document.body.classList.toggle('dry', light.dry);
    if (light.look.length)
      for (const el of $('finish').querySelectorAll('button')) el.classList.remove('active');
  });
  $('rename').onclick = () => {
    input('newName').value = vm.settings.Name;
    modal('nameDialog').returnValue = '';
    modal('nameDialog').showModal();
  };
  $('cancelName').onclick = () => modal('nameDialog').close('cancel');
  modal('nameDialog').onclose = () => {
    if (modal('nameDialog').returnValue === 'save') void vm.set({ Name: input('newName').value.trim() });
  };
  $('notes').onclick = () => modal('about').showModal();
  $('openDevice').onclick = () => {
    $('keyboardMenu').hidePopover();
    go('device');
  };
  appearance(vm, light, go);
  recovery(vm, light, allDevices);
  vm.subscribe(render);
  window.setInterval(() => {
    if (!document.hidden && !$('device').hidden && vm.settings.Log && !$('frames').querySelector('details[open]'))
      void vm.logs();
  }, 5000);
}
