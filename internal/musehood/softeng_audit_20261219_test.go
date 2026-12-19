package musehood

// Tes regresi audit softeng-principle 19 Des 2026. Setiap tes di sini
// gagal pada kode sebelum perbaikannya.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Cadangan mengosongkan token API eksternal dan token bot Telegram.
// Restore cadangan itu tidak boleh menghapus token yang aktif di mesin
// ini, sama seperti token GitHub, PIN, dan TOTP yang sudah dijaga.
func TestRestoreKeepsLocalAPIAndTelegramTokens(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Settings.APIToken = "token-api-lokal"
	f.app.data.Settings.TelegramBotToken = "token-telegram-lokal"
	if err := f.app.saveLocked(); err != nil {
		f.app.mu.Unlock()
		t.Fatal(err)
	}
	f.app.mu.Unlock()

	res, err := http.Get(f.server.URL + "/api/backup")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if strings.Contains(string(raw), "token-api-lokal") || strings.Contains(string(raw), "token-telegram-lokal") {
		t.Fatal("cadangan tidak boleh memuat token")
	}
	var backup object
	if json.Unmarshal(raw, &backup) != nil {
		t.Fatal("cadangan bukan JSON")
	}
	f.api("POST", "/api/restore", backup, 200)

	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if f.app.data.Settings.APIToken != "token-api-lokal" {
		t.Fatalf("token API lokal hilang setelah restore: %q", f.app.data.Settings.APIToken)
	}
	if f.app.data.Settings.TelegramBotToken != "token-telegram-lokal" {
		t.Fatalf("token Telegram lokal hilang setelah restore: %q", f.app.data.Settings.TelegramBotToken)
	}
}

// Sel CSV yang diawali =, +, -, atau @ dijalankan sebagai rumus oleh
// aplikasi spreadsheet. Ekspor log dan konversi json2csv harus
// menetralkannya, tanpa mengubah angka negatif yang sah.
func TestCSVExportNeutralizesFormulas(t *testing.T) {
	f := setup(t, nil)
	f.app.logEvent(eventLogEntry{Kind: "tool", Summary: "=2+5", OK: boolPtr(true)})
	req := httptest.NewRequest(http.MethodGet, "/api/event-log/export?format=csv", nil)
	req.Host = "localhost"
	rec := httptest.NewRecorder()
	f.app.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("ekspor csv = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "'=2+5") {
		t.Fatalf("sel rumus log tidak dinetralkan: %q", rec.Body.String())
	}

	app := &App{dir: t.TempDir()}
	writeSandbox(t, app, "data.json", []byte(`[{"nama":"@SUM(1+1)","skor":-5}]`))
	if result := app.toolCSVJSON("data.json\njson2csv\nhasil.csv"); !strings.Contains(result, "hasil.csv") {
		t.Fatalf("json2csv: %s", result)
	}
	csvText := string(readSandbox(t, app, "hasil.csv"))
	if !strings.Contains(csvText, "'@SUM(1+1)") {
		t.Fatalf("sel rumus json2csv tidak dinetralkan: %q", csvText)
	}
	if !strings.Contains(csvText, ",-5") {
		t.Fatalf("angka negatif sah tidak boleh diubah: %q", csvText)
	}
}

// Unduhan update yang ukurannya tidak sama dengan ukuran aset di
// rilis GitHub harus ditolak sebelum binary diganti. Binary lama
// harus tetap utuh.
func TestUpdateApplyRejectsSizeMismatch(t *testing.T) {
	assetName := updateAssetName()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			io.WriteString(w, `{"tag_name":"v9.9.9","assets":[{"name":"`+assetName+`","size":999,"browser_download_url":"`+server.URL+`/download"}]}`)
			return
		}
		io.WriteString(w, "PENDEK")
	}))
	defer server.Close()
	origBase, origRestart, origExe := githubAPIBase, restartProcess, executablePath
	githubAPIBase = server.URL
	restartProcess = func(path string) error { return nil }
	exePath := filepath.Join(t.TempDir(), "musehood-go")
	if err := os.WriteFile(exePath, []byte("BINARY-LAMA"), 0o755); err != nil {
		t.Fatal(err)
	}
	executablePath = func() (string, error) { return exePath, nil }
	t.Cleanup(func() { githubAPIBase, restartProcess, executablePath = origBase, origRestart, origExe })

	f := setup(t, nil)
	f.app.version = "v1.0.0"
	f.api("POST", "/api/update/apply", nil, 502)
	raw, err := os.ReadFile(exePath)
	if err != nil || string(raw) != "BINARY-LAMA" {
		t.Fatalf("binary lama harus utuh sesudah unduhan ditolak: %q %v", raw, err)
	}
}

// Bila restart sesudah penggantian binary gagal, binary lama harus
// dikembalikan. Tanpa itu aplikasi tertinggal dengan binary baru yang
// belum terbukti bisa jalan.
func TestUpdateApplyRollsBackOnRestartFailure(t *testing.T) {
	assetName := updateAssetName()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			io.WriteString(w, `{"tag_name":"v9.9.9","assets":[{"name":"`+assetName+`","size":11,"browser_download_url":"`+server.URL+`/download"}]}`)
			return
		}
		io.WriteString(w, "BINARY-BARU")
	}))
	defer server.Close()
	origBase, origRestart, origExe := githubAPIBase, restartProcess, executablePath
	githubAPIBase = server.URL
	restartProcess = func(path string) error { return io.ErrUnexpectedEOF }
	exePath := filepath.Join(t.TempDir(), "musehood-go")
	if err := os.WriteFile(exePath, []byte("BINARY-LAMA"), 0o755); err != nil {
		t.Fatal(err)
	}
	executablePath = func() (string, error) { return exePath, nil }
	t.Cleanup(func() { githubAPIBase, restartProcess, executablePath = origBase, origRestart, origExe })

	f := setup(t, nil)
	f.app.version = "v1.0.0"
	status, _, _ := doRaw(t, "POST", f.server.URL+"/api/update/apply", nil, nil)
	if status == 200 {
		t.Fatal("restart gagal harus dilaporkan sebagai error")
	}
	raw, err := os.ReadFile(exePath)
	if err != nil || string(raw) != "BINARY-LAMA" {
		t.Fatalf("binary lama harus kembali sesudah restart gagal: %q %v", raw, err)
	}
}

// Rilis terbaru yang sama atau lebih lama dari versi berjalan bukan
// update. Perbandingan harus numerik: v9.9.9 lebih lama dari v10.0.0.
func TestUpdateCheckIgnoresSameOrOlderRelease(t *testing.T) {
	assetName := updateAssetName()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"tag_name":"v9.9.9","assets":[{"name":"`+assetName+`","size":11,"browser_download_url":"https://example.invalid/download"}]}`)
	}))
	defer server.Close()
	origBase := githubAPIBase
	githubAPIBase = server.URL
	t.Cleanup(func() { githubAPIBase = origBase })

	f := setup(t, nil)
	for _, current := range []string{"v9.9.9", "v10.0.0"} {
		f.app.version = current
		out := f.api("GET", "/api/update/check", nil, 200)
		if out["updateAvailable"] != false {
			t.Fatalf("versi %s tidak boleh ditawari v9.9.9: %v", current, out)
		}
	}
	f.app.version = "v9.9.8"
	out := f.api("GET", "/api/update/check", nil, 200)
	if out["updateAvailable"] != true {
		t.Fatalf("versi v9.9.8 harus ditawari v9.9.9: %v", out)
	}
}
