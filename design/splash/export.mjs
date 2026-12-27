// From the repository root, run "node design/splash/export.mjs" after desktop/npm ci.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
const { chromium } = createRequire(new URL('../../desktop/package.json', import.meta.url))('playwright-core');
const base = import.meta.dirname;
const assets = join(base, '../../desktop/assets/splash');
const exportsDir = join(base, 'exports');
const names = ['Foundry', 'Nocturne', 'Porcelain', 'Spectrum', 'Crystal', 'Assembly'];
for (const dir of [assets, exportsDir]) mkdirSync(dir, { recursive: true });
const browser = await chromium.launch({channel: 'msedge', headless: true});
try {
  const viewport = { width: 1600, height: 1000 };
  const page = await browser.newPage({viewport, deviceScaleFactor: 2.4});
  const markup = readFileSync(join(base, 'composition.html'), 'utf8');
  await page.route('**/*', route => {
    const file = new URL(route.request().url()).pathname.slice(1);
    if (!file) return route.fulfill({contentType: 'text/html', body: markup});
    if (file === 'mark.svg' || /^(art|exports)\/[a-z]+\.png$/.test(file))
      return route.fulfill({path: join(base, file)});
    return route.abort();
  });
  for (const name of names) {
    const id = name.toLowerCase();
    await page.goto('https://splash.local/?design=' + id + '#' + id);
    await page.evaluate(async (id) => {
      const art = new Image();
      art.src = 'art/' + id + '.png';
      await art.decode();
      await document.fonts.ready;
    }, id);
    await page.screenshot({path: join(exportsDir, id + '.png')});
    // Encode the same finished composition for WebView2. Only the gallery needs thumbnails.
    const copies = await page.evaluate(async (id) => {
      const img = new Image();
      img.src = 'exports/' + id + '.png';
      await img.decode();
      if (img.naturalWidth !== 3840 || img.naturalHeight !== 2400) throw Error('Unexpected export size');
      return [3840, 480].map(width => {
        const canvas = document.createElement('canvas');
        canvas.width = width;
        canvas.height = width * 5 / 8;
        const ctx = canvas.getContext('2d');
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        return canvas.toDataURL('image/webp', width === 3840 ? 0.94 : 0.88).split(',')[1];
      });
    }, id);
    for (const [i, data] of copies.entries())
      writeFileSync(join(assets, id + (i ? '-thumb' : '') + '.webp'), Buffer.from(data, 'base64'));
    console.log(name, '3840 × 2400');
  }
  await page.setViewportSize({width: 1600, height: 1728});
  await page.setContent(`<style>
    body {background:#111114;color:#fafafa;margin:0;padding:32px;display:grid;grid-template-columns:1fr 1fr;gap:25px 28px}
    img {width:100%;border-radius:10px;display:block}
    div {font:600 25px/1.3 "Segoe UI";margin:13px 0 8px;display:flex;align-items:baseline;gap:15px}
    span {font:18px Consolas;color:#b1b1b7}
    </style>` + names.map((name, i) =>
      '<section><img src="/exports/' + name.toLowerCase() + '.png"><div><span>0' + (i+1) +
      '</span>' + name + '</div></section>').join(''));
  await page.evaluate(() => Promise.all(Array.from(document.images, img => img.decode())));
  await page.screenshot({path: join(base, 'six-concepts.jpg'), scale: 'css', quality: 94});
} finally {
  await browser.close();
}
