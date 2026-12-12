import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright-core';

let browser;
before(async () => { browser = await chromium.launch({ channel: 'chrome' }); });
after(async () => { await browser?.close(); });

const demo = `
  <!doctype html>
  <html lang="en">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>button { min-height: 44px; padding: 0 16px; margin: 4px; }</style>
  <button id="open-book">Book details</button>
  <dialog aria-labelledby="heading">
    <h2 id="heading">Book details</h2>
    <p role="status"></p>
    <button id="close-book" autofocus>Close</button>
    <button id="retry" hidden>Retry</button>
  </dialog>
  <script>
    const dialog = document.querySelector('dialog');
    const message = document.querySelector('[role=status]');
    const retry = document.querySelector('#retry');
    const closeBook = document.querySelector('#close-book');

    // The test controls response order without timers or network traffic.
    window.requests = [];
    function load() {
      const id = requests.length;
      message.textContent = 'Loading';
      retry.hidden = true;
      closeBook.focus();
      requests.push(result => {
        if (!dialog.open || id !== requests.length - 1) return;
        message.textContent = result;
        retry.hidden = result !== 'Unavailable';
      });
    }
    document.querySelector('#open-book').onclick = () => {
      dialog.showModal();
      load();
    };
    closeBook.onclick = () => dialog.close();
    retry.onclick = load;
  </script>
  </html>`;

const desktop = { width: 1280, height: 800 };
const modes = [
  { input: 'mouse', viewport: desktop },
  { input: 'keyboard', viewport: desktop },
  { input: 'touch', viewport: { width: 390, height: 844 } },
];

async function start(t, { input, viewport }) {
  const touch = input === 'touch';
  const context = await browser.newContext({
    viewport, isMobile: touch, hasTouch: touch, offline: true, serviceWorkers: 'block',
  });
  t.after(() => context.close());
  const page = await context.newPage();
  page.setDefaultTimeout(3000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', () => errors.push('Unexpected browser request'));
  await page.setContent(demo);
  assert.deepEqual(await page.evaluate(() => ({
    width: innerWidth, height: innerHeight, touch: navigator.maxTouchPoints > 0,
  })), { ...viewport, touch });

  const button = name => page.getByRole('button', { name, exact: true });
  const dialog = page.getByRole('dialog', { name: 'Book details' });
  const status = dialog.getByRole('status');
  const focused = async name => {
    assert.ok(await button(name).evaluate(el => el === document.activeElement), 'Expected focus on ' + name);
  };
  async function activate(name) {
    if (touch) return button(name).tap();
    if (input === 'mouse') return button(name).click();
    if (name === 'Retry') await page.keyboard.press('Tab');
    await focused(name);
    await page.keyboard.press('Enter');
  }
  async function expectState(message, count) {
    assert.ok(await status.isVisible(), 'Status must be visible');
    assert.equal(await status.innerText(), message);
    assert.equal(await page.evaluate(() => window.requests.length), count);
    assert.equal(await button('Retry').isVisible(), message === 'Unavailable');
    assert.deepEqual(errors, []);
  }
  async function dismiss() {
    if (input === 'keyboard') await page.keyboard.press('Escape');
    else await activate('Close');
    await dialog.waitFor({ state: 'hidden' });
    assert.ok(await button('Book details').isVisible());
    if (input === 'keyboard') await focused('Book details');
    assert.deepEqual(errors, []);
  }
  const deliver = (index, result) =>
    page.evaluate(([i, text]) => window.requests[i](text), [index, result]);

  if (input === 'keyboard') await page.keyboard.press('Tab');
  await activate('Book details');
  await expectState('Loading', 1);
  return { activate, deliver, dismiss, expectState };
}

for (const mode of modes) {
  test(mode.input + ' / retry after failure', async t => {
    const ui = await start(t, mode);
    await ui.deliver(0, 'Unavailable');
    await ui.expectState('Unavailable', 1);
    await ui.activate('Retry');
    await ui.expectState('Loading', 2);
    await ui.deliver(1, 'Blue Hills');
    await ui.expectState('Blue Hills', 2);
    await ui.dismiss();
  });

  test(mode.input + ' / reopen before the first response arrives', async t => {
    const ui = await start(t, mode);
    await ui.dismiss();
    await ui.activate('Book details');
    await ui.expectState('Loading', 2);
    await ui.deliver(0, 'Old title');
    await ui.expectState('Loading', 2);
    await ui.deliver(1, 'New title');
    await ui.expectState('New title', 2);
    await ui.dismiss();
  });

  test(mode.input + ' / old failure after a new success', async t => {
    const ui = await start(t, mode);
    await ui.dismiss();
    await ui.activate('Book details');
    await ui.expectState('Loading', 2);
    await ui.deliver(1, 'New title');
    await ui.expectState('New title', 2);
    await ui.deliver(0, 'Unavailable');
    await ui.expectState('New title', 2);
    await ui.dismiss();
  });
}
