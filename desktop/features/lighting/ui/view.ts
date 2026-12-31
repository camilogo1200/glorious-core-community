import type { LightingViewModel } from './viewmodel';
import { hasRipple } from './preview';

const labels = ['Keys', 'Side lights', 'Badge'];
const hints = ['Key backlight', 'Left and right bars', 'Badge strip'];
const names = ['Red', 'Green', 'Blue', 'Yellow', 'Cyan', 'Magenta', 'White', 'Amber'];
const effects = ['Static', 'Breathing', 'Wave', 'Spiral', 'Ripple', 'Rainbow', 'Glorious'];
const $ = (id: string) => document.getElementById(id)!;
const input = (id: string) => $(id) as HTMLInputElement;
const button = (id: string) => $(id) as HTMLButtonElement;
const press = (b: Element, v: boolean) => {
  b.classList.toggle('active', v);
  b.setAttribute('aria-pressed', String(v));
};
const keyName = (code: string) =>
  code
    .replace(/^(Left|Right)(\d+)$/, '$1 LED $2')
    .replace(/^Key|^Digit/, '')
    .replace(/(Left|Right)$/, ' $1');
function add(id: string, label: string, fn: () => void) {
  const b = document.createElement('button');
  b.textContent = label;
  b.onclick = fn;
  $(id).append(b);
  return b;
}
export function bindLighting(vm: LightingViewModel) {
  const { Palette, Levels, Codes, SideCodes } = vm.config;
  $('sidePicker')
    .querySelectorAll('canvas')
    .forEach((bar, side) => {
      bar.onclick = (e) => {
        const position = Math.floor((10 * e.offsetY) / bar.clientHeight);
        vm.select(1, 10 * side + Math.max(0, Math.min(9, position)));
      };
    });
  const sideButtons = SideCodes.map((code, i) => {
    const b = add(i < 10 ? 'leftLEDs' : 'rightLEDs', String((i % 10) + 1), () => vm.select(1, i));
    b.setAttribute('aria-label', keyName(code));
    b.append(document.createElement('i'));
    return b;
  });
  const setColour = (colour: string, continuous = false) =>
    vm.change({ Action: 'colour', Text: colour }, continuous);
  labels.forEach((title, i) => {
    const tile = document.createElement('div');
    tile.className = 'zone';
    tile.innerHTML =
      '<button><span class="dot"></span><span><strong>' +
      title +
      '</strong><small></small></span></button><input type="checkbox" aria-label="Toggle ' +
      title +
      '">';
    tile.querySelector('button')!.onclick = () => vm.select(i);
    const toggle = tile.querySelector('input')!;
    toggle.onchange = () => vm.zonePower(i, toggle.checked);
    $('zones').append(tile);
  });
  input('master').onchange = () => vm.power(input('master').checked);
  input('enable').onchange = () => vm.change({ Action: 'enable', Enabled: input('enable').checked });
  $('undo').onclick = () => vm.undo();
  $('inherit').onclick = () => vm.change({ Action: 'forget' });
  $('cycle').onclick = () => vm.change({ Action: 'cycle' });
  $('theme').onclick = () => vm.theme();
  $('connect').onclick = () => vm.reconnect();
  Palette.forEach((c, i) => {
    const b = add('swatches', '', () => setColour(c));
    b.title = names[i];
    b.setAttribute('aria-label', names[i]);
    b.style.background = c;
  });
  Levels.forEach((v) => add('levels', v + '', () => vm.change({ Action: 'brightness', Value: v })));
  effects.forEach((fx) => add('effects', fx, () => vm.change({ Action: 'effect', Text: fx })));
  for (const id of ['brightness', 'colour', 'speed']) {
    const el = input(id);
    let editing = false;
    el.oninput = () => {
      if (id === 'colour') setColour(el.value.toUpperCase(), editing);
      else vm.change({ Action: id === 'speed' ? 'speed' : 'brightness', Value: +el.value }, editing);
      editing = true;
    };
    el.onchange = el.onblur = () => {
      editing = false;
    };
  }
  Array.from($('finish').children).forEach((b, i) => b.addEventListener('click', () => vm.finish(i)));
  $('test').onclick = () => vm.test();
  $('stop').onclick = () => vm.end();
  for (const id of ['match', 'dark', 'neighbour', 'other']) {
    $(id).onclick = () => vm.observe(id, id === 'other' ? input('observed').value : '');
  }
  // Only while this window is focused. Never register a system keyboard hook.
  document.addEventListener('keydown', (e) => {
    if (
      $('lighting').hidden ||
      !$('lookEditor').hidden ||
      document.querySelector(':popover-open') ||
      vm.testing ||
      e.defaultPrevented ||
      e.repeat ||
      e.metaKey ||
      e.ctrlKey ||
      e.altKey ||
      document.querySelector('dialog[open]')
    )
      return;
    if (
      e.target instanceof HTMLInputElement &&
      [
        'ArrowLeft',
        'ArrowRight',
        'ArrowUp',
        'ArrowDown',
        'Space',
        'Enter',
        'Home',
        'End',
        'PageUp',
        'PageDown',
      ].includes(e.code)
    )
      return;
    if (e.target instanceof HTMLButtonElement && ['Space', 'Enter'].includes(e.code)) return;
    if (e.code === 'Tab' || e.code === 'F5' || e.code === 'F12') return;
    const slot = Codes.indexOf(e.code);
    if (slot < 0) return;
    e.preventDefault();
    vm.pressKey(slot);
  });
  vm.subscribe(() => {
    const { zones, light, finish, keys, sides } = vm.state;
    const z = vm.current,
      single = vm.slot >= 0;
    const inheriting = single && !z.on;
    const saved = (vm.sideLED ? sides : keys)[vm.code];
    const barsOff = !zones[1].on || zones[1].level === 0;
    const customCount = [keys, sides].map((items) => Object.values(items).filter((k) => k.on).length);
    const allSidesCustom = customCount[1] === SideCodes.length;
    const linkedBars = vm.barsInheritEffect && !allSidesCustom;
    $('sidePicker').hidden = vm.zone !== 1;
    $('sidePicker').inert = vm.testing;
    const hint = $('hint');
    if (vm.capsLockSince !== undefined)
      hint.textContent = 'Caps Lock is on. The preview shows a steady red key and blinking side bars.';
    else if (vm.zone === 1 && barsOff) hint.textContent = 'Turn on Side lights above 0% to see your colours.';
    else if (vm.zone === 1 && !single && Object.keys(sides).length)
      hint.textContent = 'Changing the side effect clears individual colours. You can undo this.';
    else if (hasRipple(zones[0]) && (vm.zone === 0 || (vm.zone === 1 && linkedBars)))
      hint.textContent = zones[0].cycle
        ? 'Press a key to preview Ripple. The light fades between presses.'
        : 'Press a key to preview Ripple. For more colours, turn on Cycle under Keys.';
    else if (vm.zone === 1) hint.textContent = 'Dots show individual LED colours. The strips show how they blend.';
    else hint.textContent = 'Drag to orbit. Click a key or side light, or press a key to edit it.';
    sideButtons.forEach((b, i) => {
      const code = SideCodes[i],
        led = sides[code];
      press(b, vm.sideLED && vm.slot === i);
      b.classList.toggle('custom', !!led?.on);
      b.title =
        keyName(code) + ' · ' + (led?.on ? led.colour + ' · ' + led.level + '%' : 'Follows Side lights');
    });
    const profile = vm.status.Profile + 1,
      phase = vm.status.Phase;
    document.body.classList.toggle('light', light);
    document.querySelector('.identity small')!.textContent =
      (vm.dry ? 'Dry run · ' : '') + 'Profile ' + profile;
    $('connect').textContent = vm.dry
      ? 'Dry run'
      : vm.config.Preview
        ? 'Preview only'
        : phase === 'offline' || phase === 'failed'
          ? 'Reconnect USB'
          : 'USB cable';
    button('connect').disabled =
      vm.config.Preview || vm.testing || vm.busy || !['offline', 'failed'].includes(phase);
    const stateText = {
      dry: 'Dry run · Edits are temporary · No USB writes',
      loaded: 'Local settings · lighting unverified',
      pending: 'Saving changes…',
      sending: 'Sending lighting…',
      sent: 'Sent via USB · lighting unverified',
      offline: vm.config.Preview ? 'Local preview · no USB writes' : 'Saved locally · connect by USB',
      failed: 'Saved locally · USB failed, reconnect',
    };
    $('metrics').textContent = vm.error || (vm.saving ? 'Saving…' : stateText[phase]);
    $('metrics').title = vm.status.Error || vm.error;
    for (const [i, zone] of zones.entries()) {
      const el = $('zones').children[i];
      const linked = i === 1 && linkedBars;
      const pattern = linked ? zones[0] : zone;
      const rainbow = pattern.cycle || pattern.fx === 'Rainbow';
      el.classList.toggle('selected', i === vm.zone);
      el.querySelector('button')!.setAttribute('aria-pressed', String(i === vm.zone));
      el.querySelector('input')!.checked = zone.on;
      const dot = el.querySelector<HTMLElement>('.dot')!;
      dot.classList.toggle('rainbow', rainbow && zone.on);
      dot.style.backgroundColor = !zone.on ? 'transparent' : rainbow ? '' : pattern.colour;
      dot.style.border = zone.on ? '' : '1.5px solid var(--sub)';
      const desc = linked
        ? 'Follows Keys'
        : zone.fx !== 'Static'
          ? zone.fx
          : zone.cycle
            ? 'Fixed rainbow'
            : (names[Palette.indexOf(zone.colour)] ?? zone.colour);
      const summary = el.querySelector('small')!;
      if (!zone.on) summary.textContent = 'Off';
      else if (i === 1 && barsOff) summary.textContent = 'Off · 0%';
      else if (i === 1 && allSidesCustom) summary.textContent = '20 custom LEDs';
      else if (customCount[i]) summary.textContent = customCount[i] + ' custom · ' + desc;
      else summary.textContent = desc + ' · ' + zone.level + '%';
    }
    $('zoneTitle').textContent = single ? keyName(vm.code) : labels[vm.zone];
    const capsSelected = vm.code === 'CapsLock' && vm.capsLockSince !== undefined;
    const backlight = zones[0];
    const effect =
      !backlight.on || !backlight.level
        ? 'Off'
        : backlight.fx === 'Static' && backlight.cycle
          ? 'Fixed rainbow'
          : backlight.fx;
    const linkedSide = vm.zone === 1 && !single && linkedBars;
    $('zoneHint').textContent =
      vm.sideLED && inheriting
        ? 'Follows Side lights'
        : inheriting || linkedSide
          ? 'Follows Keys · ' + effect
          : single
            ? 'Individual colour'
            : hints[vm.zone];
    if (capsSelected) $('zoneHint').textContent = 'Caps Lock on · steady red';
    const toggle = input('enable');
    const label = single ? 'Individual colour for ' + keyName(vm.code) : 'Enable ' + labels[vm.zone];
    toggle.setAttribute('aria-label', label);
    toggle.title = vm.sideLED
      ? 'Turn off to follow Side lights'
      : single
        ? 'Turn off to follow the key backlight'
        : label;
    input('master').checked = zones.some((a) => a.on);
    toggle.checked = z.on;
    if (!vm.saving || document.activeElement !== input('brightness'))
      input('brightness').value = String(z.level);
    $('percent').textContent = z.level + '%';
    if (!vm.saving || document.activeElement !== input('speed')) input('speed').value = String(z.speed);
    const fixed = z.fx === 'Static';
    const fixedSpeed = fixed || linkedSide;
    input('speed').disabled = fixedSpeed;
    $('speedCard').hidden = vm.individual;
    $('speedCard').classList.toggle('dim', fixedSpeed);
    $('speedLabel').textContent =
      linkedSide && effect === 'Ripple' ? 'Uses Keys speed' : fixedSpeed ? 'Not used by Static' : z.speed + '%';
    for (const el of [input('brightness'), input('speed')]) el.style.setProperty('--p', el.value + '%');
    input('colour').value = z.colour;
    $('multiLabel').textContent = fixed ? 'Gradient' : 'Cycle';
    $('cycle').title = fixed ? 'Use a fixed rainbow gradient' : 'Cycle through colours';
    $('hex').textContent = fixed && z.cycle ? 'Custom' : z.colour;
    const rgb = z.colour
      .slice(1)
      .match(/../g)!
      .map((c) => Math.round((parseInt(c, 16) * (z.on ? z.level : 0)) / 100));
    $('rgb').textContent = inheriting
      ? saved
        ? 'Individual colour saved · switch on to restore'
        : 'Choose a colour to customise this ' + (vm.sideLED ? 'LED' : 'key')
      : vm.individual
        ? vm.sideLED && barsOff
          ? 'Side lights are off'
          : single && vm.zone === 0 && !zones[0].on
            ? 'Key backlight is off'
            : 'RGB · ' + rgb.join('  /  ')
        : 'Device brightness · ' + (z.on ? 5 * Math.ceil(z.level / 5) : 0) + '%';
    button('undo').disabled = !vm.canUndo || vm.testing;
    $('cycle').hidden = vm.individual;
    press($('cycle'), z.cycle);
    Array.from($('swatches').children).forEach((b, i) => {
      const selected = !inheriting && !z.cycle && Palette[i] === z.colour;
      b.classList.toggle('chosen', selected);
      b.setAttribute('aria-pressed', String(selected));
    });
    Array.from($('levels').children).forEach((b, i) => press(b, !inheriting && z.level === Levels[i]));
    Array.from($('effects').children).forEach((b, i) => {
      (b as HTMLElement).hidden = vm.individual && i > 1;
      press(b, !inheriting && effects[i] === z.fx);
    });
    Array.from($('finish').children).forEach((b, i) => press(b, finish === i));
    $('perKey').hidden = !single;
    button('inherit').disabled = !saved;
    button('inherit').textContent =
      inheriting && saved ? 'Forget saved colour' : vm.sideLED ? 'Use side lights' : 'Use key backlight';
    const masked = vm.sideLED ? barsOff : !zones[0].on;
    button('test').disabled = vm.busy || masked || !['sent', 'loaded'].includes(phase);
    $('testHint').textContent =
      phase === 'offline' || phase === 'failed'
        ? 'USB required to test LEDs.'
        : masked
          ? vm.sideLED
            ? 'Turn on Side lights above 0% to test.'
            : 'Turn on Keys to test.'
          : '8 colours · 6 levels each. Stop to restore.';
    $('editor').hidden = vm.testing || !$('lookEditor').hidden;
    for (const id of ['navigation', 'keyboardPicker', 'battery']) $(id).inert = vm.testing;
    $('diagnostic').hidden = !vm.testing;
    $('theme').inert = vm.testing;
    for (const id of ['zones', 'master', 'undo']) $(id).inert = vm.testing || !$('lookEditor').hidden;
    if (vm.trial) {
      const t = vm.trial;
      $('trialName').textContent =
        keyName(t.Code) + ' · ' + names[Palette.indexOf(t.Colour)] + ' · ' + t.Level + '%';
      $('trialText').textContent =
        vm.error ||
        (vm.ready
          ? 'Step ' +
            (vm.point + 1) +
            ' of ' +
            Palette.length * Levels.length +
            (vm.sideLED ? '. Compare the side LED.' : '. Compare the physical key.')
          : 'Sending test…');
      for (const id of ['match', 'other', 'neighbour', 'dark'])
        button(id).disabled = vm.sending || !vm.ready;
      button('stop').disabled = vm.sending;
    }
  });
}
