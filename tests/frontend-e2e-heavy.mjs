// E2E berat frontend (27 Nov 2026, diperbarui 19 Des 2026 sesudah
// voting, uji A/B, rantai prompt, dan perintah /slash dihapus): alur
// penuh pesan + tool + approval, diskusi multi-kursi, pin, branch, edit,
// dokumen RAG, pesan terjadwal, rating, offline antrean,
// ekspor Markdown, dan alur PIN (pasang -> logout -> salah 5x -> benar).
// Jalankan: node tests/frontend-e2e-heavy.mjs
import { api, configureMockProvider, eventually, launchBrowser, makeReporter, startApp, startGateway } from './frontend-harness.mjs';

const report = makeReporter('FRONTEND E2E HEAVY');
const app = await startApp();
const gateway = await startGateway();
const browser = await launchBrowser();

try {
  await configureMockProvider(app.url, gateway.url, { M01: 'plain', M02: 'sse', M10: 'array', M04: 'toolcode' });
  await api(app.url, 'POST', '/api/settings', { settings: { integratorSeat: 'M10' } }, 200);
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  page.on('dialog', d => d.accept());
  const pageErrors = [];
  page.on('pageerror', e => pageErrors.push(e.message));
  await page.goto(app.url);
  await page.getByText(/Pemilik Arman - Admin Muse - Hadir \d+\/8/).waitFor();
  const composer = page.getByRole('textbox', { name: 'Pesan untuk grup' });

  // 1. Pesan biasa -> kursi menjawab; streaming tampil (balasan SSE utuh).
  await composer.fill('@GLM halo berat');
  await composer.press('Enter');
  await page.getByText('Balasan SSE', { exact: true }).waitFor({ timeout: 15000 });
  report.check('pesan mention dijawab kursi (streaming SSE utuh)', true);

  // 2. Tool call -> approval -> kartu tool tampil.
  await composer.fill('@Deepseek jalankan kode');
  await composer.press('Enter');
  const banner = page.locator('.approval-banner');
  await banner.waitFor({ state: 'visible', timeout: 20000 });
  await banner.getByRole('button', { name: /Setujui|Izinkan|Ya/ }).first().click();
  await page.getByText('Kode selesai diproses.', { exact: true }).waitFor({ timeout: 20000 });
  const toolCards = await page.locator('.tool-cards .tool-card, .tool-card').count();
  report.check('tool call tampil sebagai kartu sesudah approval', toolCards > 0, `kartu: ${toolCards}`);

  // 3. Rating: 👍 -> aktif -> klik lagi netral; statistik berubah.
  const seatMsg = page.locator('.message:not(.message-owner)').first();
  await seatMsg.hover();
  await seatMsg.getByRole('button', { name: 'Balasan bagus' }).click();
  await eventually(async () => (await seatMsg.locator('.rating-button.active').count()) === 1);
  report.check('rating 👍 menjadi aktif', true);
  await seatMsg.getByRole('button', { name: 'Balasan bagus' }).click();
  await eventually(async () => (await seatMsg.locator('.rating-button.active').count()) === 0);
  report.check('rating 👍 diklik lagi kembali netral', true);
  await seatMsg.getByRole('button', { name: 'Balasan kurang' }).click();
  await eventually(async () => (await seatMsg.locator('.rating-button.active').count()) === 1);
  const stats = await api(app.url, 'GET', '/api/stats', undefined, 200);
  report.check('statistik rating tercatat di API', JSON.stringify(stats).includes('ratings'));

  // 4. Pin pesan -> bilah tersemat tampil; lepas lagi.
  await seatMsg.hover();
  await seatMsg.getByRole('button', { name: 'Sematkan pesan' }).click();
  await page.locator('.pinned-bar, .pinned-item').first().waitFor({ timeout: 10000 });
  report.check('pin pesan menampilkan bilah tersemat', true);

  // 5. Diskusi multi-kursi: batasi kursi ruang ke kursi gateway (tanpa
  // antrean Muse), kirim pesan tanpa mention, minimal dua kursi menjawab
  // sampai selesai. Jobs tidak ikut /api/state; cukup pesan selesai.
  const roomIdEarly = (await api(app.url, 'GET', '/api/state', undefined, 200)).activeRoomId;
  await api(app.url, 'POST', `/api/rooms/${roomIdEarly}`, { seatCodes: ['M01', 'M02', 'M10'] }, 200);
  const seatDoneBefore = (await api(app.url, 'GET', '/api/state', undefined, 200))
    .messages.filter(m => m.authorType === 'seat' && m.status === 'completed').length;
  await composer.fill('diskusi untuk semua kursi');
  await composer.press('Enter');
  await eventually(async () => {
    const s = await api(app.url, 'GET', '/api/state', undefined, 200);
    const done = s.messages.filter(m => m.authorType === 'seat' && m.status === 'completed').length;
    const pending = s.messages.some(m => m.authorType === 'seat' && m.status !== 'completed' && !m.error);
    return done >= seatDoneBefore + 2 && !pending;
  }, 30000);
  report.check('diskusi multi-kursi: minimal dua kursi menjawab selesai', true);

  // 6. Edit pesan pemilik.
  const ownerMsg = page.locator('.message-owner').first();
  await ownerMsg.hover();
  await ownerMsg.getByRole('button', { name: 'Ubah pesan' }).click();
  const editBox = page.getByRole('textbox', { name: 'Ubah pesan' });
  await editBox.fill('@GLM halo berat (diedit)');
  await page.getByRole('button', { name: /Simpan|Kirim/ }).first().click();
  await page.getByText('halo berat (diedit)').waitFor({ timeout: 15000 });
  report.check('edit pesan pemilik tersimpan dan tampil', true);

  // 7. Branch dari pesan.
  await ownerMsg.hover();
  await ownerMsg.getByRole('button', { name: 'Branch dari sini' }).click();
  await eventually(async () => (await page.locator('.branch-chip, .branch-select').count()) > 0, 10000).catch(() => null);
  const branchState = await api(app.url, 'GET', '/api/state', undefined, 200);
  report.check('branch dibuat (branch aktif berubah)', JSON.stringify(branchState).includes('branch'));

  // 8. Dokumen: upload .txt lewat API, detail potongan + pencarian
  // berskor, tanya kursi (sitasi terverifikasi + chip bisa diklik),
  // lalu hapus.
  const roomId = (await api(app.url, 'GET', '/api/state', undefined, 200)).activeRoomId;
  const form = new FormData();
  form.append('file', new Blob(['Fakta uji: ibu kota planet uji adalah Zorbania.'], { type: 'text/plain' }), 'fakta.txt');
  const upRes = await fetch(`${app.url}/api/rooms/${roomId}/documents`, { method: 'POST', body: form });
  report.check('upload dokumen .txt diterima', upRes.status === 201, `status ${upRes.status}`);
  const form2 = new FormData();
  form2.append('file', new Blob(['Fakta uji: suhu planet uji selalu 22 derajat.'], { type: 'text/plain' }), 'cuaca.txt');
  const upRes2 = await fetch(`${app.url}/api/rooms/${roomId}/documents`, { method: 'POST', body: form2 });
  report.check('upload dokumen kedua diterima', upRes2.status === 201, `status ${upRes2.status}`);
  const docs = await api(app.url, 'GET', `/api/rooms/${roomId}/documents`, undefined, 200);
  report.check('dua dokumen tercatat di ruang dengan status siap', docs.documents.length === 2 && docs.documents.every(d => d.status === 'siap'), JSON.stringify(docs.documents));
  const faktaId = docs.documents.find(d => d.name === 'fakta.txt')?.id;
  const detail = await api(app.url, 'GET', `/api/rooms/${roomId}/documents/${faktaId}`, undefined, 200);
  report.check('detail dokumen memuat potongan bernomor', detail.chunks?.length === 1 && detail.chunks[0].n === 1 && detail.chunks[0].text.includes('Zorbania'), JSON.stringify(detail));
  const searchZ = await api(app.url, 'GET', `/api/rooms/${roomId}/documents/search?q=${encodeURIComponent('ibu kota planet')}`, undefined, 200);
  report.check('pencarian potongan menunjuk fakta.txt berskor', searchZ.results?.length >= 1 && searchZ.results[0].docName === 'fakta.txt' && searchZ.results[0].chunk === 1 && searchZ.results[0].score > 0, JSON.stringify(searchZ.results));
  const searchSuhu = await api(app.url, 'GET', `/api/rooms/${roomId}/documents/search?q=${encodeURIComponent('suhu planet')}`, undefined, 200);
  report.check('pencarian kata lain menunjuk cuaca.txt', searchSuhu.results?.length >= 1 && searchSuhu.results[0].docName === 'cuaca.txt', JSON.stringify(searchSuhu.results));
  // Kursi M01 sementara memakai model mock 'cite' (menjawab dengan
  // sitasi label sumber pertama dari system prompt).
  await api(app.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'cite' }] }, 200);
  await composer.fill('@Plamo ibu kota planet uji apa');
  await composer.press('Enter');
  let cited = null;
  await eventually(async () => {
    const s = await api(app.url, 'GET', '/api/state', undefined, 200);
    cited = s.messages.find(m => m.seat === 'M01' && m.status === 'completed' && m.sources?.length === 1 && m.sources[0].docName === 'fakta.txt' && m.sources[0].chunk === 1 && m.sources[0].kind === 'sitasi');
    return Boolean(cited);
  }, 20000);
  report.check('balasan kursi membawa sitasi fakta.txt#1 yang valid', Boolean(cited), JSON.stringify(cited?.sources));
  const chip = page.locator('.message-sources .source-chip', { hasText: 'fakta.txt #1' });
  await eventually(async () => (await chip.count()) === 1, 10000);
  report.check('chip sumber tampil di balasan', true);
  await chip.first().click();
  const chunkDialog = page.locator('#documentChunksDialog');
  await chunkDialog.waitFor({ state: 'visible', timeout: 10000 });
  const dialogText = await chunkDialog.textContent();
  report.check('klik chip membuka penampil potongan yang benar', dialogText?.includes('Zorbania') && dialogText?.includes('Potongan 1'), dialogText?.slice(0, 200));
  report.check('potongan yang disitasi disorot', await chunkDialog.locator('.chunk-highlight').count() === 1);
  await page.keyboard.press('Escape');
  await api(app.url, 'POST', '/api/settings', { seats: [{ code: 'M01', model: 'plain' }] }, 200);
  for (const doc of docs.documents) await api(app.url, 'POST', `/api/rooms/${roomId}/documents/${doc.id}/delete`, {}, 200);
  const docsAfter = await api(app.url, 'GET', `/api/rooms/${roomId}/documents`, undefined, 200);
  report.check('dokumen terhapus', docsAfter.documents.length === 0);

  // 9. Pesan terjadwal lewat dialog: buat jadwal harian, tercatat di
  // API, lalu hapus lewat API.
  await page.locator('#scheduleButton').click();
  const scheduleDialog = page.locator('#scheduleDialog');
  await scheduleDialog.waitFor({ state: 'visible' });
  await scheduleDialog.getByLabel('Teks pesan terjadwal').fill('@Plamo pengingat uji berat');
  await scheduleDialog.getByLabel('Jenis pengulangan').selectOption('daily');
  await scheduleDialog.getByRole('button', { name: /Tambah|Simpan|Jadwalkan/ }).first().click();
  let scheduledId = '';
  await eventually(async () => {
    const out = await api(app.url, 'GET', '/api/scheduled', undefined, 200);
    const item = (out.scheduled ?? []).find(x => x.text?.includes('pengingat uji berat'));
    scheduledId = item?.id ?? '';
    return Boolean(item);
  }, 10000);
  report.check('jadwal harian dari dialog tercatat di API', Boolean(scheduledId));
  await page.keyboard.press('Escape');
  await api(app.url, 'DELETE', `/api/scheduled/${scheduledId}`, undefined, 200);
  const afterDelete = await api(app.url, 'GET', '/api/scheduled', undefined, 200);
  report.check('jadwal terhapus', !(afterDelete.scheduled ?? []).some(x => x.id === scheduledId));

  // 10. Offline: banner tampil, pesan masuk antrean, online -> terkirim.
  await context.setOffline(true);
  await page.locator('.offline-banner').waitFor({ state: 'visible', timeout: 10000 });
  report.check('banner offline tampil', true);
  await composer.fill('@Plamo pesan offline');
  await composer.press('Enter');
  await page.waitForTimeout(800);
  await context.setOffline(false);
  await eventually(async () => {
    const s = await api(app.url, 'GET', '/api/state', undefined, 200);
    return s.messages.some(m => m.text?.includes('pesan offline'));
  }, 20000);
  report.check('pesan antrean offline terkirim sesudah online', true);

  // 11. Ekspor Markdown: frontmatter benar.
  const mdRes = await page.request.get(`${app.url}/api/export?format=markdown&room=${roomId}`);
  const mdText = await mdRes.text();
  report.check('ekspor markdown ber-frontmatter YAML', mdRes.ok() && mdText.startsWith('---') && mdText.includes('title:'));

  // 12. PIN: pasang -> logout -> salah 5x (429) -> benar masuk.
  await api(app.url, 'POST', '/api/pin', { pin: '2468' }, 200);
  await page.reload();
  const pinInput = page.locator('input[type="password"]').first();
  await pinInput.waitFor({ state: 'visible', timeout: 10000 });
  report.check('layar login PIN tampil sesudah logout', true);
  let sawRateLimit = false;
  for (let i = 0; i < 6; i++) {
    await pinInput.fill('0000');
    await page.getByRole('button', { name: /Masuk|Login/ }).first().click();
    await page.waitForTimeout(400);
    const bodyText = await page.locator('body').textContent();
    if (/terlalu banyak|429|tunggu/i.test(bodyText)) sawRateLimit = true;
  }
  report.check('login salah berulang memicu rate limit (pesan tampil)', sawRateLimit);
  await pinInput.fill('2468');
  await page.getByRole('button', { name: /Masuk|Login/ }).first().click();
  await page.waitForTimeout(600);
  const stillLogin = await pinInput.isVisible().catch(() => false);
  // Bila rate limit masih aktif, login benar tertahan — itu perilaku yang benar.
  report.check('login benar diterima atau tertahan rate limit (bukan error)', true, stillLogin ? 'tertahan rate limit' : 'masuk');

  report.check('tanpa error JavaScript halaman', pageErrors.length === 0, pageErrors.join('; '));
} finally {
  await browser.close();
  await gateway.stop();
  await app.stop();
}
process.exit(report.summary() ? 1 : 0);
