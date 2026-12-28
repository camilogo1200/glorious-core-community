import assert from 'node:assert/strict';

// Exercise the production DOM and editor with a changing HID inventory.
// The desktop test runner supplies the same Go controllers as the editor tests.
export async function testDevices(page) {
  const original = page.viewportSize();
  const visit = (params) => page.goto('https://test.local/' + params);
  const el = (selector) => page.locator(selector);
  const click = (selector) => el(selector).click();
  const cards = el('.device-choice');
  const shot = async (name) => {
    await page.evaluate(async () => {
      await document.fonts.ready;
      await Promise.all(
        Array.from(document.images)
          .filter((i) => i.offsetWidth)
          .map((i) => i.decode()),
      );
    });
    await page.mouse.move(1, 1);
    await page.waitForTimeout(180);
    await page.screenshot({ path: 'test-output/devices-' + name + '.png' });
  };
  const inventory = (items) =>
    page.evaluate((list) => {
      sessionStorage.inventory = JSON.stringify(list);
    }, items);
  await page.setViewportSize({ width: 1440, height: 900 });
  for (const state of ['empty', 'mixed', 'pair', 'mouse', 'three']) {
    await visit('?demo=' + state);
    await el(state === 'empty' ? '#rescan' : '#deviceList').waitFor();
    const count = { empty: 0, mixed: 2, pair: 2, mouse: 1, three: 3 }[state];
    assert.equal(await cards.count(), count);
    if (count) assert.equal(await el('#deviceCount').innerText(), count + ' connected');
    assert.equal(await el('#missingKeyboard').isVisible(), state === 'mouse');
    await shot(state);
    await click('#deviceTheme');
    await shot(state + '-light');
    await click('#deviceTheme');
    if (state === 'empty') {
      await click('#connectionHelp');
      await click('#manualRecovery summary');
      assert.match(await el('#manualRecovery p').innerText(), /Fn \+ Esc.*F1 \+ F3 \+ F5.*10 seconds/);
      await shot('help');
      await page.keyboard.press('Escape');
      assert.equal(await el('#connectionHelp:focus').count(), 1);
      await click('#rescan');
      await el('#cancelScan').waitFor();
      await shot('search');
      await page.keyboard.press('Escape');
      await el('#rescan').waitFor();
    }
    if (state === 'mouse') {
      await page.setViewportSize({ width: 904, height: 580 });
      assert.equal(await el('.device-stage').evaluate((d) => d.scrollHeight <= d.clientHeight), true);
      await page.setViewportSize({ width: 1440, height: 900 });
    }
    if (state === 'mixed') {
      await cards.last().click();
      await el('#mouseDialog').waitFor();
      assert.match(await el('#mouseDetails').innerText(), /76%/);
      await shot('mouse-details');
      await click('#mouseDialog button');
      assert.equal(await el('.device-choice:focus').count(), 1);
    }
    if (state === 'pair') {
      await cards.last().click();
      await el('#power').waitFor();
      assert.equal(await el('#sleepTab').isDisabled(), true);
      assert.equal(await el('[data-page=lighting]').isDisabled(), true);
      await click('[data-page=device]');
      await click('#openReset');
      assert.equal(await el('#sendReset').isDisabled(), true);
      assert.equal(await el('#acceptReset').isVisible(), false);
      await click('#cancelReset');
      await click('#keyboardPicker');
      await click('#discover');
      await cards.last().waitFor();
      assert.equal(await cards.count(), 2);
    }
    if (state === 'three') {
      await page.setViewportSize({ width: 920, height: 585 });
      assert.equal(
        await el('.device-stage').evaluate(
          (d) => d.scrollWidth <= d.clientWidth && d.scrollHeight <= d.clientHeight,
        ),
        true,
      );
      await shot('compact');
    }
  }
  await visit('?picker=1');
  await el('#rescan').waitFor();
  await shot('compact-empty');
  const keyboard = {
    Name: 'GMMK 3 PRO HE 75%',
    Finish: 'Clay',
    Kind: 'Keyboard',
    Link: 'USB cable',
    Level: null,
    ID: 'first',
  };
  const second = { ...keyboard, ID: 'second' };
  await inventory([keyboard]);
  await page.evaluate(() => { sessionStorage.core = 'running'; });
  await visit('?tray=1');
  await el('#disconnected.paused').waitFor();
  assert.match(await el('#connectionTip').innerText(), /Quit it/);
  await shot('core-paused');
  await page.evaluate(() => { delete sessionStorage.core; });
  await el('#lighting').waitFor({timeout: 10000});
  await page.evaluate(() => { sessionStorage.core = 'running'; });
  await el('#accessPause').waitFor({timeout: 10000});
  await shot('core-editor');
  await page.evaluate(() => { delete sessionStorage.core; });
  await click('#retryAccess');
  await el('#accessPause').waitFor({state: 'hidden'});
  await el('#lighting').waitFor();
  await visit('?picker=1');
  await cards.first().waitFor();
  await inventory([keyboard, second]);
  await cards.nth(1).waitFor({timeout: 10000});
  assert.match(await cards.last().innerText(), /· 2/);
  assert.equal(await el('.charge-value').first().innerText(), '—');
  await cards.last().click();
  await el('#lighting').waitFor();
  await el('#message').waitFor({ state: 'hidden' });
  assert.equal(await page.evaluate(() => sessionStorage.selected), 'second');
  // The old selection vanishes. Don't transfer edits to the surviving device.
  await inventory([keyboard]);
  await cards.first().waitFor({ timeout: 10000 });
  assert.equal(await cards.count(), 1);
  assert.equal(await page.evaluate(() => sessionStorage.selected), 'second');
  await page.evaluate(() => {
    sessionStorage.ambiguous = 'yes';
  });
  await inventory([keyboard, { ...second, Link: '2.4 GHz', Level: 42 }]);
  await visit('?picker=1');
  await cards.first().waitFor();
  assert.equal(await cards.count(), 1);
  await click('#connectionHelp');
  await el('#separateReceiver').check();
  await click('#helpDialog button');
  await cards.nth(1).waitFor();
  assert.match(await cards.last().innerText(), /42%/);
  await page.evaluate(() => {
    delete sessionStorage.ambiguous;
  });
  await inventory([keyboard]);
  await visit('');
  await el('#lighting').waitFor();
  assert.equal(await page.evaluate(() => sessionStorage.selected), 'first');
  await click('[data-page=device]');
  await el('#dryRun:enabled').waitFor();
  await click('#dryRun');
  await el('body.dry').waitFor();
  assert.ok(await el('#capsKey').isDisabled());
  await click('#openReset');
  assert.match(await el('#resetStatus').innerText(), /dry run/);
  assert.ok(await el('#sendReset').isDisabled());
  assert.ok(await el('#reapplyLighting').isDisabled());
  await click('#cancelReset');
  await click('#dryRun');
  await el('body:not(.dry)').waitFor();
  await click('#reapplyLighting');
  await el('#recoveryHint').filter({ hasText: 'Lighting sent' }).waitFor();
  await el('#capsKey:enabled').waitFor();
  await click('#capsKey');
  await el('#capsKey:checked:enabled').waitFor();
  await shot('caps-key-enabled');
  await click('#capsKey');
  await el('#capsKey:not(:checked):enabled').waitFor();
  await click('#openReset');
  assert.equal(await el('#cancelReset:focus').count(), 1);
  assert.ok(await el('#sendReset').isDisabled());
  await el('#acceptReset').check();
  await shot('reset-compact');
  await page.keyboard.press('Escape');
  await click('#openReset');
  assert.equal(await el('#acceptReset').isChecked(), false);
  await click('#cancelReset');
  assert.equal(await page.evaluate(() => sessionStorage.resets), undefined);
  await page.setViewportSize(original);
  await shot('recovery');
  await click('#openReset');
  await shot('reset');
  await page.evaluate(() => { sessionStorage.resetFailure = 'yes'; });
  await el('#acceptReset').check();
  await click('#sendReset');
  await el('#resetStatus').filter({ hasText: 'USB transfer failed' }).waitFor();
  assert.ok(await el('#sendReset').isDisabled());
  assert.equal(await page.evaluate(() => sessionStorage.resets), '1');
  await page.evaluate(() => { delete sessionStorage.resetFailure; });
  await el('#acceptReset').check();
  await click('#sendReset');
  await page.waitForFunction(() => !!window.finishReset);
  assert.ok(await el('#sendReset').isDisabled());
  await page.keyboard.press('Escape');
  assert.ok(await el('#resetDialog').isVisible());
  await page.evaluate(() => window.finishReset());
  await el('#resetTitle').filter({ hasText: 'Reset request sent' }).waitFor();
  assert.equal(await page.evaluate(() => sessionStorage.resets), '2');
  await click('#cancelReset');
  await cards.first().waitFor();
  await inventory([]);
  await el('#rescan').waitFor({ timeout: 10000 });
  assert.equal(await cards.count(), 0);

  // Losing the radio link should remove only the keyboard, without a manual rescan.
  const wireless = { ...keyboard, Link: '2.4 GHz', Level: 88 };
  const mouse = { ID: 'mouse', Kind: 'Mouse', Name: 'Wireless mouse', Finish: '', Link: 'USB receiver', Level: null };
  const radioCard = el('.device-choice[data-id="first"]');
  await inventory([wireless, mouse]);
  await radioCard.waitFor({ timeout: 10000 });
  await inventory([mouse]);
  await el('#missingKeyboard').waitFor({ timeout: 10000 });
  assert.equal(await radioCard.count(), 0);
  assert.equal(await cards.count(), 1);
  assert.equal(await cards.first().getAttribute('data-id'), mouse.ID);
  assert.equal(await el('#deviceCount').innerText(), '1 connected');
  await inventory([wireless, mouse]);
  await radioCard.waitFor({ timeout: 10000 });
  assert.equal(await el('#missingKeyboard').isVisible(), false);
  assert.equal(await el('#deviceCount').innerText(), '2 connected');
  await page.evaluate(() => {
    sessionStorage.clear();
    localStorage.removeItem('snapshot');
    localStorage.removeItem('gmmk.deviceTheme');
  });
  await page.setViewportSize(original);
  console.log(
    'Device discovery, both themes, connection help, cancel, mouse details, keyboard selection, wireless, unplug and auto-open passed.',
  );
}
