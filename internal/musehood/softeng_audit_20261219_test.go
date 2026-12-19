package musehood

// Tes regresi audit softeng-principle 19 Des 2026. Setiap tes di sini
// gagal pada kode sebelum perbaikannya.

import (
	"encoding/json"
	"io"
	"net/http"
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
