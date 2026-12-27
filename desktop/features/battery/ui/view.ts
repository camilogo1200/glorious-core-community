import { BatteryViewModel, duration, type Options } from './viewmodel';
import { plot } from './chart';
const $ = (id: string) => document.getElementById(id)!;
const button = (id: string) => $(id) as HTMLButtonElement;
function list(id: string, items: [string, string][]) {
  const dl = $(id);
  dl.replaceChildren();
  for (const [k, v] of items) {
    const dt = document.createElement('dt'),
      dd = document.createElement('dd');
    dt.textContent = k;
    dd.textContent = v;
    dl.append(dt, dd);
  }
}
export function battery(model: BatteryViewModel, openReport: () => void) {
  const dialog = $('history') as HTMLDialogElement;
  const table = dialog.querySelector('tbody')!;
  let light = '—',
    lastAlert = '';
  const rate = (v: number | null) => (v === null ? '—' : v.toFixed(1) + '% / h');
  const fields = ['Keep', 'Low', 'Critical', 'Full'] as const;
  function raw() {
    const rows = model.readings;
    $('summary').textContent = model.error || rows.length + ' readings · Local time';
    $('older').hidden = !model.more;
    table.replaceChildren();
    for (const row of rows) {
      const tr = table.insertRow();
      for (const text of [
        new Date(row.At).toLocaleString(),
        row.Link === 'dongle' ? '2.4 GHz' : 'USB',
        row.Level == null ? '—' : row.Reliable ? '~' + row.Level + '%' : row.Level + '% · unverified',
        row.Error || row.Raw,
      ])
        tr.insertCell().textContent = text;
    }
    plot($('historyPlot'), model.report, true);
  }
  function render() {
    button('refreshPower').disabled = model.busy;
    button('clearHistory').disabled = model.busy || !model.readings.length;
    button('older').disabled = model.busy;
    for (const field of fields) {
      const input = $(field.toLowerCase()) as HTMLInputElement;
      input.disabled = model.busy || !model.live;
      input.checked = !!model.live?.Options[field];
    }
    const r = model.report;
    $('batteryError').textContent = model.error;
    $('battery').textContent = r.fresh ? 'Battery · ' + r.level : 'Battery';
    $('battery').title = r.reason;
    $('powerLevel').textContent = $('glanceLevel').textContent = r.level;
    $('powerEstimate').textContent = $('glanceEstimate').textContent = r.estimate;
    $('powerReason').textContent = r.reason;
    $('powerSource').textContent = $('glanceSource').textContent = r.source;
    ($('levelBar') as HTMLProgressElement).value = r.fresh?.Level ?? 0;
    const full = r.full ? duration((r.now - r.full) / 3600000) : 'Unknown';
    const last = r.fresh
      ? new Date(r.fresh.At).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
      : '—';
    list('currentBattery', [
      ['Lights', light],
      ['Since full charge', full],
      ['Last estimate', last],
    ]);
    list('glanceDetails', [
      ['Since full charge', full],
      ['Drain', rate(r.stats.rate)],
      ['Lights', light],
    ]);
    list('usage', [
      ['Wireless drain', rate(r.stats.rate)],
      ['Observed wireless use', duration(r.stats.hours)],
      ['USB connected', duration(r.usbHours)],
    ]);
    list('scenarios', [
      ['Current session', duration(r.remaining)],
      ['Lights off', r.scenario(0)],
      ['Full brightness', r.scenario(100)],
    ]);
    $('rangeNote').textContent =
      model.range === 0 && !r.full
        ? 'No full charge recorded · Available history'
        : r.points.length +
          ' estimates' +
          (r.points.length ? ' · ' + new Date(r.points[0].At).toLocaleDateString() : '');
    plot($('plot'), r, false, model.live?.Options.Low);
    plot($('miniPlot'), r, true, model.live?.Options.Low);
    if (dialog.open) raw();
    const alert = model.live?.Alert;
    if (alert && lastAlert !== alert) {
      $('notice').querySelector('span')!.textContent = alert;
      $('notice').hidden = false;
    }
    lastAlert = alert || '';
  }
  $('dismiss').onclick = () => {
    $('notice').hidden = true;
  };
  const showRaw = () => {
    $('glance').hidePopover();
    raw();
    dialog.showModal();
  };
  $('raw').onclick = $('readings').onclick = showRaw;
  $('openPower').onclick = () => {
    $('glance').hidePopover();
    openReport();
  };
  $('glance').addEventListener('toggle', () => {
    if ($('glance').matches(':popover-open')) render();
  });
  $('refreshPower').onclick = () => void model.load(false, 'refresh');
  $('older').onclick = () => void model.load(true);
  for (const key of fields) {
    const box = $(key.toLowerCase()) as HTMLInputElement;
    box.onchange = () => {
      if (model.live) void model.load(false, { ...model.live.Options, [key]: box.checked } as Options);
    };
  }
  const clear = $('confirmClear') as HTMLDialogElement;
  $('clearHistory').onclick = () => {
    clear.returnValue = '';
    clear.showModal();
  };
  clear.onclose = () => {
    if (clear.returnValue === 'clear') void model.load(false, 'clear');
  };
  const ranges = Array.from($('ranges').querySelectorAll('button'));
  ranges.forEach(
    (b, i) =>
      (b.onclick = () => {
        ranges.forEach((k) => k.classList.toggle('active', k === b));
        model.choose(i);
      }),
  );
  model.subscribe(render);
  void model.load();
  window.setInterval(() => {
    if (!document.hidden && !dialog.open) void model.load();
  }, 60000);
  return (label: string) => {
    light = label;
    for (const selector of ['#currentBattery dd:first-of-type', '#glanceDetails dd:last-of-type']) {
      const field = document.querySelector(selector);
      if (field) field.textContent = label;
    }
  };
}
