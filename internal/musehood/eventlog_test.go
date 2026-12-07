package musehood

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func eventEntries(t *testing.T, f fixture, query string) []object {
	t.Helper()
	out := f.api("GET", "/api/event-log"+query, nil, 200)
	return asObjects(out["entries"])
}

// TestEventLogWritesAndReads: entri yang ditulis muncul di endpoint
// terbaru dulu dan bisa difilter per jenis/kursi.
func TestEventLogWritesAndReads(t *testing.T) {
	f := setup(t, nil)
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M01", SeatName: "Plamo", Summary: "tool current_time", OK: boolPtr(true), DurationMs: 3})
	f.app.logEvent(eventLogEntry{Kind: "git", Summary: "git commit di proyek demo", OK: boolPtr(true)})
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M02", SeatName: "GLM", Summary: "tool web_search", OK: boolPtr(false)})

	entries := eventEntries(t, f, "?limit=10")
	// Entri pertama adalah peristiwa mulai server dari New().
	found := map[string]bool{}
	for _, e := range entries {
		found[e["summary"].(string)] = true
	}
	for _, want := range []string{"tool current_time", "git commit di proyek demo", "tool web_search"} {
		if !found[want] {
			t.Fatalf("entri %q tidak ada di log: %v", want, entries)
		}
	}
	// Terbaru dulu: entri terakhir yang ditulis tampil pertama.
	if entries[0]["summary"] != "tool web_search" {
		t.Fatalf("urutan bukan terbaru dulu: %v", entries[0])
	}
	tools := eventEntries(t, f, "?kind=tool")
	if len(tools) != 2 {
		t.Fatalf("filter kind=tool = %d entri, mau 2: %v", len(tools), tools)
	}
	seat := eventEntries(t, f, "?seat=M01")
	if len(seat) != 1 || seat[0]["seatName"] != "Plamo" {
		t.Fatalf("filter seat=M01 salah: %v", seat)
	}
	// File JSONL benar-benar ada di folder logs/ direktori data.
	day := time.Now().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(f.dir, "logs", "events-"+day+".jsonl")); err != nil {
		t.Fatalf("file log hari ini tidak ada: %v", err)
	}
}

// TestEventLogRedactsSecrets: pola rahasia di ringkasan dan detail
// disensor sebelum ditulis ke file.
func TestEventLogRedactsSecrets(t *testing.T) {
	f := setup(t, nil)
	f.app.logEvent(eventLogEntry{
		Kind:    "tool",
		Summary: "tool fetch_url api_key=sk-1234567890abcdef",
		Detail:  map[string]any{"arg": "Authorization: Bearer abcdefghijklmnop"},
	})
	day := time.Now().Format("2006-01-02")
	raw, err := os.ReadFile(filepath.Join(f.dir, "logs", "events-"+day+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "sk-1234567890abcdef") || strings.Contains(text, "abcdefghijklmnop") {
		t.Fatalf("rahasia bocor ke file log: %s", text)
	}
	if !strings.Contains(text, "***") {
		t.Fatalf("sensor tidak terlihat di file log: %s", text)
	}
}

// TestEventLogRotation: file yang melewati batas ukuran lanjut ke
// bagian berikutnya (events-<hari>.1.jsonl).
func TestEventLogRotation(t *testing.T) {
	f := setup(t, nil)
	old := eventLogMaxBytes
	eventLogMaxBytes = 200
	t.Cleanup(func() { eventLogMaxBytes = old })
	for i := 0; i < 10; i++ {
		f.app.logEvent(eventLogEntry{Kind: "system", Summary: "entri rotasi nomor " + strings.Repeat("x", 40)})
	}
	day := time.Now().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(f.dir, "logs", "events-"+day+".1.jsonl")); err != nil {
		t.Fatalf("file bagian 1 tidak dibuat: %v", err)
	}
	entries := eventEntries(t, f, "?kind=system&limit=50")
	count := 0
	for _, e := range entries {
		if strings.HasPrefix(e["summary"].(string), "entri rotasi") {
			count++
		}
	}
	if count != 10 {
		t.Fatalf("entri rotasi terbaca %d, mau 10", count)
	}
}

// TestEventLogRetention: file lebih tua dari masa simpan dihapus,
// file baru dan file tak dikenal dibiarkan.
func TestEventLogRetention(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().AddDate(0, 0, -(eventLogKeepDays + 1)).Format("2006-01-02")
	recent := time.Now().Format("2006-01-02")
	for _, name := range []string{"events-" + old + ".jsonl", "events-" + old + ".2.jsonl", "events-" + recent + ".jsonl", "lain.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sweepEventLogs(dir, time.Now())
	if _, err := os.Stat(filepath.Join(dir, "events-"+old+".jsonl")); !os.IsNotExist(err) {
		t.Fatal("file lama tidak dihapus")
	}
	if _, err := os.Stat(filepath.Join(dir, "events-"+old+".2.jsonl")); !os.IsNotExist(err) {
		t.Fatal("file lama bagian 2 tidak dihapus")
	}
	if _, err := os.Stat(filepath.Join(dir, "events-"+recent+".jsonl")); err != nil {
		t.Fatal("file baru ikut terhapus")
	}
	if _, err := os.Stat(filepath.Join(dir, "lain.txt")); err != nil {
		t.Fatal("file tak dikenal ikut terhapus")
	}
}

// TestEventLogDisabled: saklar mati menghentikan tulisan log proses.
func TestEventLogDisabled(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{"eventLogEnabled": false}}, 200)
	before := eventEntries(t, f, "?limit=100")
	f.app.logEvent(eventLogEntry{Kind: "system", Summary: "tidak boleh tercatat"})
	after := eventEntries(t, f, "?limit=100")
	if len(after) != len(before) {
		t.Fatalf("log tetap ditulis saat saklar mati: %d -> %d", len(before), len(after))
	}
	f.api("POST", "/api/settings", object{"settings": object{"eventLogEnabled": true}}, 200)
	f.app.logEvent(eventLogEntry{Kind: "system", Summary: "tercatat lagi"})
	after = eventEntries(t, f, "?limit=100")
	if len(after) != len(before)+1 {
		t.Fatalf("log tidak jalan lagi sesudah saklar menyala: %d", len(after))
	}
}

// TestEventLogToolHook: menjalankan tool lewat runTool menulis entri
// log proses jenis tool.
func TestEventLogToolHook(t *testing.T) {
	f := setup(t, nil)
	result, _ := f.app.runTool(auditCtx(), settings{}, seat{Code: "M01", Name: "Plamo"}, "current_time", "", false)
	if result == "" {
		t.Fatal("current_time tidak menghasilkan keluaran")
	}
	entries := eventEntries(t, f, "?kind=tool&seat=M01")
	if len(entries) != 1 {
		t.Fatalf("entri tool di log proses = %d, mau 1: %v", len(entries), entries)
	}
	if !strings.Contains(entries[0]["summary"].(string), "current_time") || entries[0]["ok"] != true {
		t.Fatalf("entri tool salah: %v", entries[0])
	}
}

// TestEventLogSearchLevelPagination: pencarian teks bebas, filter
// level, dan halaman (limit/offset + total) di endpoint log proses.
func TestEventLogSearchLevelPagination(t *testing.T) {
	f := setup(t, nil)
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M01", SeatName: "Plamo", Summary: "tool current_time", OK: boolPtr(true)})
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M01", SeatName: "Plamo", Summary: "tool web_search gagal", OK: boolPtr(false)})
	f.app.logEvent(eventLogEntry{Kind: "provider_retry", Summary: "provider rs gagal, coba lagi"})
	f.app.logEvent(eventLogEntry{Kind: "git", Summary: "git commit demo", OK: boolPtr(true)})

	// 4 entri ditulis + 1 entri "server mulai" dari New().
	all := f.api("GET", "/api/event-log?limit=100", nil, 200)
	if all["total"] != float64(5) {
		t.Fatalf("total = %v, mau 5", all["total"])
	}
	if len(asObjects(all["entries"])) != 5 {
		t.Fatalf("entri = %d, mau 5", len(asObjects(all["entries"])))
	}

	search := eventEntries(t, f, "?q=web_search")
	if len(search) != 1 || search[0]["summary"] != "tool web_search gagal" {
		t.Fatalf("cari web_search salah: %v", search)
	}
	searchUpper := eventEntries(t, f, "?q=WEB_SEARCH")
	if len(searchUpper) != 1 {
		t.Fatalf("cari WEB_SEARCH (huruf besar) = %d, mau 1", len(searchUpper))
	}
	bySeat := eventEntries(t, f, "?q=plamo")
	if len(bySeat) != 2 {
		t.Fatalf("cari plamo (nama kursi) = %d, mau 2", len(bySeat))
	}

	errors := eventEntries(t, f, "?level=error")
	if len(errors) != 1 || errors[0]["summary"] != "tool web_search gagal" {
		t.Fatalf("level=error salah: %v", errors)
	}
	if errors[0]["level"] != "error" {
		t.Fatalf("level entri gagal = %v, mau error", errors[0]["level"])
	}
	warns := eventEntries(t, f, "?level=warn")
	if len(warns) != 1 || warns[0]["kind"] != "provider_retry" {
		t.Fatalf("level=warn salah: %v", warns)
	}
	infos := eventEntries(t, f, "?level=info")
	if len(infos) != 3 {
		t.Fatalf("level=info = %d, mau 3 (2 sukses + server mulai)", len(infos))
	}
	// Gabungan level + jenis tetap jalan.
	toolErrors := eventEntries(t, f, "?level=error&kind=tool")
	if len(toolErrors) != 1 {
		t.Fatalf("level=error&kind=tool = %d, mau 1", len(toolErrors))
	}
	f.api("GET", "/api/event-log?level=bogus", nil, 400)

	// Halaman: 2 per halaman, terbaru dulu.
	page1 := f.api("GET", "/api/event-log?limit=2&offset=0", nil, 200)
	if page1["total"] != float64(5) || len(asObjects(page1["entries"])) != 2 {
		t.Fatalf("halaman 1 salah: total=%v entri=%d", page1["total"], len(asObjects(page1["entries"])))
	}
	if asObjects(page1["entries"])[0]["summary"] != "git commit demo" {
		t.Fatalf("halaman 1 bukan entri terbaru: %v", asObjects(page1["entries"])[0])
	}
	page2 := f.api("GET", "/api/event-log?limit=2&offset=2", nil, 200)
	if len(asObjects(page2["entries"])) != 2 || page2["total"] != float64(5) {
		t.Fatalf("halaman 2 salah: %v", page2)
	}
	page3 := f.api("GET", "/api/event-log?limit=2&offset=4", nil, 200)
	if len(asObjects(page3["entries"])) != 1 {
		t.Fatalf("halaman 3 = %d entri, mau 1", len(asObjects(page3["entries"])))
	}
	// Dua halaman tidak tumpang tindih.
	seen := map[string]bool{}
	for _, page := range []object{page1, page2, page3} {
		for _, e := range asObjects(page["entries"]) {
			key := e["summary"].(string)
			if seen[key] {
				t.Fatalf("entri %q muncul di dua halaman", key)
			}
			seen[key] = true
		}
	}
}

// TestEventLogExport: unduh log terfilter sebagai JSONL dan CSV,
// serta penolakan format yang tidak dikenal.
func TestEventLogExport(t *testing.T) {
	f := setup(t, nil)
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M01", SeatName: "Plamo", Summary: "tool current_time", OK: boolPtr(true), DurationMs: 3})
	f.app.logEvent(eventLogEntry{Kind: "tool", SeatCode: "M01", SeatName: "Plamo", Summary: "tool web_search gagal", OK: boolPtr(false)})
	f.app.logEvent(eventLogEntry{Kind: "git", Summary: "git commit demo", OK: boolPtr(true)})

	export := func(query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/event-log/export"+query, nil)
		req.Host = "localhost"
		rec := httptest.NewRecorder()
		f.app.ServeHTTP(rec, req)
		return rec
	}

	jsonl := export("?format=jsonl&kind=tool")
	if jsonl.Code != 200 {
		t.Fatalf("ekspor jsonl = %d: %s", jsonl.Code, jsonl.Body.String())
	}
	if got := jsonl.Header().Get("Content-Disposition"); !strings.Contains(got, ".jsonl") {
		t.Fatalf("disposisi jsonl salah: %q", got)
	}
	lines := strings.Split(strings.TrimRight(jsonl.Body.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("ekspor jsonl = %d baris, mau 2: %q", len(lines), jsonl.Body.String())
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("baris jsonl bukan JSON: %v", err)
	}
	if first["summary"] != "tool web_search gagal" || first["level"] != "error" {
		t.Fatalf("baris jsonl pertama salah: %v", first)
	}

	csvOut := export("?format=csv&level=error")
	if csvOut.Code != 200 {
		t.Fatalf("ekspor csv = %d: %s", csvOut.Code, csvOut.Body.String())
	}
	if got := csvOut.Header().Get("Content-Type"); !strings.Contains(got, "text/csv") {
		t.Fatalf("tipe csv salah: %q", got)
	}
	csvLines := strings.Split(strings.TrimRight(csvOut.Body.String(), "\n"), "\n")
	if len(csvLines) != 2 {
		t.Fatalf("ekspor csv = %d baris, mau 2 (kepala + 1 entri): %q", len(csvLines), csvOut.Body.String())
	}
	if csvLines[0] != "time,kind,level,seatCode,seatName,room,summary,ok,durationMs" {
		t.Fatalf("kepala csv salah: %q", csvLines[0])
	}
	if !strings.Contains(csvLines[1], "tool web_search gagal") || !strings.Contains(csvLines[1], "error") {
		t.Fatalf("baris csv salah: %q", csvLines[1])
	}

	bad := export("?format=xml")
	if bad.Code != 400 {
		t.Fatalf("format xml = %d, mau 400: %s", bad.Code, bad.Body.String())
	}
}

// TestEventLogProviderRetry: kegagalan sementara yang diulang menulis
// entri provider_retry, dan hasil akhir menulis entri provider.
func TestEventLogProviderRetry(t *testing.T) {
	f := setup(t, nil)
	fastRetry(t)
	calls := 0
	attempt := func() gatewayAttempt {
		calls++
		if calls == 1 {
			return gatewayAttempt{status: 503, err: problem(503, "gateway status 503")}
		}
		return gatewayAttempt{raw: []byte("ok"), status: 200}
	}
	raw, err := f.app.runGatewayAttempts(context.Background(), "https://contoh.test/v1/chat/completions", attempt)
	if err != nil || string(raw) != "ok" {
		t.Fatalf("runGatewayAttempts = %q, %v", raw, err)
	}
	retries := eventEntries(t, f, "?kind=provider_retry")
	if len(retries) != 1 {
		t.Fatalf("entri provider_retry = %d, mau 1: %v", len(retries), retries)
	}
	providers := eventEntries(t, f, "?kind=provider")
	if len(providers) != 1 || providers[0]["ok"] != true {
		t.Fatalf("entri provider salah: %v", providers)
	}
}
