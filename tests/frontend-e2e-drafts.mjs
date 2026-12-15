import { configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('E2E DRAF');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();
try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain' });
  const page = await browser.newPage({ serviceWorkers: 'block' });
  await page.goto(app.url);
  const input = page.getByRole('textbox', { name: 'Pesan untuk grup' });
  const send = page.locator('#sendButton');
  const file = page.locator('.file-chip');
  const attach = name => page.locator('#chatFileInput').setInputFiles({ name, mimeType: 'text/plain', buffer: Buffer.from('uji') });
  for (const switchRoom of [false, true]) {
    const gate = Promise.withResolvers();
    await page.route('**/api/message', async route => {
      await gate.promise;
      await route.continue();
    }, { times: 1 });
    await input.fill('@Plamo pesan awal');
    await send.click();
    await eventually(() => send.isDisabled());
    if (switchRoom) {
      await page.getByRole('button', { name: 'Buat ruang baru', exact: true }).click();
      await page.locator('#roomDialog').getByLabel('Nama ruang baru').fill('Ruang kedua');
      await page.locator('#roomDialog').getByRole('button', { name: 'Buat ruang', exact: true }).click();
      await page.locator('#roomDialog').waitFor({ state: 'hidden' });
      await page.locator('.room-chip.active', { hasText: 'Ruang kedua' }).waitFor();
      await eventually(async () => await input.inputValue() === '');
    } else {
      await attach('baru.txt');
      await file.waitFor();
    }
    await input.fill('draf berikut');
    await eventually(async () => await input.inputValue() === 'draf berikut');
    gate.resolve();
    await eventually(() => send.isEnabled());
    report.check(`respons lama menjaga draf ${switchRoom ? 'ruang lain' : 'baru'}`, await input.inputValue() === 'draf berikut');
    if (!switchRoom) {
      report.check('lampiran baru tetap ada', await file.isVisible());
      if (await file.isVisible()) await file.getByRole('button').click();
    }
  }
  await attach('tetap.txt');
  await file.waitFor();
  await input.fill('teks luring');
  await page.evaluate(() => {
    const set = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key, value) {
      if (key === 'musehood-outbox') throw new Error('penuh');
      set.call(this, key, value);
    };
    window.dispatchEvent(new Event('offline'));
  });
  await send.click();
  report.check('gagal simpan menjaga teks dan file', await input.inputValue() === 'teks luring' && await file.isVisible());
} finally {
  await browser.close();
  await gateway.stop();
  await app.stop();
}
process.exit(report.summary() > 0 ? 1 : 0);
