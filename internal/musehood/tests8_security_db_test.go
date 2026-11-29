package musehood

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// --- Pendalaman tes 8 kategori (29 Nov 2026): Security + Database ---

// TestSecurityEventsRequiresPIN: /api/events berada di belakang
// gerbang PIN yang sama dengan endpoint API lain — tanpa sesi
// ditolak 401 persis {"error":"PIN diperlukan"}, dengan sesi stream
// terbuka.
func TestSecurityEventsRequiresPIN(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	status, pinHeader, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, pinHeader, raw)
	cookie := auth["Cookie"]

	// Tanpa cookie: 401 dengan badan persis.
	status, _, raw = doRaw(t, "GET", base+"/api/events", nil, nil)
	if status != 401 || strings.TrimSpace(string(raw)) != `{"error":"PIN diperlukan"}` {
		t.Fatalf("events tanpa sesi = %d %s", status, raw)
	}
	// Cookie rusak juga ditolak.
	status, _, _ = doRaw(t, "GET", base+"/api/events", nil, map[string]string{"Cookie": "musehood_session=rusak"})
	if status != 401 {
		t.Fatalf("events cookie rusak = %d, mau 401", status)
	}
	// Dengan sesi sah: stream terbuka (baca baris pertama lalu tutup).
	req, err := http.NewRequest(http.MethodGet, base+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set(pageSessionHeader, auth[pageSessionHeader])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("events dengan sesi = %d, mau 200", res.StatusCode)
	}
	buf := make([]byte, 64)
	n, _ := res.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), ": terhubung") {
		t.Fatalf("baris pertama SSE = %q", buf[:n])
	}
}

// TestSecurityGitHubStateInjection: state issues/prs divalidasi
// allowlist sebelum masuk URL — injeksi query ditolak dan server
// GitHub tidak pernah dipanggil dengan parameter selipan.
func TestSecurityGitHubStateInjection(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	var gotState string
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		gotState = r.URL.Query().Get("state")
		if r.URL.Query().Get("per_page") != "10" {
			t.Errorf("per_page = %q, mau 10", r.URL.Query().Get("per_page"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	}))
	defer server.Close()
	t.Setenv("MUSEHOOD_GITHUB_API", server.URL)

	for _, bad := range []string{"open&per_page=999", "open%26x=1", "../admin", "OPEN;DROP", "semua"} {
		out := ompRun(t, f, ctx, "github_read", "issues o/r "+bad)
		if !strings.Contains(out, "state harus open, closed, atau all") {
			t.Fatalf("state %q = %q, mau ditolak allowlist", bad, out)
		}
	}
	if hits != 0 {
		t.Fatalf("server GitHub dipanggil %d kali untuk state invalid", hits)
	}
	// State sah diteruskan apa adanya.
	out := ompRun(t, f, ctx, "github_read", "prs o/r closed")
	if !strings.Contains(out, "Tidak ada") {
		t.Fatalf("prs closed = %q", out)
	}
	if gotState != "closed" {
		t.Fatalf("state diteruskan = %q, mau closed", gotState)
	}
	out = ompRun(t, f, ctx, "github_read", "issues o/r ALL")
	if gotState != "all" {
		t.Fatalf("state ALL diteruskan = %q, mau all (huruf kecil)", gotState)
	}
	_ = out
}

// TestSecurityRedirectHopLimit: penjaga redirect SSRF menolak rantai
// redirect lebih dari 5 hop dan hop ke alamat privat.
func TestSecurityRedirectHopLimit(t *testing.T) {
	mkReq := func(url string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		return req.WithContext(context.Background())
	}
	public := mkReq("http://93.184.216.34/halaman")
	if err := checkRedirectPublic(public, nil); err != nil {
		t.Fatalf("redirect publik hop 0 ditolak: %v", err)
	}
	via := make([]*http.Request, 5)
	for i := range via {
		via[i] = public
	}
	if err := checkRedirectPublic(public, via); err == nil || !strings.Contains(err.Error(), "terlalu banyak redirect") {
		t.Fatalf("hop ke-6 = %v, mau ditolak batas hop", err)
	}
	for _, priv := range []string{"http://127.0.0.1/admin", "http://10.0.0.5/", "http://169.254.169.254/latest/meta-data/", "http://[::1]/"} {
		if err := checkRedirectPublic(mkReq(priv), nil); err == nil {
			t.Fatalf("redirect ke %s tidak ditolak", priv)
		}
	}
}

// TestSecurityHubMessageUTF8Truncation: regresi — hub_message
// memotong isi per rune (sebelumnya per byte sehingga rune multi-byte
// di batas 4000 merusak UTF-8 pesan ruang + antrean persisten).
func TestSecurityHubMessageUTF8Truncation(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	body := strings.Repeat("a", 3999) + "é" + strings.Repeat("b", 100)
	out := ompRun(t, f, ctx, "hub_message", "M02\n"+body)
	if !strings.Contains(out, "terkirim") {
		t.Fatalf("hub_message = %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if len(f.app.data.HubMessages) != 1 {
		t.Fatalf("antrean hub = %d", len(f.app.data.HubMessages))
	}
	text := f.app.data.HubMessages[0].Text
	if !utf8.ValidString(text) {
		t.Fatalf("teks antrean hub merusak UTF-8: %q", text[len(text)-20:])
	}
	if !strings.HasSuffix(text, "é…") {
		t.Fatalf("akhir teks = %q, mau é… (4000 rune + elipsis)", text[len(text)-10:])
	}
	// Pesan ruang yang terlihat juga utuh.
	found := false
	for _, m := range f.app.data.Messages {
		if strings.Contains(m.Text, "[hub →") {
			found = true
			if !utf8.ValidString(m.Text) {
				t.Fatal("pesan ruang hub merusak UTF-8")
			}
		}
	}
	if !found {
		t.Fatal("pesan ruang hub tidak ditemukan")
	}
}

// TestSecurityMemoryRetainUTF8Truncation: regresi — memory_retain
// memotong teks per rune (sebelumnya per byte di batas 2000).
func TestSecurityMemoryRetainUTF8Truncation(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	text := strings.Repeat("a", 1999) + "é" + strings.Repeat("b", 50)
	out := ompRun(t, f, ctx, "memory_retain", text)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("memory_retain = %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if len(f.app.data.Memories) != 1 {
		t.Fatalf("memori = %d", len(f.app.data.Memories))
	}
	stored := f.app.data.Memories[0].Text
	if !utf8.ValidString(stored) {
		t.Fatal("teks memori tersimpan merusak UTF-8")
	}
	if !strings.HasSuffix(stored, "é…") {
		t.Fatalf("akhir teks memori = %q, mau é…", stored[len(stored)-10:])
	}
}

// --- Database ---

// TestDBSQLiteConcurrentSaveLoad: backend SQLite aman dipakai
// konkuren (busy_timeout + WAL + serialisasi koneksi) — penulis dan
// pembaca bersamaan tidak error dan nilai terakhir konsisten.
func TestDBSQLiteConcurrentSaveLoad(t *testing.T) {
	dir := t.TempDir()
	store, err := openSQLiteStore(dir)
	if err != nil {
		t.Skip("SQLite tidak tersedia: " + err.Error())
	}
	defer store.db.Close()

	base, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				d := base
				d.Group.Name = fmt.Sprintf("grup-%d-%d", w, i)
				if err := store.save(d); err != nil {
					errs <- fmt.Errorf("save: %w", err)
					return
				}
				if _, err := store.load(); err != nil {
					errs <- fmt.Errorf("load: %w", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	// Nilai akhir adalah salah satu tulisan terakhir yang sah.
	final, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(final.Group.Name, "grup-") {
		t.Fatalf("nama grup akhir = %q, mau salah satu tulisan konkuren", final.Group.Name)
	}
	// WAL aktif: berkas -wal ada sesudah tulisan.
	if _, err := os.Stat(filepath.Join(dir, "data.db-wal")); err != nil {
		t.Fatalf("berkas WAL tidak ditemukan: %v", err)
	}
}

// TestDBHubDelegationsPersistRestart: catatan delegasi hub (status +
// hasil) bertahan lintas restart, sama seperti antrean pesan.
func TestDBHubDelegationsPersistRestart(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Delegations = append(f.app.data.Delegations, hubDelegation{
		ID: "del-uji-1", FromSeat: "M01", ToSeat: "M02", RoomID: defaultRoomID,
		Task: "ringkas arsip", Status: "done", Result: "ringkasan selesai",
		CreatedAt: now(), FinishedAt: now(),
	})
	if err := f.app.saveLocked(); err != nil {
		f.app.mu.Unlock()
		t.Fatal(err)
	}
	f.app.mu.Unlock()

	dir := f.dir
	f.app.Close()
	app2, err := New(Options{DataDir: dir, Frontend: f.app.frontend, PollInterval: 5 * time.Millisecond, MuseWait: 150 * time.Millisecond, TrustedHosts: "muse.test"})
	if err != nil {
		t.Fatal(err)
	}
	defer app2.Close()
	app2.mu.Lock()
	defer app2.mu.Unlock()
	if len(app2.data.Delegations) != 1 {
		t.Fatalf("delegasi sesudah restart = %d", len(app2.data.Delegations))
	}
	d := app2.data.Delegations[0]
	if d.ID != "del-uji-1" || d.Status != "done" || d.Result != "ringkasan selesai" || d.FinishedAt == "" {
		t.Fatalf("delegasi berubah sesudah restart: %+v", d)
	}
}

// TestDBSaveLeavesNoTmpAndValidJSON: penyimpanan atomik tidak
// menyisakan berkas sementara dan data.json selalu JSON sah.
func TestDBSaveLeavesNoTmpAndValidJSON(t *testing.T) {
	f := setup(t, nil)
	for i := 0; i < 5; i++ {
		f.api("POST", "/api/settings", object{"settings": object{"darkMode": i%2 == 0}}, 200)
	}
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") || strings.Contains(e.Name(), ".tmp.") {
			t.Fatalf("berkas sementara tertinggal: %s", e.Name())
		}
	}
	raw, err := os.ReadFile(filepath.Join(f.dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseData(raw); err != nil {
		t.Fatalf("data.json tidak sah sesudah simpan beruntun: %v", err)
	}
}

// TestDBMemorySummaryConstants: ambang ringkasan memori sesuai
// kontrak (300 total, 200 segar, grup minimum 5) dan pemicu manual
// memory_edit summarize menghormati batas segar.
func TestDBMemorySummaryConstants(t *testing.T) {
	app := &App{dir: t.TempDir()}
	for i := 0; i < 12; i++ {
		app.data.Memories = append(app.data.Memories, durableMemory{
			ID: fmt.Sprintf("x%d", i), Text: fmt.Sprintf("catatan lama %d tentang jadwal rapat", i),
			Tags: []string{"jadwal"}, CreatedAt: "2026-11-01T00:00:00.000Z",
		})
	}
	// Di bawah ambang 300: ringkasan otomatis tidak jalan.
	if n := app.summarizeMemoriesLocked(); n != 0 {
		t.Fatalf("ringkasan otomatis jalan di bawah ambang: %d", n)
	}
	// Paksa (manual): tetap tidak menyentuh 200 terbaru — dengan 12
	// memori semuanya "segar" sehingga tidak ada yang diringkas.
	if n := app.summarizeMemoriesLockedForce(); n != 0 {
		t.Fatalf("ringkasan paksa menyentuh memori segar: %d", n)
	}
	if len(app.data.Memories) != 12 {
		t.Fatalf("jumlah memori berubah: %d", len(app.data.Memories))
	}
}
