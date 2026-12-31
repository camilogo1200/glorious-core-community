import * as T from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
import badgeMark from '../../../../design/splash/mark.svg';
import { profileFinishes } from '../../../frontend/finishes';
import { assemble, barPreview, paint, sideColour, updateLights } from './materials';
import { capsLockBlink, ledLength, previewMoves, sideIndex, sideZ } from './preview';

const $ = (id: string) => document.getElementById(id)!;

import type { LightingViewModel } from './viewmodel';
export function keyboardView(vm: LightingViewModel, verify?: () => Promise<string>) {
  const labels = ['Keys', 'Side lights', 'Badge'];
  let renderer: T.WebGLRenderer,
    scene: T.Scene,
    camera: T.OrthographicCamera | T.PerspectiveCamera,
    frame = 0,
    clock = 0,
    then = 0,
    view = 'orbit',
    yaw = -12,
    tilt = 54;
  let active = false,
    nextEffect = 0;
  const canvas = $('canvas') as HTMLCanvasElement,
    viewport = $('viewport');
  const dots = Array.from(document.querySelectorAll<HTMLElement>('#sidePicker i'));
  const bars = Array.from(
    document.querySelectorAll<HTMLCanvasElement>('#sidePicker canvas'),
    barPreview,
  );
  const lastColours: string[] = [];
  const { sin, cos, PI } = Math,
    rad = PI / 180;
  function updatePreview(ms: number) {
    const blink = capsLockBlink(vm.capsLockSince, ms);
    const pulses = vm.ripples.frame(ms);
    updateLights(vm.display, vm.config.Codes, clock, vm.wave.phase(ms), vm.config.SideCodes, blink, pulses);
    return { blink, pulsing: pulses.length > 0 };
  }
  function draw(ms: number) {
    frame = 0;
    if (!renderer || !scene || !camera || document.hidden || $('lighting').hidden) return;
    if (then) clock += Math.min((ms - then) / 1000, 0.08);
    then = ms;
    const { blink, pulsing } = updatePreview(ms);
    if (vm.zone === 1) {
      for (const drawBar of bars) drawBar();
      dots.forEach((dot, i) => {
        const colour = sideColour(i);
        if (lastColours[i] !== colour) {
          dot.style.backgroundColor = colour;
          lastColours[i] = colour;
        }
      });
    }
    renderer.render(scene, camera);
    // Cap ambient effects near 30 Hz even on a high refresh rate gaming display.
    // Input always goes through invalidate() immediately.
    if (active || pulsing) nextEffect = window.setTimeout(invalidate, Math.max(0, 31 - (performance.now() - ms)));
    // A static or unlit keyboard only needs a frame at the next blink edge.
    else if (blink) nextEffect = window.setTimeout(invalidate, blink.delay);
  }
  function invalidate() {
    window.clearTimeout(nextEffect);
    if (!frame && !document.hidden) frame = requestAnimationFrame(draw);
  }

  let selected = vm.zone;
  function update() {
    selected = vm.zone;
    const display = vm.display;
    const { finish, light } = display;
    const tones = vm.look.length === 5 ? vm.look : profileFinishes[finish];
    (['capTone', 'trim', 'base', 'dial', 'badgeTone'] as const).forEach((k, i) =>
      paint[k].value.set(tones[i]),
    );
    paint.lightMode.value = Number(light);
    active = previewMoves(display);
    if (scene && camera && !$('lighting').hidden) markSelection();
    invalidate();
  }
  const btn = (el: HTMLElement, on: boolean) => {
    el.classList.toggle('active', on);
    el.setAttribute('aria-pressed', String(on));
  };
  function markSelection() {
    const w = viewport.clientWidth,
      h = viewport.clientHeight;
    const tag = $('tag'),
      ring = $('selection').firstElementChild!;
    const project = (v: T.Vector3) => {
      v.project(camera);
      return [((v.x + 1) * w) / 2, ((1 - v.y) * h) / 2];
    };
    if (selected === 1) {
      // Project the two inclined diffusers in clay.glb. A single selection
      // uses the same interval as the corresponding shader sample.
      const outline = (side: number, start: number, end: number) => {
        const point = (z: number) => project(new T.Vector3(side * 8.76, 0.893 - (z - 0.135) * 0.1, z));
        const [x1, y1] = point(start);
        const [x2, y2] = point(end);
        const length = Math.hypot(x2 - x1, y2 - y1) || 1;
        const dx = (5 * (y2 - y1)) / length,
          dy = (5 * (x1 - x2)) / length;
        return `M${x1 + dx},${y1 + dy}L${x2 + dx},${y2 + dy}a5,5 0 0 1 ${-2 * dx},${-2 * dy}L${x1 - dx},${y1 - dy}a5,5 0 0 1 ${2 * dx},${2 * dy}Z`;
      };
      const half = ledLength / 2;
      const path = vm.sideLED
        ? outline(vm.slot < 10 ? -1 : 1, sideZ(vm.slot) - half, sideZ(vm.slot) + half)
        : [-1, 1]
            .filter((side) => view === 'top' || camera.position.x * side >= 0)
            .map((side) => outline(side, sideZ(0) - half, sideZ(9) + half))
            .join(' ');
      ring.setAttribute('d', path);
      tag.hidden = true;
      return;
    }
    if (vm.slot >= 0) {
      const g = (scene.getObjectByName('cap') as T.Mesh).geometry,
        indices = g.attributes.lampData;
      const pts: number[][] = [];
      for (let i = 0; i < indices.count; i++) {
        if (indices.getX(i) !== vm.slot) continue;
        pts.push(project(new T.Vector3().fromBufferAttribute(g.attributes.position, i)));
      }
      if (!pts.length) return;
      const minX = Math.min(...pts.map((p) => p[0])) - 3,
        maxX = Math.max(...pts.map((p) => p[0])) + 3;
      const minY = Math.min(...pts.map((p) => p[1])) - 3,
        maxY = Math.max(...pts.map((p) => p[1])) + 3;
      ring.setAttribute('d', 'M' + minX + ',' + minY + 'H' + maxX + 'V' + maxY + 'H' + minX + 'Z');
      tag.textContent = vm.code.replace(/^Key|^Digit/, '');
      tag.hidden = false;
      tag.style.left = Math.max(6, (minX + maxX - tag.offsetWidth) / 2) + 'px';
      tag.style.top = Math.max(17, minY - 16) + 'px';
      return;
    }
    const anchor =
      selected === 2
        ? project(new T.Vector3(6.35, 1.8, -3.45))
        : project(new T.Vector3(-8.95, 1.42, -0.2));
    ring.setAttribute('d', '');
    tag.textContent = labels[selected];
    tag.hidden = false;
    let x = anchor[0] < w / 2 ? anchor[0] - tag.offsetWidth - 12 : anchor[0] + 12;
    let y = anchor[1];
    if (selected === 2) {
      x = anchor[0] - tag.offsetWidth / 2;
      y -= 33;
    }
    if (selected === 0 && view !== 'top' && Math.abs((((yaw % 360) + 540) % 360) - 180) > 35) {
      tag.hidden = true;
      return;
    }
    tag.style.left = T.MathUtils.clamp(x, 8, w - tag.offsetWidth - 8) + 'px';
    tag.style.top = T.MathUtils.clamp(y, 24, h - 24) + 'px';
  }
  function locate() {
    const w = viewport.clientWidth,
      h = viewport.clientHeight;
    if (!w || !h) return;
    const aspect = w / h;
    const top = view === 'top';
    const projectedDepth = 8.05 * Math.abs(cos(yaw * rad)) + 17.5 * Math.abs(sin(yaw * rad));
    const height = projectedDepth * sin(tilt * rad) + 2.3 * cos(tilt * rad);
    const ratio = top ? Math.max(21.7, aspect * 10.95) : Math.max(24.4, aspect * height * 1.32);
    if (top) {
      camera = new T.OrthographicCamera(
        -ratio / 2,
        ratio / 2,
        ratio / aspect / 2,
        -ratio / aspect / 2,
        0.1,
        180,
      );
      camera.position.set(0, 44, 0.02);
      camera.up.set(0, 0, -1);
      camera.lookAt(0, 0, 0.02);
    } else {
      const d = (ratio * 70) / 36,
        theta = yaw * rad,
        phi = tilt * rad;
      camera = new T.PerspectiveCamera((2 * Math.atan(36 / 140 / aspect)) / rad, aspect, 0.5, 180);
      camera.position.set(d * sin(theta) * cos(phi), 0.92 + d * sin(phi), d * cos(theta) * cos(phi));
      camera.lookAt(0, 0.92, 0);
    }
    camera.setViewOffset(w, h, 0, -Math.round(h * 0.026), w, h);
    camera.updateMatrixWorld();
    if (scene) markSelection();
    invalidate();
  }
  function resize() {
    if (!viewport.clientWidth || !viewport.clientHeight) return;
    renderer.setPixelRatio(Math.min(1.6, devicePixelRatio));
    renderer.setSize(viewport.clientWidth, viewport.clientHeight, false);
    locate();
  }
  function setView(mode: string) {
    view = mode;
    for (const v of ['top', 'orbit']) btn($(v), v === view);
    locate();
  }
  $('top').onclick = () => setView('top');
  $('orbit').onclick = () => setView('orbit');
  $('reset').onclick = () => {
    yaw = -12;
    tilt = 54;
    setView('orbit');
  };
  const hitTester = new T.Raycaster();
  function hit(e: PointerEvent): { zone: number; slot?: number } | undefined {
    const b = canvas.getBoundingClientRect();
    hitTester.setFromCamera(
      new T.Vector2(((e.clientX - b.left) / b.width) * 2 - 1, 1 - ((e.clientY - b.top) / b.height) * 2),
      camera,
    );
    const target = hitTester.intersectObjects(scene.children).find((h) => h.object.name !== 'spill');
    if (!target) return;
    const { point: p, object: o } = target;
    if (
      o.name === 'side' ||
      (Math.abs(p.x) > 8.3 && Math.abs(p.x) < 9.18 && Math.abs(p.z - 0.13) < 2.52)
    )
      return { zone: 1, slot: sideIndex(p.x, p.z) };
    if (o instanceof T.Mesh && target.face && o.userData.zone === 0)
      return { zone: 0, slot: o.geometry.attributes.lampData.getX(target.face.a) };
    if (o.userData.zone !== undefined) return { zone: o.userData.zone };
  }
  let drag: { x: number; y: number; yaw: number; tilt: number; moved: boolean } | null = null,
    lastMiddle = -1000;
  canvas.onpointerdown = (e) => {
    if (!scene || e.button > 1) return;
    e.preventDefault();
    canvas.setPointerCapture(e.pointerId);
    drag = { x: e.clientX, y: e.clientY, yaw, tilt, moved: false };
  };
  canvas.onpointermove = (e) => {
    if (!scene) return;
    if (!drag) {
      canvas.style.cursor = hit(e) != null ? 'pointer' : 'grab';
      return;
    }
    const dx = e.clientX - drag.x,
      dy = e.clientY - drag.y;
    if (!drag.moved && Math.hypot(dx, dy) < 4) return;
    drag.moved = true;
    canvas.style.cursor = 'grabbing';
    yaw = drag.yaw - dx * 0.32;
    tilt = T.MathUtils.clamp(drag.tilt + dy * 0.33, 12, 87);
    document.body.classList.add('dragging');
    $('angle').hidden = false;
    $('angle').textContent = 'Turn ' + Math.round(-yaw % 360) + '°  ·  Tilt ' + Math.round(tilt) + '°';
    setView('orbit');
  };
  function endDrag() {
    document.body.classList.remove('dragging');
    canvas.style.cursor = 'grab';
    $('angle').hidden = true;
    drag = null;
  }
  canvas.onpointerup = (e) => {
    if (!drag) return;
    if (!drag.moved && e.button === 0) {
      const i = hit(e);
      if (i) vm.select(i.zone, i.slot);
    }
    if (!drag.moved && e.button === 1) {
      if (e.timeStamp - lastMiddle < 380) setView('top');
      lastMiddle = e.timeStamp;
    }
    endDrag();
  };
  canvas.onlostpointercapture = canvas.onpointercancel = endDrag;
  canvas.onkeydown = (e) => {
    if (!e.key.startsWith('Arrow')) return;
    e.preventDefault();
    yaw += e.key === 'ArrowLeft' ? -5 : e.key === 'ArrowRight' ? 5 : 0;
    tilt = T.MathUtils.clamp(tilt + (e.key === 'ArrowUp' ? 5 : e.key === 'ArrowDown' ? -5 : 0), 12, 87);
    setView('orbit');
  };
  function checkCapsLock() {
    if (!document.hidden && (!$('lighting').hidden || vm.status.CapsKey)) void vm.refreshCapsLock();
  }
  // Also catch a toggle made in another application while the preview is visible.
  window.setInterval(checkCapsLock, 750);
  window.addEventListener('focus', checkCapsLock);
  document.addEventListener('lighting-visible', checkCapsLock);
  document.addEventListener('keydown', (e) => {
    if (e.code === 'CapsLock' && !e.repeat) checkCapsLock();
  });
  // An input event can arrive before Windows updates the toggle. Recheck
  // on release or a mouse event that disagrees with the last preview.
  document.addEventListener('keyup', (e) => {
    if (e.code === 'CapsLock') checkCapsLock();
  });
  document.addEventListener('pointerdown', (e) => {
    if (e.getModifierState('CapsLock') !== (vm.capsLockSince !== undefined)) checkCapsLock();
  });
  document.addEventListener('visibilitychange', () => {
    then = 0;
    vm.ripples.clear();
    window.clearTimeout(nextEffect);
    cancelAnimationFrame(frame);
    frame = 0;
    if (!document.hidden) {
      checkCapsLock();
      invalidate();
    }
  });
  vm.subscribe(update);
  checkCapsLock();
  async function start() {
    renderer = new T.WebGLRenderer({
      canvas,
      alpha: true,
      antialias: true,
      powerPreference: 'low-power',
    });
    const [gltf, mark] = await Promise.all([
      new GLTFLoader().loadAsync('clay.glb'),
      new T.TextureLoader().loadAsync(badgeMark),
    ]);
    paint.badgeMark.value = mark;
    scene = assemble(gltf.scene);
    resize();
    if (vm.config.Preview && location.search === '?wave=1') setView('top');
    new ResizeObserver(resize).observe(viewport);
    document.addEventListener('lighting-visible', resize);
    $('message').hidden = true;
    updatePreview(performance.now());
    renderer.render(scene, camera);
    if (verify) {
      // Check the actual embedded WebView2 and shaders, even when launched hidden.
      const gl = renderer.getContext(),
        pixels = new Uint8Array(64 * 64 * 4);
      gl.readPixels(
        Math.floor(gl.drawingBufferWidth / 2) - 32,
        Math.floor(gl.drawingBufferHeight / 2) - 32,
        64,
        64,
        gl.RGBA,
        gl.UNSIGNED_BYTE,
        pixels,
      );
      const phase = await verify();
      const ok =
        phase === 'offline' &&
        gl.getError() === gl.NO_ERROR &&
        renderer.info.render.calls === 12 &&
        new Set(pixels).size > 24;
      await fetch(
        '/verify?ok=' +
          (ok ? '1' : '0') +
          '&error=' +
          encodeURIComponent([phase, renderer.info.render.calls, new Set(pixels).size].join(' ')),
      );
    }
    canvas.addEventListener('webglcontextlost', (e) => {
      e.preventDefault();
      $('message').textContent = 'Graphics paused';
      $('message').hidden = false;
    });
    canvas.addEventListener('webglcontextrestored', () => {
      $('message').hidden = true;
      invalidate();
    });
  }
  start().catch((err) => {
    if (location.search === '?verify=1')
      fetch('/verify?ok=0&error=' + encodeURIComponent('render ' + String(err) + ' ' + err?.stack));
    console.error(err);
    $('message').textContent = 'This preview needs WebGL 2. Unable to load the 3D keyboard.';
  });
}
