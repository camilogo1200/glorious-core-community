import { Call } from '/wails/runtime.js';

interface Item {
  ID: string;
  Kind: 'Keyboard' | 'Mouse';
  Name: string;
  Finish: string;
  Link: string;
  Level: number | null;
}
interface Inventory {
  Items: Item[];
  Ambiguous: boolean;
  Separate: boolean;
  AccessIssue?: string;
}
const call = <T>(method: string, ...args: unknown[]) =>
  Call.ByName<T>('main.Discovery.' + method, ...args);
const $ = (id: string) => document.getElementById(id)!;
const dialog = (id: string) => $(id) as HTMLDialogElement;
const params = new URLSearchParams(location.search);
let demo = params.get('demo');
const preview = params.has('preview');
const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const symbols: Record<string, string> = {
  keyboard:
    '<rect x="2.25" y="6" width="19.5" height="12" rx="3"/><path d="M6.75 10.5h.01M10.5 10.5h.01M14.25 10.5h.01M18 10.5h.01M7.5 14.25h9"/>',
  mouse: '<rect x="6" y="2.25" width="12" height="19.5" rx="6"/><path d="M12 6.3v3.9"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42m-14.14 0 1.42-1.42m11.3-11.3 1.42-1.42"/>',
  moon: '<path d="M21 13A9 9 0 1 1 11 3a7 7 0 0 0 10 10Z"/>',
  help: '<circle cx="12" cy="12" r="9"/><path d="M9.4 9a2.7 2.7 0 1 1 4.45 2.05C12.4 12.1 12 12.3 12 13.4M12 16.6h.01"/>',
  right: '<path d="m9 6 6 6-6 6"/>',
  again: '<path d="M4 10a8.2 8.2 0 1 1 1.8 7M4 4v6h6"/>',
  receiver: '<rect x="5" y="13" width="14" height="7" rx="2"/><path d="M8 13V4h8v9M11 7v1m2-1v1"/>',
  wire: '<path d="M9 8V3h6v5M7 8h10v3a5 5 0 0 1-10 0zM12 16v5"/>',
};
function icon(el: HTMLElement, key: string) {
  el.innerHTML = '<svg aria-hidden="true" viewBox="0 0 24 24">' + symbols[key] + '</svg>';
}

// Sample data is only available in the hardware-free preview modes.
function sample(state: string): Inventory {
  const a: Item = {
    ID: 'clay',
    Kind: 'Keyboard',
    Name: 'GMMK 3 PRO HE 75%',
    Finish: 'Clay',
    Link: 'USB cable',
    Level: 84,
  };
  const b: Item = { ...a, ID: 'graphite', Finish: 'Graphite', Link: '2.4 GHz', Level: 29 };
  const m: Item = {
    ID: 'mouse',
    Kind: 'Mouse',
    Name: 'Model O 2 Wireless',
    Finish: 'Matte Black',
    Link: '2.4 GHz',
    Level: 76,
  };
  const sets: Record<string, Item[]> = {
    empty: [],
    mixed: [a, m],
    pair: [a, b],
    mouse: [m],
    three: [a, b, m],
  };
  return { Items: sets[state] ?? [], Ambiguous: false, Separate: false };
}

function showMouse(item: Item) {
  $('mouseTitle').textContent = item.Name;
  const fields = [
    ['Connection', item.Link === '2.4 GHz' ? '2.4 GHz receiver' : item.Link],
    ['Battery', item.Level == null ? 'Unavailable' : item.Level + '%'],
  ];
  if (item.Finish) fields.push(['Finish', item.Finish]);
  $('mouseDetails').replaceChildren(
    ...fields.flatMap(([k, v]) => {
      const dt = document.createElement('dt'),
        dd = document.createElement('dd');
      dt.textContent = k;
      dd.textContent = v;
      return [dt, dd];
    }),
  );
  dialog('mouseDialog').showModal();
}

function card(item: Item, others: Item[], open: () => void) {
  const el = ($('deviceCard') as HTMLTemplateElement).content.firstElementChild!.cloneNode(
    true,
  ) as HTMLButtonElement;
  const part = (s: string) => el.querySelector<HTMLElement>('.' + s)!;
  const mouse = item.Kind === 'Mouse';
  el.dataset.id = item.ID;
  el.dataset.art = mouse ? 'mouse' : item.Finish === 'Graphite' ? 'graphite' : 'card_full';
  el.querySelector('img')!.src = 'devices/' + el.dataset.art + '.png';
  icon(part('choice-kind'), mouse ? 'mouse' : 'keyboard');
  icon(part('choice-open'), 'right');
  part('choice-type').textContent = item.Kind;
  const twins = others.filter(
    (x) => x.Name === item.Name && x.Finish === item.Finish && x.Link === item.Link,
  );
  const name = item.Name + (twins.length > 1 ? ' · ' + (twins.indexOf(item) + 1) : '');
  el.querySelector('strong')!.textContent = name;
  const detail = [item.Link, item.Finish].filter(Boolean).join('  ·  ');
  part('choice-description').textContent = detail;
  const charge = item.Level == null ? 'Battery unavailable' : item.Level + '%';
  part('charge-value').textContent = item.Level == null ? '—' : charge;
  part('charge').title = item.Level == null ? charge : 'Battery estimate · ' + charge;
  el.querySelector('i')!.style.width = (item.Level ?? 0) + '%';
  el.setAttribute('aria-label', [name, item.Kind, detail, charge].join(', '));
  el.onclick = open;
  return el;
}

export type Selection = { id: string; power: boolean; theme: boolean | null };
function readTheme() {
  try {
    const value = localStorage.getItem('gmmk.deviceTheme');
    return value === null ? null : value === 'light';
  } catch {
    return null;
  }
}
export function rememberTheme(light: boolean) {
  try {
    localStorage.setItem('gmmk.deviceTheme', light ? 'light' : 'dark');
  } catch {
    /* Optional on locked-down Windows profiles. */
  }
}

export function allDevices() {
  // Dispose the previous editor's DOM bindings, timers and WebGL context
  // before a different hardware session can be opened.
  location.replace(demo ? '?demo=' + demo + '&picker=1' : preview ? '?preview=1&picker=1' : '?picker=1');
}

export async function chooseDevice(): Promise<Selection> {
  if (params.has('verify')) {
    const inventory = await call<Inventory>('Scan');
    if (inventory.Items.length) throw Error('Offline verification reached hardware');
  }
  if (params.has('verify') || params.has('wave') || (preview && !params.has('picker')))
    return { id: '', power: false, theme: null };

  const screen = $('devices'),
    stage = $('disconnected'),
    list = $('deviceList'),
    cards = $('deviceCards');
  const separate = $('separateReceiver') as HTMLInputElement;
  let state: Inventory = { Items: [], Ambiguous: false, Separate: false };
  let failedScan = false;
  let scanning = false,
    opening = false,
    polling = false,
    generation = 0,
    auto = !params.has('picker'),
    timer = 0;
  const initialTheme = !demo && readTheme() === true;
  let theme: boolean | null = null;
  let complete: (value: Selection) => void;
  const chosen = new Promise<Selection>((resolve) => {
    complete = resolve;
  });
  document.body.classList.toggle('light', initialTheme);
  screen.querySelectorAll<HTMLElement>('[data-symbol]').forEach((e) => icon(e, e.dataset.symbol!));
  screen.hidden = false;
  function fail(error: unknown) {
    $('discoveryError').querySelector('span')!.textContent =
      error instanceof Error ? error.message : String(error);
    $('discoveryError').hidden = false;
  }
  function draw(focus = false) {
    const items = state.Items,
      empty = !items.length || scanning;
    const old = document.activeElement as HTMLElement | null;
    const index = Array.from(cards.children).indexOf(old!);
    stage.hidden = !empty;
    list.hidden = empty;
    screen.classList.toggle('scanning', scanning);
    $('separateOption').hidden = !state.Ambiguous;
    separate.checked = state.Separate;
    if (empty) {
      if (!items.length) cards.replaceChildren();
      const pause = !scanning && state.AccessIssue;
      stage.classList.toggle('paused', !!pause);
      $('discoveryTitle').textContent = scanning
        ? 'Searching for devices…'
        : pause
          ? 'Keyboard access paused'
          : 'No keyboard detected';
      $('connectionTip').textContent = scanning
        ? 'Checking USB cables and 2.4 GHz receivers.'
        : pause || 'Connect your keyboard with a USB cable or plug in its 2.4 GHz receiver.';
      $('rescanLabel').textContent = pause ? 'Check again' : 'Search again';
      $('rescan').hidden = scanning;
      $('cancelScan').hidden = !scanning;
      if (focus || index >= 0) $(scanning ? 'cancelScan' : 'rescan').focus();
      return;
    }
    const n = items.length;
    list.style.setProperty('--columns', String(Math.min(3, n)));
    list.style.setProperty('--list-width', Math.min(3, n) * 418 - 20 + 'px');
    $('deviceTitle').textContent = n === 1 ? 'Your device' : 'Choose a device';
    $('deviceCount').textContent = n + ' connected';
    $('missingKeyboard').hidden = items.some((i) => i.Kind === 'Keyboard');
    cards.replaceChildren(
      ...items.map((item) =>
        card(item, items, () => (item.Kind === 'Mouse' ? showMouse(item) : void activate(item))),
      ),
    );
    if (index >= 0 || focus || old === $('rescan')) {
      const buttons = Array.from(cards.querySelectorAll('button'));
      (
        buttons.find((b) => b.dataset.id === old?.dataset.id) ??
        buttons[Math.max(0, Math.min(n - 1, index))]
      ).focus();
    }
  }
  async function activate(item: Item) {
    if (opening) return;
    opening = true;
    auto = false;
    generation++;
    $('discoveryError').hidden = true;
    const waiting = window.setTimeout(() => ($('openingDevice').hidden = false), 240);
    screen.inert = true;
    try {
      if (!demo && !preview) await call('Select', item.ID);
      clearInterval(timer);
      complete({ id: item.ID, power: item.Link === '2.4 GHz', theme });
    } catch (e) {
      screen.inert = false;
      opening = false;
      draw(true);
      fail(e);
    } finally {
      screen.inert = false;
      clearTimeout(waiting);
      $('openingDevice').hidden = true;
    }
  }
  async function scan(manual: boolean, initial = false) {
    if (opening || scanning || (!manual && polling)) return;
    const token = ++generation;
    if (manual || initial) {
      $('discoveryError').hidden = true;
      scanning = true;
      draw(manual);
    } else polling = true;
    try {
      const query = demo
        ? Promise.resolve(sample(manual ? 'mixed' : demo))
        : preview
          ? Promise.resolve(sample('mixed'))
          : call<Inventory>('Scan');
      const [next] = await Promise.all([query, manual ? delay(demo ? 2500 : 650) : Promise.resolve()]);
      if (token !== generation || opening) return;
      if (demo && manual) demo = 'mixed';
      const changed = JSON.stringify(next) !== JSON.stringify(state);
      scanning = false;
      state = next;
      if (
        auto &&
        next.Items.length === 1 &&
        next.Items[0].Kind === 'Keyboard' &&
        !document.querySelector('dialog[open]:not(#splash)')
      ) {
        await activate(next.Items[0]);
        return;
      }
      if (next.Items.length) auto = false;
      if (changed || initial || manual) draw(manual || demo === 'three');
      if (changed || failedScan) $('discoveryError').hidden = true;
      failedScan = false;
    } catch (e) {
      if (token === generation) {
        failedScan = true;
        scanning = false;
        draw();
        fail(e);
      }
    } finally {
      if (!manual && !initial) polling = false;
    }
  }
  function cancel() {
    if (!scanning) return;
    generation++;
    scanning = false;
    auto = false;
    draw(true);
  }
  $('connectionHelp').onclick = () => dialog('helpDialog').showModal();
  dialog('helpDialog').oncancel = () => {
    separate.checked = state.Separate;
  };
  dialog('helpDialog').onclose = async () => {
    if (state.Ambiguous && state.Separate !== separate.checked) {
      try {
        await call('SeparateReceiver', separate.checked);
        auto = false;
        await scan(true);
      } catch (e) {
        separate.checked = state.Separate;
        fail(e);
      }
    }
  };
  $('deviceTheme').onclick = () => {
    theme = document.body.classList.toggle('light');
    if (!demo && !preview) rememberTheme(theme);
  };
  $('rescan').onclick = $('findKeyboard').onclick = $('retryScan').onclick = () => void scan(true);
  $('cancelScan').onclick = cancel;
  const keydown = (e: KeyboardEvent) => {
    if (document.querySelector('dialog[open]') || opening || e.repeat) return;
    if (e.key === 'Escape' && scanning) {
      e.preventDefault();
      cancel();
    }
    if (
      e.key === 'Enter' &&
      document.activeElement === document.body &&
      !state.Items.length &&
      !scanning
    ) {
      e.preventDefault();
      void scan(true);
    }
  };
  document.addEventListener('keydown', keydown);
  if (!demo && !preview)
    timer = window.setInterval(() => {
      if (!document.hidden && !document.querySelector('dialog[open]')) void scan(false);
    }, 3000);
  void scan(false, true);
  const selection = await chosen;
  document.removeEventListener('keydown', keydown);
  return selection;
}

export function watchDevice(selection: Selection, canLeave: () => boolean) {
  if (!selection.id || demo || preview) return;
  const pause = dialog('accessPause');
  pause.oncancel = (e) => e.preventDefault();
  let pending = false;
  async function check() {
    if (document.hidden || pending) return;
    pending = true;
    try {
      const issue = await call<string>('AccessIssue');
      if (issue) {
        $('pauseReason').textContent = issue;
        if (!pause.open) pause.showModal();
        return;
      }
      if (pause.open) pause.close();
      if (!canLeave() || document.querySelector('dialog[open]')) return;
      if (
        !(await call<boolean>('Present', selection.id)) &&
        canLeave() &&
        !document.querySelector('dialog[open]')
      )
        allDevices();
    } catch {
      /* A temporary enumeration failure isn't an unplug event. */
    } finally {
      pending = false;
    }
  }
  $('retryAccess').onclick = () => void check();
  document.addEventListener('visibilitychange', check);
  window.setInterval(check, 3000);
}
