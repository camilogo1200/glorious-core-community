import { allDevices, chooseDevice, rememberTheme, watchDevice } from './discovery';
import { setupSplash } from './splash';
import { DeviceViewModel } from '../features/device/ui/viewmodel';
import { WailsDevice } from '../features/device/ui/wails';
import { device } from '../features/device/ui/view';
import { WailsLighting } from '../features/lighting/ui/wails';
import { LightingViewModel } from '../features/lighting/ui/viewmodel';
import { keyboardView } from '../features/lighting/ui/keyboard';
import { bindLighting } from '../features/lighting/ui/view';
import { WailsBattery } from '../features/battery/ui/wails';
import { BatteryViewModel } from '../features/battery/ui/viewmodel';
import { battery } from '../features/battery/ui/view';
import version from '../version.txt';

document.getElementById('appVersion')!.textContent = version.trim();
setupSplash();

async function start() {
  const selection = await chooseDevice();
  const port = new WailsLighting();
  const config = await port.startup();
  const vm = new LightingViewModel(port, config);
  if (selection.theme !== null && selection.theme !== config.State.light) vm.theme();
  document.getElementById('devices')!.hidden = true;
  document.body.classList.remove('choosing');
  bindLighting(vm);
  const history = new WailsBattery();
  const verify =
    location.search === '?verify=1' && vm.config.Preview
      ? async () => {
          await port.edit({ Action: 'finish', Value: 2 });
          await port.edit({ Action: 'colour', Code: 'KeyA', Text: '#00FF00' });
          await port.edit({ Action: 'brightness', Code: 'KeyA', Value: 37 });
          await port.edit({ Action: 'colour', Zone: 1, Code: 'Right10', Text: '#0088CC' });
          const saved = await port.startup();
          if (typeof (await port.capsLock()) !== 'boolean') throw new Error('Caps Lock bridge failed');
          const page = await history.history(0);
          const settings = new WailsDevice();
          const opts = (await history.current()).Options;
          await history.configure({ ...opts, Keep: false });
          await settings.configure({ Name: 'Offline verification', Look: [], Log: true });
          const deviceState = await settings.inspect();
          // Exercise the real bridge with no selected ID, no consent and
          // hardware disabled. A missing binding must fail verification too.
          const refusal = await settings.factoryReset('', false).then(
            () => '',
            (e) => String(e),
          );
          if (!refusal.includes('confirm the loss of onboard profiles'))
            throw new Error('Factory reset guard verification failed: ' + refusal);
          if (
            deviceState.Info.Cable ||
            deviceState.Settings.Name !== 'Offline verification' ||
            (await history.current()).Options.Keep
          )
            throw new Error('Power or Device settings bridge failed');
          await port.dryRun(true);
          await port.edit({ Action: 'brightness', Code: 'KeyA', Value: 85 });
          await port.edit({ Action: 'forget', Zone: 1, Code: 'Right10' });
          const restored = await port.dryRun(false);
          if (
            restored.ActiveKeys.KeyA?.level !== 37 ||
            restored.ActiveSides.Right10?.colour !== '#0088CC'
          )
            throw new Error('Dry run restoration failed');
          if (
            saved.ActiveKeys.KeyA?.level !== 37 ||
            saved.SideCodes.length !== 20 ||
            saved.ActiveSides.Right10?.colour !== '#0088CC' ||
            saved.State.finish !== 2 ||
            page.Readings.length !== 0
          )
            throw new Error('Wails verification failed');
          return saved.Status.Phase;
        }
      : undefined;
  if (!selection.power) keyboardView(vm, verify);
  const usbSelection = selection.power || config.Preview ? '' : selection.id;
  const deviceVM = new DeviceViewModel(new WailsDevice(), usbSelection);
  const batteryVM = new BatteryViewModel(history);
  const $ = (id: string) => document.getElementById(id)!;
  const nav = Array.from(document.querySelectorAll<HTMLButtonElement>('#navigation button'));
  let sleep = false;
  function selectPower(showSleep: boolean) {
    sleep = showSleep;
    $('batteryPage').hidden = $('batteryOptions').hidden = sleep;
    $('sleepPage').hidden = $('sleepOptions').hidden = !sleep;
    $('reportTab').classList.toggle('active', !sleep);
    $('sleepTab').classList.toggle('active', sleep);
    if (sleep) void deviceVM.scan();
    else void batteryVM.load();
  }
  function go(name: string) {
    if (vm.testing) return;
    for (const b of nav) {
      const selected = name === b.dataset.page;
      $(b.dataset.page!).hidden = !selected;
      b.classList.toggle('active', selected);
      b.setAttribute('aria-pressed', String(selected));
    }
    if (name === 'power') selectPower(sleep);
    if (name === 'device') void deviceVM.scan();
    if (name === 'lighting') document.dispatchEvent(new Event('lighting-visible'));
  }
  nav.forEach((b) => (b.onclick = () => go(b.dataset.page!)));
  $('reportTab').onclick = () => selectPower(false);
  $('sleepTab').onclick = () => selectPower(true);
  const updateLight = battery(batteryVM, () => {
    sleep = false;
    go('power');
  });
  vm.subscribe(() => {
    const z = vm.state.zones[0];
    updateLight(vm.dry ? 'Dry run' : z.on && z.level ? z.fx + ' · ' + z.level + '%' : 'Off');
  });
  device(deviceVM, vm, go, allDevices);
  const back = $('discover') as HTMLButtonElement;
  const canLeave = () => !vm.busy && !vm.testing && !vm.dry && !deviceVM.busy && !batteryVM.busy;
  function updateNavigation() {
    back.disabled = !canLeave();
    back.title = vm.dry ? 'Leave dry run to switch devices' : back.disabled ? 'Finishing changes…' : '';
    if (selection.power) {
      ($('connect') as HTMLButtonElement).disabled = back.disabled;
      $('connect').textContent = '2.4 GHz';
      ($('customize') as HTMLButtonElement).disabled = true;
      ($('dryRun') as HTMLInputElement).disabled = true;
    }
  }
  back.onclick = () => {
    if (canLeave()) allDevices();
  };
  vm.subscribe(() => {
    if (!vm.config.Preview && !vm.dry && !vm.saving) rememberTheme(vm.state.light);
    updateNavigation();
  });
  deviceVM.subscribe(updateNavigation);
  batteryVM.subscribe(updateNavigation);
  if (selection.power) {
    for (const el of [
      nav.find((b) => b.dataset.page === 'lighting')!,
      $('sleepTab'),
      $('openLook'),
      $('customize'),
    ]) {
      (el as HTMLButtonElement).disabled = true;
      el.title = 'Connect by USB to use this feature';
    }
    $('keyboardPicker').querySelector('small')!.textContent = 'Power';
    $('connect').title = 'All devices';
    $('connect').onclick = () => back.click();
    go('power');
  }
  await deviceVM.start();
  watchDevice(selection, canLeave);
  if (verify && (!deviceVM.ready || (!batteryVM.live && batteryVM.error)))
    throw new Error('Settings bridge failed');
}
start().catch((err) => {
  document.getElementById('message')!.textContent = String(err);
  if (document.body.classList.contains('choosing')) {
    const error = document.getElementById('discoveryError')!;
    error.querySelector('span')!.textContent = String(err);
    error.hidden = document.getElementById('devices')!.hidden = false;
    document.getElementById('retryScan')!.onclick = allDevices;
  }
  if (location.search === '?verify=1')
    fetch('/verify?ok=0&error=' + encodeURIComponent('startup ' + String(err) + ' ' + err?.stack));
});
