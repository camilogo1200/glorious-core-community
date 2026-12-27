import { hour, type BatteryViewModel } from './viewmodel';
const date = (t: number, days: boolean) =>
  new Date(t).toLocaleString(
    undefined,
    days ? { weekday: 'short', day: 'numeric' } : { hour: 'numeric', minute: '2-digit' },
  );
export function plot(el: HTMLElement, report: BatteryViewModel['report'], mini = false, low = true) {
  const { points, segments, remaining, fresh } = report;
  if (!points.length) {
    el.replaceChildren();
    const empty = document.createElement('p');
    empty.className = 'empty';
    empty.textContent = mini ? 'No charge readings yet' : 'No reliable charge readings in this period';
    el.append(empty);
    return;
  }
  const last = points.at(-1)!;
  const forecast = remaining && fresh?.At === last.At ? remaining : 0;
  const width = mini ? 320 : 760,
    left = mini ? 4 : 44,
    right = width - (mini ? 4 : 35),
    top = mini ? 8 : 38,
    bottom = mini ? 68 : 202;
  const first = points[0].At;
  const windowMs = Math.max(hour, last.At - first);
  const tail = Math.min(forecast * hour, windowMs * 0.55);
  const start = last.At - windowMs,
    end = last.At + tail;
  const x = (at: number) => left + ((at - start) / (end - start)) * (right - left);
  const y = (v: number) => bottom - ((bottom - top) * v) / 100;
  const line = (x1: number, y1: number, x2: number, y2: number, kind: string) =>
    '<line class="' + kind + '" x1="' + x1 + '" y1="' + y1 + '" x2="' + x2 + '" y2="' + y2 + '"/>';
  const text = (v: string, x: number, y: number, a = 'middle') =>
    '<text x="' + x + '" y="' + y + '" text-anchor="' + a + '">' + v + '</text>';
  const height = mini ? 76 : 251;
  const pieces = [
    '<svg viewBox="0 0 ' +
      width +
      ' ' +
      height +
      '" role="img" aria-label="Battery percentage over time">',
  ];
  if (!mini) {
    for (const pct of [0, 50, 100])
      pieces.push(
        line(left, y(pct), right, y(pct), 'grid'),
        text(pct + '%', left - 10, y(pct) + 4, 'end'),
      );
    const days = end - start > 48 * hour;
    for (let i = 0; i <= 4; i++) {
      const t = start + ((end - start) * i) / 4;
      pieces.push(
        line(x(t), top, x(t), bottom, 'grid'),
        text(date(t, days), x(t), bottom + 33, i === 0 ? 'start' : i === 4 ? 'end' : 'middle'),
      );
    }
  }
  if (low) pieces.push(line(left, y(20), right, y(20), 'threshold'));
  for (const s of segments) {
    const a = x(s.a.At),
      b = x(s.b.At),
      v = y(s.a.Level),
      w = y(s.b.Level);
    if (!s.gap)
      pieces.push(
        '<path class="fill" d="M' +
          a +
          ' ' +
          v +
          ' L' +
          b +
          ' ' +
          w +
          ' V' +
          bottom +
          ' H' +
          a +
          ' Z"/>',
      );
    if (!s.gap && s.usb && !mini) pieces.push(line(a, bottom + 9, b, bottom + 9, 'cabled'));
    pieces.push(line(a, v, b, w, s.gap ? 'gap' : 'measured'));
  }
  if (tail)
    pieces.push(
      line(x(last.At), y(last.Level), right, y(last.Level * (1 - tail / (forecast * hour))), 'forecast'),
    );
  if (!mini)
    for (const p of points) {
      pieces.push(
        '<circle class="sample" cx="' +
          x(p.At) +
          '" cy="' +
          y(p.Level) +
          '" r="4"><title>' +
          new Date(p.At).toLocaleString() +
          ' · ' +
          p.Level +
          '%</title></circle>',
      );
    }
  const a = x(last.At),
    b = y(last.Level);
  pieces.push('<circle class="end" cx="' + a + '" cy="' + b + '" r="4"/>');
  if (!mini) {
    const tx = Math.min(right - 1, Math.max(left + 33, a));
    pieces.push(
      '<rect class="marker" x="' + (tx - 30) + '" y="' + (b - 33) + '" width="60" height="23" rx="7"/>',
      text(last.Level + '%', tx, b - 17),
    );
  }
  pieces.push('</svg>');
  el.innerHTML = pieces.join('');
}
