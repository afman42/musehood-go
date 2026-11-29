package musehood

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// --- Pendalaman tes 8 kategori (30 Nov 2026): Performance/load/stress ---

// BenchmarkRepairLooseJSON mengukur perbaikan JSON longgar pada argumen
// tool khas (kunci tanpa kutip, literal Python, koma gantung, string
// yang memuat pola longgar).
func BenchmarkRepairLooseJSON(b *testing.B) {
	arg := `{filePath: "proyek/main.py", content: "x = True\nprint(',}')", replaceAll: False,}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		repairLooseJSON(arg)
	}
}

// BenchmarkNormalizeToolCall mengukur normalisasi argumen JSON tool
// koding (jalur baru gaya OpenCode) untuk write_file berisi besar.
func BenchmarkNormalizeToolCall(b *testing.B) {
	content := strings.Repeat("baris kode python yang cukup panjang untuk diukur\n", 40)
	arg := fmt.Sprintf(`{"filePath":"proyek/main.py","content":%q}`, content)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		normalizeToolCall("write_file", arg)
	}
}

// BenchmarkStateLockedWithHealth mengukur biaya membangun payload
// state dengan overlay kesehatan kursi (jalur panas /api/state).
func BenchmarkStateLockedWithHealth(b *testing.B) {
	app, err := New(Options{
		DataDir:      b.TempDir(),
		Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		PollInterval: 5 * time.Millisecond,
		MuseWait:     150 * time.Millisecond,
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(app.Close)
	app.mu.Lock()
	app.data.Providers = []gatewayProvider{
		{ID: "p-baik", Name: "Baik", Alias: "bk", BaseURL: "https://baik.example/v1", Protocol: "openai"},
	}
	app.data.Settings.ActiveProviderID = "p-baik"
	app.mu.Unlock()
	app.healthMu.Lock()
	app.health["p-baik"] = providerHealth{OK: true, LatencyMs: 12, CheckedAt: now()}
	app.healthMu.Unlock()

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		app.mu.Lock()
		_ = app.stateLocked()
		app.mu.Unlock()
	}
}

// TestLoadStateWithPIN: beban konkuren pada /api/state dengan PIN
// aktif (cookie + sesi halaman) — jalur otorisasi tidak boleh gagal
// atau melambat di bawah beban.
func TestLoadStateWithPIN(t *testing.T) {
	if testing.Short() {
		t.Skip("tes beban dilewati pada -short")
	}
	f := setup(t, nil)
	base := f.server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	status, header, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("login = %d %s", status, raw)
	}
	auth := sessionHeaders(t, header, raw)

	const total = 100
	start := time.Now()
	var wg sync.WaitGroup
	failures := make(chan string, total)
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodGet, base+"/api/state", nil)
			if err != nil {
				failures <- err.Error()
				return
			}
			for k, v := range auth {
				req.Header.Set(k, v)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				failures <- err.Error()
				return
			}
			res.Body.Close()
			if res.StatusCode != 200 {
				failures <- fmt.Sprintf("status %d", res.StatusCode)
			}
		}()
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Fatalf("request ber-PIN gagal: %s", failure)
	}
	elapsed := time.Since(start)
	t.Logf("%d request /api/state ber-PIN konkuren selesai dalam %v (%.0f req/detik)", total, elapsed, float64(total)/elapsed.Seconds())
	if elapsed > 15*time.Second {
		t.Fatalf("terlalu lambat: %v", elapsed)
	}
}
