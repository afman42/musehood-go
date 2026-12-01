package musehood

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFormatTelegramMessages(t *testing.T) {
	done := formatTelegramCompleted("Plamo", "Utama", "Halo dunia")
	if !strings.Contains(done, "Plamo selesai menjawab di ruang Utama") || !strings.Contains(done, "Halo dunia") {
		t.Fatalf("format selesai salah: %q", done)
	}
	failed := formatTelegramError("Plamo", "", "gateway timeout")
	if !strings.Contains(failed, "Plamo gagal menjawab") || !strings.Contains(failed, "gateway timeout") {
		t.Fatalf("format error salah: %q", failed)
	}
	approval := formatTelegramApproval("Plamo", "shell", "rm -rf /tmp/x")
	if !strings.Contains(approval, "Persetujuan menunggu: Plamo (shell)") || !strings.Contains(approval, "rm -rf /tmp/x") {
		t.Fatalf("format persetujuan salah: %q", approval)
	}
	long := formatTelegramCompleted("Plamo", "", strings.Repeat("a", 9000))
	if len([]rune(long)) > 3600 {
		t.Fatalf("pesan selesai tidak dipotong: %d rune", len([]rune(long)))
	}
}

func TestRedactSecretPatterns(t *testing.T) {
	cases := map[string]string{
		"api_key=sk-1234567890abcdef":                          "api_key=***",
		"Authorization: Bearer abc.def.ghi":                    "Authorization: ***",
		"token bot 123456789:AAEabcdefghijklmnopqrstuvwxyz123": "token bot 123456789:***",
		"password: rahasia123":                                 "password:***",
		"perintah biasa tanpa rahasia":                         "perintah biasa tanpa rahasia",
		"git commit -m perbaikan":                              "git commit -m perbaikan",
	}
	for in, want := range cases {
		if got := redactSecretPatterns(in); got != want {
			t.Errorf("redactSecretPatterns(%q) = %q, mau %q", in, got, want)
		}
	}
	approval := formatTelegramApproval("Plamo", "shell", "curl -H 'Authorization: Bearer sk-1234567890abcdef'")
	if strings.Contains(approval, "sk-1234567890abcdef") {
		t.Fatalf("token bocor di notifikasi persetujuan: %q", approval)
	}
}

type telegramMock struct {
	mu   sync.Mutex
	sent []map[string]string
}

func (m *telegramMock) handler(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]string
	_ = json.Unmarshal(raw, &body)
	m.mu.Lock()
	m.sent = append(m.sent, body)
	m.mu.Unlock()
	io.WriteString(w, `{"ok":true}`)
}

func (m *telegramMock) waitCount(t *testing.T, want int) []map[string]string {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		m.mu.Lock()
		got := append([]map[string]string(nil), m.sent...)
		m.mu.Unlock()
		if len(got) >= want {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("mock Telegram menerima %d pesan, mau %d", len(got), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestTelegramNotifyEvents memeriksa tiga peristiwa notifikasi terkirim
// ke endpoint mock: kursi selesai, kursi error, persetujuan menunggu.
func TestTelegramNotifyEvents(t *testing.T) {
	mock := &telegramMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previous := telegramBaseURL
	telegramBaseURL = server.URL
	defer func() { telegramBaseURL = previous }()

	f := setup(t, nil)
	const token = "123456789:AAEabcdefghijklmnopqrstuvwxyz123"
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": token, "telegramChatId": "424242", "telegramEnabled": true,
	}}, 200)

	// Token tidak boleh muncul di state maupun cadangan.
	for _, route := range []string{"/api/state", "/api/backup"} {
		res, err := http.Get(f.server.URL + route)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if strings.Contains(string(raw), token) {
			t.Fatalf("token Telegram bocor di %s", route)
		}
	}

	// Peristiwa selesai + error lewat jalur notify yang sama dengan engine.
	f.app.mu.Lock()
	f.app.notifyCompletedLocked(&message{Status: "completed", AuthorType: "seat", Seat: "M10", Text: "Jawaban selesai."})
	f.app.notifyErrorLocked(&message{Status: "error", AuthorType: "seat", Seat: "M10", Error: "gateway timeout"})
	f.app.mu.Unlock()

	// Peristiwa persetujuan: requestApproval memblokir sampai diputuskan.
	decided := make(chan bool, 1)
	go func() {
		decided <- f.app.requestApproval(context.Background(), seat{Code: "M10", Name: "Plamo"}, "shell", "", "ls -la")
	}()
	deadline := time.Now().Add(4 * time.Second)
	for len(f.app.pendingApprovals()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("persetujuan tidak terdaftar")
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.app.decideApproval(f.app.pendingApprovals()[0].ID, true)
	if !<-decided {
		t.Fatal("persetujuan seharusnya disetujui")
	}

	sent := mock.waitCount(t, 3)
	joined := ""
	for _, msg := range sent {
		if msg["chat_id"] != "424242" {
			t.Fatalf("chat_id salah: %v", msg)
		}
		joined += msg["text"] + "\n---\n"
	}
	for _, want := range []string{"selesai menjawab", "Jawaban selesai.", "gagal menjawab", "gateway timeout", "Persetujuan menunggu", "ls -la"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("notifikasi %q tidak terkirim; diterima:\n%s", want, joined)
		}
	}
}

// TestTelegramNotifyDisabled memastikan tidak ada kiriman saat nonaktif.
func TestTelegramNotifyDisabled(t *testing.T) {
	mock := &telegramMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previous := telegramBaseURL
	telegramBaseURL = server.URL
	defer func() { telegramBaseURL = previous }()

	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": "123456789:AAEabcdefghijklmnopqrstuvwxyz123", "telegramChatId": "424242", "telegramEnabled": false,
	}}, 200)
	f.app.mu.Lock()
	f.app.notifyCompletedLocked(&message{Status: "completed", AuthorType: "seat", Seat: "M10", Text: "Halo"})
	f.app.mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if len(mock.sent) != 0 {
		t.Fatalf("notifikasi terkirim padahal nonaktif: %v", mock.sent)
	}
}
