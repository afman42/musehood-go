package musehood

// Tes regresi audit softeng-principle 19 Des 2026. Setiap tes di sini
// gagal pada kode sebelum perbaikannya.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
