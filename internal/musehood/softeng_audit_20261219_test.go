package musehood

// Tes regresi audit softeng-principle 19 Des 2026. Setiap tes di sini
// gagal pada kode sebelum perbaikannya.

import (
	"crypto/sha256"
	"encoding/hex"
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

// Hash PIN baru harus memakai KDF lambat (PBKDF2), bukan SHA-256 satu
// putaran: PIN pendek yang hash-nya bocor tidak boleh bisa ditebak
// offline dalam hitungan detik. Format lama tetap terverifikasi dan
// dinaikkan diam-diam saat login berhasil.
func TestPINHashUsesSlowKDFAndUpgradesOldFormat(t *testing.T) {
	hash, err := hashPIN("123456")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("hash PIN baru harus PBKDF2, dapat format lain: %.20q", hash)
	}
	if !verifyPIN("123456", hash) || verifyPIN("123457", hash) {
		t.Fatal("verifikasi hash PBKDF2 salah")
	}

	// Format lama "salt:hash" SHA-256 satu putaran.
	salt := []byte("0123456789abcdef")
	sum := sha256.Sum256(append(append([]byte{}, salt...), []byte(":123456")...))
	oldHash := hex.EncodeToString(salt) + ":" + hex.EncodeToString(sum[:])
	if !verifyPIN("123456", oldHash) {
		t.Fatal("hash format lama harus tetap terverifikasi")
	}

	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Settings.PINHash = oldHash
	if err := f.app.saveLocked(); err != nil {
		f.app.mu.Unlock()
		t.Fatal(err)
	}
	f.app.mu.Unlock()

	out := f.api("POST", "/api/login", object{"pin": "123456"}, 200)
	if out["ok"] != true {
		t.Fatalf("login dengan hash lama gagal: %v", out)
	}
	f.app.mu.Lock()
	upgraded := f.app.data.Settings.PINHash
	f.app.mu.Unlock()
	if !strings.HasPrefix(upgraded, "pbkdf2-sha256$") {
		t.Fatalf("hash lama harus naik ke PBKDF2 sesudah login: %.20q", upgraded)
	}
	if !verifyPIN("123456", upgraded) {
		t.Fatal("hash hasil naik kelas tidak terverifikasi")
	}
}
