import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { build } from 'esbuild';
import { chromium } from 'playwright-core';
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const codes = Array.from(
  readFileSync('../protocol/perkey.go', 'utf8').matchAll(/\{"(\w+)", \d+\}/g),
  (m) => m[1],
);
assert.equal(codes.length, 80);
const sideCodes = ['Left', 'Right'].flatMap((side) =>
  Array.from({ length: 10 }, (_, i) => side + (i + 1)),
);
const init = {
  State: {
    zones: [
      { on: true, colour: '#FF0000', level: 80, fx: 'Glorious', cycle: true, speed: 50 },
      { on: true, colour: '#FF9F0A', level: 50, fx: 'Static', cycle: false, speed: 50 },
      { on: false, colour: '#FFFFFF', level: 50, fx: 'Static', cycle: false, speed: 50 },
    ],
    light: false,
    finish: 0,
    keys: {},
    sides: {},
  },
  Levels: [0, 20, 40, 60, 80, 100],
};
// Use the real Go controllers, use cases, SQLite and DTOs. This test-only
// process has no HID adapter. Responses are ordered by the JSON stream.
const driver = spawn('go', ['run', './internal/uitest'], {
  stdio: ['pipe', 'pipe', 'inherit'],
  windowsHide: true,
});
const pending = [];
let ended = false;
createInterface({ input: driver.stdout }).on('line', (line) => {
  const { Value, Error: err } = JSON.parse(line);
  const { resolve, reject } = pending.shift();
  if (err) reject(new Error(err));
  else resolve(Value);
});
driver.on('exit', (code) => {
  ended = true;
  for (const op of pending) op.reject(new Error('UI driver exited ' + code));
});
function call(Method, Args) {
  return new Promise((resolve, reject) => {
    if (ended) return reject(new Error('UI driver stopped'));
    pending.push({ resolve, reject });
    driver.stdin.write(JSON.stringify({ Method, Args }) + '\n');
  });
}
const runtime = `const initial=${JSON.stringify(init.State)};
export const Call={async ByName(method,...args) {
  if (method.startsWith('main.Discovery.')) {
    const AccessIssue = sessionStorage.core ? 'Glorious CORE is running. Quit it from the Windows system tray to resume keyboard access.' : '';
    if (method.endsWith('.AccessIssue')) return AccessIssue;
    const devices=JSON.parse(sessionStorage.inventory||'[]');
    if(method.endsWith('.SeparateReceiver')) {
      sessionStorage.split=String(args[0]);
      return;
    }
    if(method.endsWith('.Scan')) {
      if (AccessIssue) return {Items:[],Ambiguous:false,Separate:false,AccessIssue};
      const Ambiguous=!!sessionStorage.ambiguous, Separate=sessionStorage.split==='true';
      const Items=Ambiguous&&!Separate ? devices.slice(0,1) : devices;
      return {Items,Ambiguous,Separate};
    }
    if(method.endsWith('.Present')) return devices.some(item=>item.ID===args[0]);
    if(method.endsWith('.FactoryReset')) {
      if (args[0] !== sessionStorage.selected || args[1] !== true) throw Error('Invalid confirmation');
      sessionStorage.resets = String(Number(sessionStorage.resets || 0) + 1);
      if (sessionStorage.resetFailure) throw Error('USB transfer failed');
      await new Promise(resolve => window.finishReset = resolve);
      return;
    }
    if(method.endsWith('.Select')) {
      if (!devices.some(item=>item.ID===args[0])) throw Error('Device disconnected');
      sessionStorage.selected=args[0];
      return;
    }
  }
  const name=method.split('.').at(-1);
  if (name==='CapsLock') return sessionStorage.capsLock==='on';
  if (name==='Startup') args=[JSON.parse(localStorage.snapshot||'null')||initial, Boolean(localStorage.repair)];
  if(name==='Edit') window.editPending=true;
  try {
    const result=await window.testCall(method,args);
    if(name==='Edit'&&result.Status.Phase!=='dry')localStorage.snapshot=JSON.stringify(result.State);
    return result;
  } finally {
    if(name==='Edit') window.editPending=false;
  }
}};`;
mkdirSync('test-output', { recursive: true });
await build({
  entryPoints: ['features/battery/ui/viewmodel.ts'],
  outfile: 'test-output/battery.mjs',
  bundle: true,
  format: 'esm',
});
const { usage, intervals, cableTime, BatteryViewModel } = await import('./test-output/battery.mjs');
const now = Date.now() - 200;
const readings = Array.from({ length: 8 }, (_, i) => ({
  At: now - i * 300000,
  Link: 'dongle',
  Reliable: true,
  Level: 72 + i,
  Lights: 100,
  Error: '',
}));
assert.equal(cableTime(readings), 0);
const usbOnly = readings.map((row) => ({ ...row, Link: 'cable', Level: null }));
assert.equal(cableTime(usbOnly), 35 / 60);
assert.equal(cableTime([usbOnly[0], usbOnly.at(-1)]), 0);
const points = intervals(readings);
assert.equal(points.segments.length, 7);
assert.equal(Math.round(usage(points.segments).rate), 12);
assert.equal(usage(points.segments, (v) => v === 0).rate, null);
const withUSB = intervals([
  ...readings.slice(0, 3),
  { ...readings[2], Link: 'cable' },
  ...readings.slice(3),
]);
assert.equal(withUSB.segments.filter((s) => s.usb).length, 2);
const unknown = structuredClone(readings);
unknown[2].Level = 0;
assert.ok(intervals(unknown).segments.some((s) => s.gap));
const bm = new BatteryViewModel({});
bm.readings = readings;
bm.live = { Options: { Keep: true }, Latest: readings.slice(0, 1) };
assert.ok(Math.abs(bm.report.remaining - 6) < 0.001);
bm.live.Latest = [{ ...readings[0], Level: 0 }];
assert.equal(bm.report.remaining, null);
assert.equal(bm.report.level, '—');
bm.live.Latest = [];
bm.live.Checked = true;
assert.equal(bm.report.level, '—');
// Check the same light texture that is sampled by the keyboard shader.
await build({
  entryPoints: ['features/lighting/ui/materials.ts'],
  outfile: 'test-output/materials.mjs',
  bundle: true,
  packages: 'external',
  platform: 'node',
  format: 'esm',
});
const { centres, paint, updateLights, placeSideLights, sideColour } =
  await import('./test-output/materials.mjs');
const vSlot = codes.indexOf('KeyV');
// Sample the actual GLB's LED coordinates, including the staggered rows.
const mesh = readFileSync('assets/clay.glb');
const glb = JSON.parse(mesh.toString('utf8', 20, 20 + mesh.readUInt32LE(12)));
for (const node of glb.nodes.filter((n) => n.extras?.part === 'light')) {
  const [x, , z] = node.translation;
  centres[node.extras.slot] = [(x + 8) / 16, (z + 3) / 6];
}
assert.equal(centres.filter(Boolean).length, 80);
placeSideLights();
centres[100] = [0.16, 0.3];
centres[101] = [0.84, 0.3];
async function sampleV(state, t) {
  const projection = await call('gmmkctl/desktop/features/lighting/ui.Controller.Startup', [
    state,
    false,
  ]);
  updateLights(
    { ...projection.State, keys: projection.ActiveKeys, sides: projection.ActiveSides },
    codes,
    t,
    undefined,
    projection.SideCodes,
  );
  return [...paint.lamps.value.image.data.slice(4 * vSlot, 4 * vSlot + 4)];
}
const savedV = { ...init.State.zones[0], fx: 'Static', cycle: false, colour: '#FF00FF', on: false };
const mutedV = { ...init.State, keys: { KeyV: savedV } };
for (const fx of ['Glorious', 'Breathing', 'Wave', 'Static']) {
  const group = structuredClone(init.State);
  group.zones[0].fx = fx;
  for (const t of [0, 1.3]) {
    assert.deepEqual(await sampleV({ ...group, keys: mutedV.keys }, t), await sampleV(group, t), fx);
  }
}
assert.notDeepEqual(await sampleV(mutedV, 0), await sampleV(mutedV, 1.3));
assert.deepEqual(
  await sampleV({ ...init.State, keys: { KeyV: { ...savedV, on: true, level: 0 } } }, 1),
  [0, 0, 0, 0],
);
// Static keys hold both bars at the gradient endpoints. The badge remains independent.
const fixed = structuredClone(init.State);
fixed.zones[0] = { ...fixed.zones[0], fx: 'Static', level: 100, speed: 100, cycle: true };
fixed.zones[1] = { ...init.State.zones[0], level: 100 };
fixed.zones[2] = { on: true, colour: '#FF00FF', level: 80, fx: 'Breathing', cycle: false, speed: 45 };
function lamps(state, time) {
  updateLights(state, codes, time, undefined, sideCodes);
  return [...paint.lamps.value.image.data];
}
const atRest = lamps(fixed, 0);
// Match the observed key colours after converting the shader's linear RGB
// texture back to sRGB. These positions are sampled from the real clay mesh.
function toSRGB(l) {
  return Math.round(255 * (l <= 0.0031308 ? 12.92 * l : 1.055 * Math.pow(l, 1 / 2.4) - 0.055));
}
function keyRGB(samples, code) {
  const i = codes.indexOf(code) * 4;
  assert.ok(i >= 0);
  return samples.slice(i, i + 3).map(toSRGB);
}
for (const [code, want] of Object.entries({
  Escape: [255, 0, 0],
  Digit4: [255, 128, 0],
  Digit7: [0, 255, 0],
  F8: [0, 255, 230],
  F10: [0, 0, 255],
  F12: [105, 0, 255],
  Backspace: [105, 0, 255],
  Enter: [105, 0, 255],
})) {
  const actual = keyRGB(atRest, code);
  assert.ok(
    actual.every((v, i) => Math.abs(v - want[i]) <= 1),
    code + ' ' + actual,
  );
}
// Measured staggered bands in Static. Caps in a band have different X coordinates.
for (const [anchor, ...band] of [
  ['Digit4', 'F3', 'KeyR', 'KeyF', 'KeyV'],
  ['Digit7', 'F6', 'KeyU', 'KeyJ', 'KeyM'],
  ['F8', 'Digit9', 'KeyO', 'KeyL', 'Period', 'AltRight'],
]) {
  for (const code of band) assert.deepEqual(keyRGB(atRest, code), keyRGB(atRest, anchor), code);
}
assert.notDeepEqual(keyRGB(atRest, 'AltLeft'), keyRGB(atRest, 'AltRight'));
assert.ok(atRest.slice(0, 400).every(Number.isFinite));
// The Static gradient stops at the blue-purple band beside the navigation keys.
const rightColumn = ['Delete', 'PageUp', 'PageDown', 'End', 'ArrowRight'];
for (const code of rightColumn) {
  assert.deepEqual(keyRGB(atRest, code), keyRGB(atRest, 'Backspace'), code);
}
// An individual colour on the reference key must never spread to its neighbours.
const editedEdge = lamps({ ...fixed, keys: { Backspace: { ...savedV, on: true } } }, 1);
assert.deepEqual(keyRGB(editedEdge, 'Backspace'), [204, 0, 204]);
for (const code of rightColumn) assert.deepEqual(keyRGB(editedEdge, code), keyRGB(atRest, code));
const staticBars = structuredClone(fixed);
staticBars.zones[1].fx = 'Static';
const barSamples = lamps(staticBars, 0);
assert.deepEqual(lamp(barSamples, 90), lamp(atRest, codes.indexOf('Delete')));
assert.deepEqual(barSamples.slice(0, 320), atRest.slice(0, 320));
const slow = structuredClone(fixed);
slow.zones[0].speed = 0;
assert.deepEqual(lamps(slow, 19).slice(0, 320), atRest.slice(0, 320));
const solid = structuredClone(fixed);
solid.zones[0].cycle = false;
for (const code of codes) assert.deepEqual(keyRGB(lamps(solid, 2), code), [255, 0, 0]);
const wave = structuredClone(fixed);
wave.zones[0].fx = 'Wave';
assert.notDeepEqual(lamps(wave, 0).slice(0, 320), lamps(wave, 1).slice(0, 320));
for (const ts of [1.3, 8, 29.7, 300]) {
  const later = lamps(fixed, ts);
  assert.deepEqual(later.slice(0, 400), atRest.slice(0, 400));
  assert.notDeepEqual(later.slice(400), atRest.slice(400));
}
for (const [start, code] of [
  [80, 'Escape'],
  [90, 'Delete'],
]) {
  for (let i = start; i < start + 10; i++) {
    assert.deepEqual(lamp(atRest, i), lamp(atRest, codes.indexOf(code)));
    assert.deepEqual(lamp(editedEdge, i), lamp(atRest, i));
  }
}
const overriddenEdges = lamps(
  { ...fixed, keys: { Escape: { ...savedV, on: true }, Delete: { ...savedV, on: true } } },
  2,
);
assert.deepEqual(overriddenEdges.slice(320, 400), atRest.slice(320, 400));
const dimBars = structuredClone(fixed);
dimBars.zones[1].level = 50;
for (const slot of [80, 90])
  assert.deepEqual(
    lamp(lamps(dimBars, 2.4), slot),
    lamp(atRest, slot).map((v) => v / 2),
  );
dimBars.zones[1].on = false;
assert.ok(
  lamps(dimBars, 2.4)
    .slice(320, 400)
    .every((v) => v === 0),
);
const blue = structuredClone(solid);
blue.zones[0].colour = '#0000FF';
for (const slot of [80, 90]) assert.deepEqual(lamp(lamps(blue, 2.4), slot), [0, 0, 1, 1]);
const independent = structuredClone(fixed);
independent.zones[1] = { ...independent.zones[1], cycle: false, colour: '#00FF00', fx: 'Static' };
for (const slot of [80, 90]) assert.deepEqual(lamp(lamps(independent, 2.4), slot), [0, 1, 0, 1]);
independent.zones[1].fx = 'Breathing';
assert.notDeepEqual(lamps(independent, 0).slice(320, 400), lamps(independent, 1.3).slice(320, 400));
assert.notDeepEqual(lamps(wave, 0).slice(320, 400), lamps(wave, 1.3).slice(320, 400));
const withV = lamps({ ...fixed, keys: { KeyV: { ...savedV, on: true, level: 100 } } }, 7);
assert.deepEqual(withV.slice(vSlot * 4, vSlot * 4 + 4), [1, 0, 1, 1]);
assert.deepEqual(withV.slice(0, vSlot * 4), atRest.slice(0, vSlot * 4));
assert.deepEqual(withV.slice(vSlot * 4 + 4, 320), atRest.slice(vSlot * 4 + 4, 320));
await build({
  entryPoints: ['features/lighting/ui/wave.ts'],
  bundle: true,
  outfile: 'test-output/wave.mjs',
  platform: 'node',
  format: 'esm',
});
const { WaveClock } = await import('./test-output/wave.mjs');
await build({
  entryPoints: ['features/lighting/ui/preview.ts'],
  bundle: true,
  outfile: 'test-output/preview.mjs',
  platform: 'node',
  format: 'esm',
});
const { capsLockBlink, previewMoves, keyColumns, sideIndex, sideZ, RippleClock } =
  await import('./test-output/preview.mjs');
assert.equal(keyColumns.length, codes.length);
const still = structuredClone(fixed);
still.zones[2].on = false;
assert.equal(previewMoves(still), false);
// With Ripple and the default Glorious bars, only the static badge stays lit at rest.
const ripple = structuredClone(still);
ripple.zones[0] = { ...ripple.zones[0], fx: 'Ripple', colour: '#FF00FF', cycle: false };
ripple.zones[2] = { ...ripple.zones[2], on: true, level: 100, fx: 'Static' };
assert.equal(previewMoves(ripple), false);
const pulses = new RippleClock();
const pulseFrame = (ms, state = ripple) => {
  updateLights(state, codes, 0, undefined, sideCodes, undefined, pulses.frame(ms));
  return [...paint.lamps.value.image.data];
};
const idle = pulseFrame(0);
assert.ok(idle.slice(0, 400).every((v) => v === 0));
assert.deepEqual(lamp(idle, 100), [1, 0, 1, 1]);
const aSlot = codes.indexOf('KeyA');
pulses.press(aSlot, 100);
const first = pulseFrame(100);
assert.deepEqual(lamp(first, aSlot), [1, 0, 1, 1]);
assert.deepEqual(lamp(first, 90), [0, 0, 0, 0]);
const spread = pulseFrame(130);
for (const i of sideCodes.keys()) {
  const [r, g, b] = lamp(spread, 80 + i);
  assert.ok(r > 0 && g === 0 && b === r, sideCodes[i]);
}
assert.deepEqual(spread.slice(400), idle.slice(400));
const multi = structuredClone(ripple);
multi.zones[0].cycle = true;
assert.ok(pulseFrame(130, multi).slice(320, 400).some((v, i) => i % 4 === 1 && v > 0));
const slowRipple = structuredClone(ripple);
slowRipple.zones[0].speed = 0;
assert.deepEqual(lamp(pulseFrame(130, slowRipple), 90), [0, 0, 0, 0]);
const accent = { ...savedV, on: true, colour: '#00FF00', level: 100 };
const customRipple = { ...ripple, sides: { Left1: accent }, keys: { KeyA: accent } };
for (const i of [80, aSlot]) assert.deepEqual(lamp(pulseFrame(130, customRipple), i), [0, 1, 0, 1]);
pulses.press(vSlot, 140);
assert.deepEqual(lamp(pulseFrame(140), vSlot), [1, 0, 1, 1]);
assert.ok(lamp(pulseFrame(140), aSlot)[0] > 0);
assert.deepEqual(pulseFrame(300), idle);
assert.deepEqual(pulses.frame(800), []);
// Recreate the three LEDv104 observations in the texture consumed by both
// the 3D diffuser and desk. Read the individual controls independently.
const alternatingBars = (odd, even) => {
  const state = structuredClone(still);
  state.zones[0] = { ...state.zones[0], colour: '#99BCFF', level: 24, cycle: false };
  for (const [i, code] of sideCodes.entries()) {
    state.sides[code] = { ...savedV, on: true, level: 100, colour: i % 2 ? even : odd };
  }
  return state;
};
const purple = alternatingBars('#FF0000', '#0000FF');
const oddGreen = alternatingBars('#00FF00', '#000000');
const evenGreen = alternatingBars('#000000', '#00FF00');
const width = paint.diffusers.value.image.width;
function blend(state, t = 0) {
  lamps(state, t);
  return [...paint.diffusers.value.image.data];
}
const sample = (bar, i) => lamp(bar, Math.floor(i / 10) * width + (((i % 10) + 0.5) * (width - 1)) / 10);
const mixed = blend(purple);
const odd = blend(oddGreen);
const even = blend(evenGreen);
for (const i of sideCodes.keys()) {
  const [r, g, b] = sample(mixed, i);
  assert.ok(r > 0.25 && b > 0.25 && g === 0 && Math.abs(r + b - 1) < 0.00001);
  if (i % 10 > 0 && i % 10 < 9) assert.ok(Math.abs(r - b) < 0.2);
  const a = sample(odd, i)[1],
    c = sample(even, i)[1];
  assert.ok(a > 0.25 && c > 0.25 && Math.abs(a + c - 1) < 0.00001);
  assert.ok(i % 2 ? c > a + 0.08 : a > c + 0.08, sideCodes[i]);
  assert.equal(sideColour(i), i % 2 ? '#00ff00' : '#000000');
}
const black = alternatingBars('#000000', '#000000');
assert.ok(blend(black).every((v) => v === 0));
// LEDv104 overrides all 20 side samples, even with all zone switches off.
const unlit = structuredClone(still);
for (const zone of unlit.zones) zone.on = false;
assert.equal(previewMoves(unlit), false);
assert.equal(capsLockBlink(undefined, 500), undefined);
assert.deepEqual(capsLockBlink(500, 1499), { red: true, delay: 1 });
assert.deepEqual(capsLockBlink(500, 1500), { red: false, delay: 500 });
assert.deepEqual(capsLockBlink(500, 2000), { red: true, delay: 1000 });
const customCaps = { ...fixed, keys: { CapsLock: { ...savedV, on: true } } };
for (const state of [unlit, purple, wave, fixed, customCaps]) {
  const original = structuredClone(state);
  const normal = lamps(state, 1);
  for (const elapsed of [0, 1000, 1500]) {
    updateLights(state, codes, 1, undefined, sideCodes, capsLockBlink(0, elapsed));
    const pixels = [...paint.lamps.value.image.data];
    const expectedKeys = normal.slice(0, 320);
    expectedKeys.splice(codes.indexOf('CapsLock') * 4, 4, 1, 0, 0, 1);
    assert.deepEqual(pixels.slice(0, 320), expectedKeys);
    assert.deepEqual(pixels.slice(400), normal.slice(400));
    for (const i of sideCodes.keys()) {
      assert.equal(sideColour(i), elapsed === 1000 ? '#000000' : '#bc0000');
      const bar = sample(paint.diffusers.value.image.data, i);
      assert.deepEqual([...bar.slice(0, 3)].map((v) => Math.round(v * 255)), [
        elapsed === 1000 ? 0 : 128, 0, 0,
      ]);
    }
  }
  assert.deepEqual(lamps(state, 1), normal);
  assert.deepEqual(state, original);
}
const one = structuredClone(black);
one.sides.Left10.colour = '#FF0000';
const spot = blend(one);
assert.ok(sample(spot, 9)[0] > sample(spot, 8)[0] && sample(spot, 8)[0] > sample(spot, 7)[0]);
assert.ok(spot.slice(width * 4).every((v) => v === 0));
one.sides.Left10.fx = 'Breathing';
assert.ok(sample(blend(one, 1.7), 9)[0] < sample(spot, 9)[0]);
for (const state of [still, wave]) {
  const raw = lamps(state, 1);
  const bars = blend(state, 1);
  for (let i = 0; i < 20; i++)
    assert.deepEqual(sample(bars, i).slice(0, 3), lamp(raw, 80 + i).slice(0, 3));
}
for (const [i, code] of sideCodes.entries()) {
  assert.equal(sideIndex(i < 10 ? -8.73 : 8.73, sideZ(i)), i);
  for (const group of [fixed, wave]) {
    const before = lamps(group, 0.5);
    const state = { ...group, sides: { [code]: { ...savedV, on: true, level: 100 } } };
    const after = lamps(state, 0.5);
    assert.deepEqual(lamp(after, 80 + i), [1, 0, 1, 1]);
    before.splice(4 * (80 + i), 4, 1, 0, 1, 1);
    assert.deepEqual(after, before, code);
  }
}
assert.ok(previewMoves({ ...still, sides: { Right10: { ...savedV, on: true, fx: 'Breathing' } } }));
assert.equal(previewMoves(fixed), true);
assert.equal(previewMoves(wave), true);
assert.equal(previewMoves({ ...still, keys: { KeyV: { ...savedV, on: true, fx: 'Breathing' } } }), true);
const waveClock = new WaveClock();
waveClock.select(true, 0, 0);
assert.equal(waveClock.seconds, 4.725);
assert.equal(waveClock.hasReference, true);
assert.equal(waveClock.phase(1181.25), 0.25);
assert.equal(waveClock.phase(66150), 0);
const savedClock = new WaveClock({ 0: 4600 });
savedClock.select(true, 0, 0);
assert.equal(savedClock.seconds, 4.725);
for (const now of [3690, 8419, 13185, 17908]) assert.equal(savedClock.mark(now), undefined);
assert.equal(savedClock.seconds, 4.725);
assert.equal(savedClock.phase(17908 + 20 * 4725), 0);
savedClock.useVideo(false, 17908);
assert.equal(savedClock.seconds, 4.6);
savedClock.reset(222);
assert.equal(savedClock.seconds, 4.725);
waveClock.select(true, 50, 100);
for (const now of [500, 4500, 8500, 12500]) waveClock.mark(now);
assert.equal(waveClock.seconds, 4);
assert.equal(waveClock.calibrated, true);
assert.equal(waveClock.phase(12500), 0);
assert.equal(waveClock.phase(13500), 0.25);
assert.equal(waveClock.phase(413500), 0.25);
const atPhase = (p) => {
  updateLights(wave, codes, 0, p, sideCodes);
  return [...paint.lamps.value.image.data];
};
assert.deepEqual(keyRGB(atPhase(0), 'Escape'), [255, 0, 0]);
// Approximate filmed hues from the number row, with Esc red ~840 ms
// into the clip. Round-trip the actual light texture through sRGB.
function hueAt(values, slot) {
  const [r, g, b] = lamp(values, slot).slice(0, 3).map(toSRGB);
  assert.ok(Math.max(r, g, b) - Math.min(r, g, b) > 200);
  return ((Math.atan2(Math.sqrt(3) * (g - b), 2 * r - g - b) * 180) / Math.PI + 360) % 360;
}
function nearHue(values, slot, target, tolerance) {
  const actual = hueAt(values, slot);
  const error = Math.abs(((actual - target + 540) % 360) - 180);
  assert.ok(
    error <= tolerance,
    (codes[slot] ?? 'bar ' + slot) + ' expected hue ' + target + ' got ' + actual,
  );
}
for (const [ms, row] of [
  [0, [270, 247, 243, 225, 209, 192, 177, 175, 152, 127, 81, 38, 30, 354, 306]],
  [1200, [34, 3, 357, 303, 266, 248, 223, 225, 210, 189, 176, 150, 148, 126, 74]],
  [2400, [150, 123, 122, 83, 33, 0, 307, 305, 276, 250, 221, 207, 209, 193, 174]],
]) {
  const values = atPhase(1 + (ms - 840) / 4730);
  row.forEach((h, col) => nearHue(values, codes.indexOf('Backquote') + col, h, 14));
}
const aligned = atPhase(0);
nearHue(aligned, codes.indexOf('Delete'), 34, 4);
nearHue(aligned, codes.indexOf('Digit6'), 212, 5);
nearHue(aligned, codes.indexOf('Digit7'), 209, 5);
nearHue(atPhase(0.125), codes.indexOf('Escape'), 56, 3);
for (const codesInBand of [
  ['Escape', 'Backquote', 'Tab', 'CapsLock', 'ShiftLeft', 'ControlLeft'],
  ['Digit1', 'KeyQ', 'KeyA', 'KeyZ', 'MetaLeft', 'AltLeft'],
  ['F1', 'Digit2', 'KeyW', 'KeyS', 'KeyX'],
  ['Digit4', 'KeyV', 'KeyF', 'F3'],
  ['Digit5', 'Space', 'KeyB', 'KeyG'],
  ['Digit9', 'AltRight', 'KeyL', 'F8'],
  ['Delete', 'PageUp', 'PageDown', 'End', 'ArrowRight'],
]) {
  for (const code of codesInBand)
    assert.deepEqual(keyRGB(aligned, code), keyRGB(aligned, codesInBand[0]));
}
// A red pass moves left to right. Offsets use the upcoming Esc as origin.
for (const [ms, slot] of [
  [-470, 80],
  [-375, codes.indexOf('Delete')],
  [-130, 90],
  [0, codes.indexOf('Escape')],
  [375, codes.indexOf('Digit1')],
  [450, codes.indexOf('Digit2')],
]) {
  nearHue(atPhase(1 + ms / 4730), slot, 0, 2);
}
// Simultaneous recording, slow Wave. Check the red crossings of both
// diffusers against the initial Esc reference without touching the device.
const filmed = structuredClone(wave);
filmed.zones[0].speed = 0;
for (const [ms, slot, hue] of [
  [60466, 90, 0],
  [65199, 90, 0],
  [69931, 90, 0],
  [74633, 90, 0],
  [88430, 80, 0],
  [93162, 80, 0],
  [97891, 80, 0],
  [70000, 90, 9],
  [90000, 80, 144],
]) {
  updateLights(filmed, codes, 0, (ms - 3690) / 4725, sideCodes);
  const values = [...paint.lamps.value.image.data];
  nearHue(values, slot, hue, 8);
  for (let i = slot + 1; i < slot + 10; i++) assert.deepEqual(lamp(values, i), lamp(values, slot));
}
waveClock.select(true, 25, 13000);
assert.equal(waveClock.count, 0);
waveClock.select(true, 50, 14000);
assert.equal(waveClock.seconds, 4);
waveClock.reset(15000);
assert.equal(waveClock.calibrated, false);
for (const values of [atRest, atPhase(0), atPhase(0.25), atPhase(0.75)]) {
  for (const start of [80, 90]) {
    const anchor = values.slice(start * 4, start * 4 + 4);
    for (let i = 1; i < 10; i++)
      assert.deepEqual(values.slice((start + i) * 4, (start + i) * 4 + 4), anchor);
  }
}
function lamp(values, i) {
  return values.slice(4 * i, 4 * i + 4);
}
// The bar colours have their own progression on the shared clock.
nearHue(aligned, 80, 55, 6);
nearHue(aligned, 90, 15, 5);
const whenRightIsOrange = atPhase(1 + (34000 - 33950) / 4730);
nearHue(whenRightIsOrange, 90, 20, 5);
nearHue(whenRightIsOrange, codes.indexOf('Delete'), 46, 10);
for (const p of [0, 0.25, 0.5, 0.75]) {
  const values = atPhase(p);
  assert.ok(values.every(Number.isFinite));
  const edited = structuredClone(wave);
  edited.keys = { Escape: { ...savedV, on: true }, Delete: { ...savedV, on: true } };
  edited.zones[1].level = 50;
  updateLights(edited, codes, 83, p, sideCodes);
  const result = [...paint.lamps.value.image.data];
  for (const slot of [80, 90]) {
    assert.deepEqual(
      lamp(result, slot),
      lamp(values, slot).map((v) => v / 2),
    );
  }
  assert.deepEqual(keyRGB(result, 'Escape'), [204, 0, 204]); // savedV is 80% magenta
}
const noBars = structuredClone(wave);
noBars.zones[1].on = false;
assert.ok(
  lamps(noBars, 1)
    .slice(80 * 4, 100 * 4)
    .every((v) => v === 0),
);
const customBars = structuredClone(wave);
customBars.zones[1] = { ...customBars.zones[1], fx: 'Static', cycle: false, colour: '#00FF00' };
assert.deepEqual(lamp(lamps(customBars, 1), 80), [0, 1, 0, 1]);
assert.deepEqual(lamp(lamps(customBars, 1), 90), [0, 1, 0, 1]);
const browser = await chromium.launch({ channel: 'msedge', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1340, height: 810 } });
  page.setDefaultTimeout(6000);
  await page.exposeFunction('testCall', call);
  const errors = [];
  page.on('console', (m) => {
    if (m.type() === 'error') {
      console.log(m.text());
      errors.push(m.text());
    }
  });
  page.on('pageerror', (err) => {
    console.log(err);
    errors.push(err);
  });
  await page.route('**/*', (r) => {
    const u = new URL(r.request().url()),
      file = u.pathname.slice(1) || 'index.html';
    if (u.hostname !== 'test.local') return r.abort();
    if (file === 'wails/runtime.js') return r.fulfill({ contentType: 'text/javascript', body: runtime });
    if (
      !['index.html', 'bundle.js', 'style.css', 'workspace.css', 'devices.css', 'clay.glb'].includes(
        file,
      ) &&
      !/^(devices|splash)\/[a-z0-9_-]+\.(png|webp)$/i.test(file)
    )
      return r.abort();
    return r.fulfill({ path: resolve('assets', file) });
  });
  // Test launch with an empty device list, then turn off the splash through
  // the actual control for the editor reloads below.
  const splash = page.locator('#splash');
  const splashImage = splash.locator('img');
  const openSplash = page.locator('#devices [data-splash-picker]');
  await page.addInitScript(() => {
    document.addEventListener(
      'load',
      (event) => {
        if (event.target.matches?.('#splash img')) window.splashStart = performance.now();
      },
      true,
    );
    document.addEventListener(
      'close',
      (event) => {
        if (event.target.id === 'splash') window.splashDuration = performance.now() - window.splashStart;
      },
      true,
    );
  });
  await page.goto('https://test.local/?tray=1');
  await page.locator('#rescan').waitFor();
  assert.equal(await page.title(), 'Glorious Core Community');
  assert.equal(await openSplash.locator('strong').textContent(), 'Glorious Core Community');
  assert.equal(
    await page.locator('#appVersion').textContent(),
    readFileSync('version.txt', 'utf8').trim(),
  );
  assert.equal(await splash.isVisible(), false);
  assert.equal(await splashImage.getAttribute('src'), null);
  await page.goto('https://test.local/');
  assert.equal(await splashImage.getAttribute('src'), 'splash/nocturne.webp');
  await splash.waitFor({ state: 'hidden' });
  await page.waitForFunction(() => window.splashDuration > 0);
  const duration = await page.evaluate(() => window.splashDuration);
  assert.ok(duration >= 2950 && duration < 4000, 'Nocturne duration ' + duration + ' ms');
  console.log('Nocturne launch splash visible for ' + Math.round(duration) + ' ms.');
  await openSplash.click();
  const choices = page.locator('#splashChoices input');
  assert.equal(await choices.count(), 6);
  for (const option of await choices.all()) {
    await option.check();
    await page.locator('#splashPreview').click();
    await splash.waitFor();
    const size = await splashImage.evaluate(async (img) => {
      await img.decode();
      return [img.naturalWidth, img.naturalHeight];
    });
    assert.deepEqual(size, [3840, 2400]);
    await page.keyboard.press('Escape');
    await splash.waitFor({ state: 'hidden' });
  }
  await page.locator('#splashSave').click();
  await page.reload();
  assert.equal(await splashImage.getAttribute('src'), 'splash/assembly.webp');
  await splash.click();
  await openSplash.click();
  await page.locator('#splashEnabled').uncheck();
  await page.locator('#splashSave').click();
  const { testDevices } = await import('./test-devices.mjs');
  await testDevices(page);
  await page.goto('https://test.local/?preview=1');
  assert.equal(await splash.isVisible(), false);
  const shot = async (name) => {
    await page.waitForTimeout(150);
    await page.screenshot({ path: 'test-output/' + name + '.png' });
  };
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await shot('lighting');
  await page.mouse.click(484, 320);
  assert.ok(await page.locator('#perKey').isVisible());
  await page.keyboard.press('a');
  assert.equal(await page.locator('#zoneTitle').innerText(), 'A');
  await page.getByRole('button', { name: 'Green', exact: true }).click();
  for (const level of init.Levels) {
    await page.locator('#levels button').getByText(String(level), { exact: true }).click();
    await page.waitForFunction((v) => document.querySelector('#percent').textContent === v + '%', level);
    assert.equal(await page.locator('#percent').textContent(), level + '%');
    assert.equal(
      await page.locator('#rgb').textContent(),
      'RGB · 0  /  ' + Math.round((255 * level) / 100) + '  /  0',
    );
  }
  await page.locator('#brightness').focus();
  await page.keyboard.press('Home');
  for (let i = 0; i < 37; i++) await page.keyboard.press('ArrowRight');
  await page.waitForFunction(() => document.querySelector('#percent').textContent === '37%');
  assert.equal(await page.locator('#percent').textContent(), '37%');
  await page.keyboard.press('q');
  await page.getByRole('button', { name: 'Red', exact: true }).click();
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).keys.KeyQ);
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.keyboard.press('a');
  assert.equal(await page.locator('#percent').textContent(), '37%');
  assert.equal(await page.locator('#hex').textContent(), '#00FF00');
  await shot('key');
  await page.locator('#test').click();
  await page.locator('#match').click();
  await page.locator('#trialName').filter({ hasText: 'Red · 20%' }).waitFor();
  assert.match(await page.locator('#trialName').innerText(), /Red · 20%/);
  await shot('test');
  await page.locator('#stop').click();
  await page.locator('#inherit').click();
  await page.locator('#undo').click();
  await page.waitForFunction(() => !window.editPending);
  assert.equal(await page.locator('#percent').textContent(), '37%');
  const snapshot = async () => {
    await page.waitForFunction(() => !window.editPending);
    return page.evaluate(() => JSON.parse(localStorage.snapshot));
  };
  const zone = (i) => page.locator('#zones .zone button').nth(i);
  const effect = (name) => page.locator('#effects').getByRole('button', { name, exact: true });
  const enable = page.locator('#enable');
  await page.keyboard.press('v');
  assert.equal(await enable.isChecked(), false);
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Glorious');
  await page.getByRole('button', { name: 'Magenta', exact: true }).click();
  await effect('Breathing').click();
  assert.equal((await snapshot()).keys.KeyV.fx, 'Breathing');
  assert.equal((await snapshot()).keys.KeyA.level, 37);
  await enable.uncheck();
  await page.locator('#zoneHint').filter({ hasText: 'Follows Keys · Glorious' }).waitFor();
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Glorious');
  assert.match(await zone(0).innerText(), /2 custom/);
  assert.equal((await snapshot()).keys.KeyV.on, false);
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.keyboard.press('v');
  assert.equal(await enable.isChecked(), false);
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Glorious');
  await shot('v-inherited');
  await enable.check();
  assert.equal((await snapshot()).keys.KeyV.colour, '#FF00FF');
  assert.equal((await snapshot()).keys.KeyV.fx, 'Breathing');
  await enable.uncheck();
  const savedKeys = (await snapshot()).keys;
  await zone(1).click();
  await effect('Breathing').click();
  assert.deepEqual((await snapshot()).keys, savedKeys);
  await zone(0).click();
  await effect('Glorious').click();
  await page.locator('#levels button').getByText('60', { exact: true }).click();
  assert.deepEqual((await snapshot()).keys, savedKeys);
  const beforeEffect = await snapshot();
  await effect('Breathing').click();
  assert.deepEqual((await snapshot()).keys, {});
  assert.equal((await snapshot()).zones[0].fx, 'Breathing');
  assert.deepEqual((await snapshot()).zones.slice(1), beforeEffect.zones.slice(1));
  assert.doesNotMatch(await zone(0).innerText(), /custom/);
  await shot('global-breathing');
  await page.locator('#undo').click();
  assert.deepEqual(await snapshot(), beforeEffect);
  await effect('Breathing').click();
  assert.equal((await snapshot()).zones[0].fx, 'Breathing');
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.keyboard.press('v');
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Breathing');
  assert.equal(await page.locator('#inherit').isDisabled(), true);
  assert.deepEqual((await snapshot()).keys, {});
  await page.locator('#top').click();
  await page.locator('#theme').click();
  await page.getByRole('button', { name: 'Graphite' }).click();
  await page.mouse.click(531, 364);
  assert.ok(await page.locator('#perKey').isVisible());
  await shot('top');

  // Reopen a pre-fix profile while its one-time USB repair is pending.
  const legacy = structuredClone(init.State);
  legacy.zones[0].level = 100;
  legacy.keys = {
    KeyV: { ...savedV, fx: 'Breathing', level: 100 },
    Minus: { ...savedV, colour: '#FF0000', level: 100 },
  };
  await page.evaluate((state) => {
    localStorage.snapshot = JSON.stringify(state);
    localStorage.repair = '1';
  }, legacy);
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.waitForFunction(() =>
    document.querySelector('#metrics').textContent.startsWith('Sent via USB'),
  );
  assert.deepEqual(await snapshot(), legacy);
  await page.keyboard.press('v');
  await enable.check();
  await effect('Static').click();
  await page.keyboard.press('-');
  await enable.check();
  const pair = (await snapshot()).keys;
  assert.equal(pair.KeyV.colour, '#FF00FF');
  assert.equal(pair.Minus.colour, '#FF0000');
  assert.ok(pair.KeyV.on && pair.Minus.on);
  assert.equal(pair.KeyV.fx, 'Static');
  assert.equal(pair.Minus.fx, 'Static');
  await page.keyboard.press('v');
  await enable.uncheck();
  await page.locator('#zoneHint').filter({ hasText: 'Follows Keys · Glorious' }).waitFor();
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Glorious');
  assert.deepEqual((await snapshot()).keys.Minus, pair.Minus);
  await zone(0).click();
  await effect('Breathing').click();
  assert.deepEqual((await snapshot()).keys, {});
  assert.equal((await snapshot()).zones[0].fx, 'Breathing');
  await page.evaluate(() => localStorage.removeItem('repair'));
  await page.locator('#battery').click();
  await page.locator('#raw').click();
  assert.equal(await page.locator('tbody tr').count(), 3);
  assert.equal(
    await page.locator('tbody tr').first().locator('td').nth(2).textContent(),
    '0% · unverified',
  );
  assert.equal(await page.locator('#battery').textContent(), 'Battery');
  await shot('history');
  await page.getByRole('button', { name: 'Close' }).click();
  const nav = (name) => page.locator('[data-page="' + name + '"]');
  const click = (id) => page.locator('#' + id).click();
  const ready = (id) => page.locator('#' + id + ':enabled').waitFor();
  const stateBefore = await snapshot();
  await nav('power').click();
  await ready('keep');
  await shot('power');
  await click('keep');
  await ready('keep');
  assert.equal(await page.isChecked('#keep'), false);
  await click('low');
  await ready('low');
  assert.equal(await page.isChecked('#low'), false);
  await click('keep');
  await ready('keep');
  await click('clearHistory');
  await page.locator('#confirmClear [value=cancel]').click();
  await click('sleepTab');
  await ready('idleTimer');
  assert.equal(await page.inputValue('#deepTimer'), '65535');
  assert.match(await page.innerText('#deepHint'), /No sleep delay is confirmed/);
  await click('wirelessIdle');
  await ready('restoreTimers');
  assert.deepEqual(await page.locator('#timeline span').allTextContents(), ['2 min', '2 min']);
  assert.ok(await page.isDisabled('#wirelessIdle'));
  assert.equal(await page.inputValue('#deepTimer'), '65535');
  assert.match(
    await page.innerText('#previousTimers'),
    /2\.4 GHz · Idle 5 min\s+Bluetooth · Idle 10 min/,
  );
  assert.doesNotMatch(await page.innerText('#previousTimers'), /Deep sleep/);
  await shot('wireless-idle');
  await click('restoreTimers');
  await ready('wirelessIdle');
  assert.deepEqual(await page.locator('#timeline span').allTextContents(), ['5 min', '10 min']);
  await page.selectOption('#idleTimer', '600');
  await ready('restoreTimers');
  assert.equal(await page.inputValue('#idleTimer'), '600');
  await shot('sleep');
  await click('restoreTimers');
  await ready('idleTimer');
  assert.equal(await page.inputValue('#idleTimer'), '300');
  await page.locator('#links button').last().click();
  assert.ok(await page.isDisabled('#deepTimer'));
  await nav('device').click();
  await ready('rename');
  assert.ok(await page.isDisabled('#capsKey'));
  await click('openReset');
  assert.ok(await page.isDisabled('#sendReset'));
  assert.ok(await page.isHidden('#acceptReset'));
  assert.ok(await page.isDisabled('#reapplyLighting'));
  await click('cancelReset');
  await page.locator('#device [data-splash-picker]').click();
  assert.ok(await page.getByRole('radio', { name: 'Assembly' }).isChecked());
  await page.getByRole('radio', { name: 'Nocturne' }).check();
  await click('splashCancel');
  await click('rename');
  await page.fill('#newName', 'On my desk');
  await page.locator('#nameDialog [value=save]').click();
  await page.locator('#modelName').filter({ hasText: 'On my desk' }).waitFor();
  await shot('device');
  await click('customize');
  await page.locator('#lookPresets button').last().click();
  await page.locator('#lookPresets button.chosen').filter({ hasText: 'Punk Red' }).waitFor();
  await shot('look');
  await click('defaultLook');
  await ready('doneLook');
  await click('doneLook');
  await nav('device').click();
  await ready('dryRun');
  await click('dryRun');
  await page.locator('body.dry').waitFor();
  assert.ok(await page.isDisabled('#capsKey'));
  await nav('lighting').click();
  await zone(0).click();
  await effect('Static').click();
  await page.waitForFunction(() => !window.editPending);
  assert.deepEqual(await snapshot(), stateBefore);
  await nav('device').click();
  await ready('dryRun');
  await click('dryRun');
  await page.locator('body:not(.dry)').waitFor();
  await click('lightMode');
  await page.locator('body.light').waitFor();
  await nav('power').click();
  await click('reportTab');
  await ready('low');
  assert.equal(await page.isChecked('#low'), false);
  await page.setViewportSize({ width: 920, height: 585 });
  await shot('power-compact');
  await nav('device').click();
  await ready('rename');
  await shot('device-compact');
  await click('lightMode');
  await page.locator('body:not(.light)').waitFor();
  await click('keyboardPicker');
  await click('openDevice');
  await ready('rename');
  await nav('lighting').click();
  await zone(0).click();
  assert.ok(await effect('Breathing').evaluate((b) => b.classList.contains('active')));
  assert.deepEqual(await snapshot(), stateBefore);
  await shot('compact');
  await page.evaluate((state) => {
    localStorage.snapshot = JSON.stringify(state);
  }, fixed);
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  assert.match(await zone(0).innerText(), /Fixed rainbow/);
  assert.equal(await page.locator('#cycle').innerText(), 'Gradient');
  assert.equal(await page.locator('#speed').isDisabled(), true);
  assert.deepEqual(await snapshot(), fixed);
  await shot('fixed-rainbow');
  await page.setViewportSize({ width: 1340, height: 840 });
  await page.locator('#top').click();
  await shot('fixed-rainbow-top');
  assert.match(await zone(1).innerText(), /Follows Keys/);
  await zone(1).click();
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Fixed rainbow');
  assert.equal(await page.locator('#speed').isDisabled(), true);
  assert.deepEqual(await snapshot(), fixed);
  const sideSwitch = page.getByRole('checkbox', { name: 'Toggle Side lights', exact: true });
  await sideSwitch.uncheck();
  const off = structuredClone(fixed);
  off.zones[1].on = false;
  assert.deepEqual(await snapshot(), off);
  assert.equal(await enable.isChecked(), false);
  assert.match(await zone(1).innerText(), /Off/);
  assert.doesNotMatch(await page.locator('#zoneHint').innerText(), /Follows Keys/);
  await enable.check();
  assert.deepEqual(await snapshot(), fixed);
  assert.ok(await sideSwitch.isChecked());
  assert.match(await zone(1).innerText(), /Follows Keys/);
  await zone(0).click();
  // Queue two edits to different keys and two slider gestures in one
  // browser task, before any async Go response can reach the ViewModel.
  await page.evaluate(() => {
    const key = (code) => document.dispatchEvent(new KeyboardEvent('keydown', { code }));
    const slider = document.querySelector('#brightness');
    const drag = (values) => {
      for (const v of values) {
        slider.value = String(v);
        slider.dispatchEvent(new Event('input'));
      }
      slider.dispatchEvent(new Event('change'));
    };
    key('KeyV');
    document.querySelector('#swatches [aria-label="Magenta"]').click();
    drag([40, 70, 83]);
    key('Minus');
    document.querySelector('#swatches [aria-label="Red"]').click();
    drag([60, 41, 19]);
  });
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).keys.Minus?.level === 19);
  const queued = await snapshot();
  assert.equal(queued.keys.KeyV.level, 83);
  assert.equal(queued.keys.KeyV.colour, '#FF00FF');
  assert.equal(queued.keys.Minus.colour, '#FF0000');
  await page.locator('#undo').click();
  const reverted = await snapshot();
  assert.equal(reverted.keys.Minus.level, queued.zones[0].level);
  assert.deepEqual(reverted.keys.KeyV, queued.keys.KeyV);
  await zone(0).click();
  await effect('Wave').click();
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).zones[0].fx === 'Wave');
  await page.locator('#speed').focus();
  await page.keyboard.press('Home');
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).zones[0].speed === 0);
  await page.locator('#top').click();
  assert.equal(await page.locator('#waveSync, #markRed').count(), 0);
  await page.locator('#finish').getByText('Silver').click();
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).finish === 2);
  await shot('wave');
  const beforeReload = await snapshot();
  // The side tile must target the bars even when the Keys editor has focus.
  await sideSwitch.uncheck();
  const darkBars = structuredClone(beforeReload);
  darkBars.zones[1].on = false;
  assert.deepEqual(await snapshot(), darkBars);
  assert.ok(await enable.isChecked());
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  assert.equal(await sideSwitch.isChecked(), false);
  assert.deepEqual(await snapshot(), darkBars);
  await sideSwitch.check();
  assert.deepEqual(await snapshot(), beforeReload);
  assert.equal(await page.locator('#finish .active').innerText(), 'Silver');
  await shot('silver-3d');
  await effect('Static').click();
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).zones[0].fx === 'Static');
  assert.match(await zone(1).innerText(), /Follows Keys/);
  // One address per numbered button. Key and bar effects reset independently.
  await zone(1).click();
  const leds = page.locator('#sidePicker button');
  assert.equal(await leds.count(), 20);
  const chooseLED = async (i) => {
    await leds.nth(i).click();
    assert.equal(
      await page.locator('#zoneTitle').innerText(),
      (i < 10 ? 'Left' : 'Right') + ' LED ' + (1 + (i % 10)),
    );
  };
  const setLED = async (i, colour) => {
    await chooseLED(i);
    await page.getByRole('button', { name: colour, exact: true }).click();
    await page.waitForFunction(
      (code) => JSON.parse(localStorage.snapshot).sides[code]?.on,
      sideCodes[i],
    );
  };
  await setLED(0, 'Green');
  await setLED(9, 'Blue');
  await setLED(10, 'Amber');
  await setLED(19, 'Magenta');
  await page.locator('#levels button').getByText('60', { exact: true }).click();
  await effect('Breathing').click();
  const four = await snapshot();
  assert.equal(four.sides.Left1.colour, '#00FF00');
  assert.equal(four.sides.Left10.colour, '#0000FF');
  assert.equal(four.sides.Right1.colour, '#FF9F0A');
  assert.equal(four.sides.Right10.level, 60);
  assert.equal(four.sides.Right10.fx, 'Breathing');
  assert.equal(await page.locator('#effects button:visible').count(), 2);
  await shot('side-leds');
  await page.locator('#test').click();
  await page.locator('#match').click();
  await page.locator('#trialName').filter({ hasText: 'Right LED 10 · Red · 20%' }).waitFor();
  await page.locator('#stop').click();
  assert.deepEqual(await snapshot(), four);
  await enable.uncheck();
  assert.equal((await snapshot()).sides.Right10.on, false);
  await enable.check();
  assert.deepEqual(await snapshot(), four);
  await page.locator('#inherit').click();
  assert.equal((await snapshot()).sides.Right10, undefined);
  await page.locator('#undo').click();
  assert.deepEqual(await snapshot(), four);
  await sideSwitch.uncheck();
  await page.locator('#rgb').filter({ hasText: 'Side lights are off' }).waitFor();
  assert.ok(await page.locator('#test').isDisabled());
  await sideSwitch.check();
  assert.deepEqual(await snapshot(), four);
  await page.reload();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.locator('#top').click();
  // Click every position on the actual top-view model.
  const rect = await page.locator('#canvas').boundingBox();
  const scale = rect.width / Math.max(21.7, (rect.width / rect.height) * 10.95);
  for (const i of sideCodes.keys()) {
    await page.mouse.click(
      rect.x + rect.width / 2 + (i < 10 ? -8.7 : 8.7) * scale,
      rect.y + rect.height / 2 + Math.round(rect.height * 0.026) + (sideZ(i) - 0.02) * scale,
    );
    assert.equal(await leds.nth(i).getAttribute('aria-pressed'), 'true', sideCodes[i]);
    if (four.sides[sideCodes[i]]) {
      assert.equal(await page.locator('#hex').innerText(), four.sides[sideCodes[i]].colour);
    } else {
      assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Side lights');
    }
  }
  await chooseLED(0);
  await shot('side-top');
  await page.setViewportSize({ width: 920, height: 585 });
  await page.locator('#theme').click();
  await chooseLED(19);
  await shot('side-compact');
  await page.keyboard.press('a');
  assert.equal(await page.locator('#sidePicker').isVisible(), false);
  await page.getByRole('button', { name: 'Cyan', exact: true }).click();
  await zone(1).click();
  await effect('Wave').click();
  const resetBars = await snapshot();
  assert.deepEqual(resetBars.sides, {});
  assert.equal(resetBars.keys.KeyA.colour, '#00FFFF');
  await page.locator('#undo').click();
  assert.deepEqual((await snapshot()).sides, four.sides);
  // Queue twenty custom colours before the first async edit resolves.
  await page.setViewportSize({ width: 1340, height: 840 });
  await page.locator('#theme').click();
  const spectrum = [
    '#00F0B4',
    '#00DED6',
    '#00C0FF',
    '#0090FF',
    '#0660FF',
    '#483EFF',
    '#7936FF',
    '#A726FF',
    '#D21CE5',
    '#FF10A9',
    '#FFC10A',
    '#FFA008',
    '#FF8108',
    '#FF640A',
    '#FF4218',
    '#FF2538',
    '#FF1655',
    '#FF127A',
    '#FF159E',
    '#FF20CD',
  ];
  await page.evaluate((colours) => {
    const input = document.querySelector('#colour');
    document.querySelectorAll('#sidePicker button').forEach((button, i) => {
      button.click();
      input.value = colours[i];
      input.dispatchEvent(new Event('input'));
      input.dispatchEvent(new Event('change'));
    });
  }, spectrum);
  await page.waitForFunction(() => JSON.parse(localStorage.snapshot).sides.Right10.colour === '#FF20CD');
  const allLEDs = await snapshot();
  assert.deepEqual(
    sideCodes.map((code) => allLEDs.sides[code].colour),
    spectrum,
  );
  await chooseLED(3);
  await page.locator('#test:enabled').waitFor();
  assert.match(await zone(1).innerText(), /20 custom LEDs/);
  await shot('side-spectrum');
  await zone(0).click();
  await effect('Wave').click();
  assert.deepEqual((await snapshot()).sides, allLEDs.sides);
  for (const [name, state] of [
    ['purple', purple],
    ['green-odd', oddGreen],
    ['green-even', evenGreen],
  ]) {
    await page.evaluate((st) => {
      localStorage.snapshot = JSON.stringify(st);
    }, state);
    await page.reload();
    await page.locator('#message').waitFor({ state: 'hidden' });
    await zone(1).click();
    const strips = page.locator('#sidePicker canvas');
    await strips.first().waitFor();
    await page.waitForFunction(
      () =>
        document.querySelector('#leftLEDs canvas').getContext('2d').getImageData(0, 0, 1, 1).data[3] ===
        255,
    );
    const rendered = await strips.evaluateAll((items) =>
      items.map((canvas) =>
        Array.from(canvas.getContext('2d').getImageData(0, 0, 1, canvas.height).data),
      ),
    );
    const expected = blend(state);
    for (const [i, code] of sideCodes.entries()) {
      const pixel = lamp(rendered[Math.floor(i / 10)], (((i % 10) + 0.5) * (width - 1)) / 10);
      assert.deepEqual(pixel.slice(0, 3), sample(expected, i).slice(0, 3).map(toSRGB), code);
    }
    const strip = await strips.first().boundingBox();
    await page.mouse.click(strip.x + strip.width / 2, strip.y + strip.height * 0.35);
    assert.equal(await page.locator('#zoneTitle').innerText(), 'Left LED 4');
    assert.equal(await page.locator('#hex').innerText(), state.sides.Left4.colour);
    assert.deepEqual(await snapshot(), state);
    await shot('blend-' + name);
    if (name === 'purple') {
      await page.mouse.move(480, 330);
      await page.mouse.down();
      await page.mouse.move(600, 247, { steps: 8 });
      await page.mouse.up();
      await shot('blend-orbit');
    }
  }
  // Start with Caps Lock already on. The still scene must blink without
  // any mouse, keyboard or editor events, then notice an external toggle.
  await page.evaluate((state) => {
    localStorage.snapshot = JSON.stringify(state);
    sessionStorage.capsLock = 'on';
  }, unlit);
  await page.reload();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await zone(1).click();
  await click('top');
  const waitForBars = (red) =>
    page.waitForFunction((r) => {
      const dots = document.querySelectorAll('#sidePicker i');
      return (
        dots.length === 20 &&
        [...dots].every((dot) => dot.style.backgroundColor === 'rgb(' + r + ', 0, 0)')
      );
    }, red);
  await waitForBars(188);
  await waitForBars(0);
  await shot('caps-lock-key');
  await waitForBars(188);
  await shot('caps-lock');
  assert.match(await page.locator('#hint').innerText(), /Caps Lock is on/);
  assert.equal(await sideSwitch.isChecked(), false);
  assert.equal(await page.locator('#master').isChecked(), false);
  await page.evaluate(() => sessionStorage.removeItem('capsLock'));
  await page.locator('#hint').filter({ hasText: 'Turn on Side lights' }).waitFor();
  await waitForBars(0);
  await zone(0).click();
  await click('orbit');
  await page.evaluate(() => {
    sessionStorage.capsLock = 'on';
    window.dispatchEvent(new Event('focus'));
  });
  await page.locator('#hint').filter({ hasText: 'Caps Lock is on' }).waitFor();
  await shot('caps-lock-3d');
  await page.evaluate(() => {
    document.dispatchEvent(new KeyboardEvent('keydown', { code: 'CapsLock' }));
  });
  assert.equal(await page.locator('#zoneHint').innerText(), 'Caps Lock on · steady red');
  await shot('caps-lock-selected');
  await page.evaluate(() => sessionStorage.removeItem('capsLock'));
  await page.locator('#hint').filter({ hasText: 'Drag to orbit' }).waitFor();
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Off');
  // Mouse and key-release events request a fresh Windows reading. A click
  // by itself must never manufacture a lock change.
  await page.evaluate(() => {
    sessionStorage.capsLock = 'on';
    document.dispatchEvent(new PointerEvent('pointerdown', { modifierCapsLock: true }));
  });
  await page.locator('#zoneHint').filter({ hasText: 'Caps Lock on' }).waitFor();
  await page.evaluate(() => {
    sessionStorage.removeItem('capsLock');
    document.dispatchEvent(new KeyboardEvent('keyup', { code: 'CapsLock' }));
  });
  await page.locator('#zoneHint').filter({ hasText: 'Follows Keys' }).waitFor();
  assert.deepEqual(await snapshot(), unlit);
  assert.equal(await page.locator('#undo').isDisabled(), true);
  // Freeze the preview clock to inspect even the fastest Ripple mid-press.
  await page.clock.install();
  await page.evaluate((state) => {
    localStorage.snapshot = JSON.stringify(state);
  }, ripple);
  await page.reload();
  await page.locator('#lighting').waitFor();
  await page.locator('#message').waitFor({ state: 'hidden' });
  await page.locator('#master').uncheck();
  await page.waitForFunction(() => !window.editPending);
  await page.locator('#master').check();
  assert.deepEqual(await snapshot(), ripple);
  assert.match(await zone(1).innerText(), /Follows Keys/);
  assert.match(await page.locator('#hint').innerText(), /preview Ripple/);
  await zone(1).click();
  assert.equal(await page.locator('#zoneHint').innerText(), 'Follows Keys · Ripple');
  assert.equal(await page.locator('#speedLabel').innerText(), 'Uses Keys speed');
  await waitForBars(0);
  await page.clock.pauseAt(new Date(Date.now() + 2000));
  await shot('ripple-idle');
  await page.keyboard.press('a');
  assert.equal(await page.locator('#zoneTitle').innerText(), 'A');
  await zone(1).evaluate((b) => b.click());
  await page.clock.runFor(60);
  const colours = await page.locator('#sidePicker i').evaluateAll((dots) =>
    dots.map((dot) => dot.style.backgroundColor),
  );
  assert.equal(colours.length, 20);
  for (const colour of colours) assert.match(colour, /^rgb\(([1-9]\d*), 0, \1\)$/);
  await shot('ripple-press');
  await page.clock.runFor(700);
  await waitForBars(0);
  assert.deepEqual(await snapshot(), ripple);
  assert.deepEqual(errors, []);
  console.log(
    'Keyboard, brightness, independent keys, inheritance, shader, global effect reset, undo, reload, trial, restore, theme, battery estimates, history, sleep, device preferences, dry run, compact display, queued multi-key edits, Wave timing, edge colours and all 20 side LEDs passed.',
  );
} finally {
  driver.stdin.end();
  await browser.close();
}
