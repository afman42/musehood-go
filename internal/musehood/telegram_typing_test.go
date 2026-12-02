package musehood

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"
)

// typingMock mencatat panggilan sendChatAction dan sendMessage ke
// server Telegram palsu.
type typingMock struct {
	mu      sync.Mutex
	actions []map[string]string
	sent    []map[string]string
}

func (m *typingMock) handler(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(1 << 20)
	body := map[string]string{}
	for key, values := range r.MultipartForm.Value {
		if len(values) > 0 {
			body[key] = values[0]
		}
	}
	switch {
	case strings.Contains(r.URL.Path, "sendChatAction"):
		m.mu.Lock()
		m.actions = append(m.actions, body)
		m.mu.Unlock()
		io.WriteString(w, `{"ok":true,"result":true}`)
	case strings.Contains(r.URL.Path, "sendMessage"):
		m.mu.Lock()
		m.sent = append(m.sent, body)
		m.mu.Unlock()
		io.WriteString(w, `{"ok":true,"result":{"message_id":1,"date":1700000000,"chat":{"id":424242,"type":"private"}}}`)
	default: // getUpdates dan lain-lain: kosong.
		io.WriteString(w, `{"ok":true,"result":[]}`)
	}
}

func (m *typingMock) counts() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.actions), len(m.sent)
}

func (m *typingMock) waitActions(t *testing.T, want int) []map[string]string {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		m.mu.Lock()
		got := append([]map[string]string(nil), m.actions...)
		m.mu.Unlock()
		if len(got) >= want {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("mock Telegram menerima %d sendChatAction, mau %d", len(got), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestTelegramTypingLoop memeriksa loop indikator: mengirim typing
// berulang selama pekerjaan berjalan dan berhenti sesudah selesai.
func TestTelegramTypingLoop(t *testing.T) {
	mock := &typingMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previousBase, previousInterval := telegramBase(), telegramTypingInterval.Load()
	telegramBaseURL.Store(server.URL)
	telegramTypingInterval.Store(int64(20 * time.Millisecond))
	defer func() { telegramBaseURL.Store(previousBase); telegramTypingInterval.Store(previousInterval) }()

	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": "tok-uji", "telegramChatId": "424242", "telegramEnabled": true,
	}}, 200)

	f.app.mu.Lock()
	// Langkah ber-QueueID membuat pekerjaan tetap "waiting" (poller
	// tidak menyelesaikannya) sampai status diubah manual di bawah.
	j := &job{ID: "job-typing", Status: "waiting", Steps: []step{
		{Seat: "M10", Kind: "chat", Status: "running", QueueID: uuid(), QueuedAt: now()},
	}}
	f.app.data.Jobs = append(f.app.data.Jobs, j)
	f.app.mu.Unlock()
	f.app.startTelegramTyping(j.ID)

	actions := mock.waitActions(t, 3)
	for _, a := range actions {
		if a["chat_id"] != "424242" || a["action"] != "typing" {
			t.Fatalf("sendChatAction salah: %v", a)
		}
	}

	// Pekerjaan selesai: loop berhenti, tidak ada kiriman baru.
	f.app.mu.Lock()
	j.Status = "completed"
	f.app.mu.Unlock()
	time.Sleep(100 * time.Millisecond) // beri waktu satu putaran terakhir
	before, _ := mock.counts()
	time.Sleep(150 * time.Millisecond)
	after, _ := mock.counts()
	if after != before {
		t.Fatalf("typing tetap dikirim sesudah pekerjaan selesai: %d -> %d", before, after)
	}
}

// TestTelegramTypingStops memeriksa loop tidak mengirim apa pun untuk
// pekerjaan error, pekerjaan yang tidak ada, dan saat Telegram nonaktif.
func TestTelegramTypingStops(t *testing.T) {
	mock := &typingMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previousBase, previousInterval := telegramBase(), telegramTypingInterval.Load()
	telegramBaseURL.Store(server.URL)
	telegramTypingInterval.Store(int64(20 * time.Millisecond))
	defer func() { telegramBaseURL.Store(previousBase); telegramTypingInterval.Store(previousInterval) }()

	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": "tok-uji", "telegramChatId": "424242", "telegramEnabled": true,
	}}, 200)

	f.app.mu.Lock()
	f.app.data.Jobs = append(f.app.data.Jobs, &job{ID: "job-error", Status: "error"})
	f.app.mu.Unlock()
	f.app.startTelegramTyping("job-error")
	f.app.startTelegramTyping("job-tidak-ada")
	time.Sleep(150 * time.Millisecond)
	if n, _ := mock.counts(); n != 0 {
		t.Fatalf("typing terkirim untuk pekerjaan error/hilang: %d", n)
	}

	// Nonaktifkan Telegram: pekerjaan berjalan pun tidak memicu typing.
	f.api("POST", "/api/settings", object{"settings": object{"telegramEnabled": false}}, 200)
	f.app.mu.Lock()
	f.app.data.Jobs = append(f.app.data.Jobs, &job{ID: "job-jalan", Status: "waiting", Steps: []step{
		{Seat: "M10", Kind: "chat", Status: "running", QueueID: uuid(), QueuedAt: now()},
	}})
	f.app.mu.Unlock()
	f.app.startTelegramTyping("job-jalan")
	time.Sleep(150 * time.Millisecond)
	if n, _ := mock.counts(); n != 0 {
		t.Fatalf("typing terkirim saat Telegram nonaktif: %d", n)
	}
}

// TestTelegramTypingOnIncomingMessage memeriksa jalur terima penuh:
// pesan Telegram masuk -> typing terkirim selama kursi bekerja ->
// balasan terkirim -> typing berhenti.
func TestTelegramTypingOnIncomingMessage(t *testing.T) {
	mock := &typingMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previousBase, previousInterval := telegramBase(), telegramTypingInterval.Load()
	telegramBaseURL.Store(server.URL)
	telegramTypingInterval.Store(int64(20 * time.Millisecond))
	defer func() { telegramBaseURL.Store(previousBase); telegramTypingInterval.Store(previousInterval) }()

	// Gateway menahan balasan sampai dilepas, agar pekerjaan tetap
	// berjalan saat typing diamati.
	release := make(chan struct{})
	var once sync.Once
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"sse"}]}`)
			return
		}
		<-release
		fmt.Fprint(w, "balasan uji")
	})
	defer once.Do(func() { close(release) })
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": "tok-uji", "telegramChatId": "424242", "telegramEnabled": true,
	}}, 200)

	update := &models.Update{ID: 7, Message: &models.Message{
		Text: "@M10 halo dari telegram",
		Chat: models.Chat{ID: 424242},
	}}
	f.app.telegramUpdateHandler(context.Background(), nil, update)

	actions := mock.waitActions(t, 2)
	for _, a := range actions {
		if a["chat_id"] != "424242" || a["action"] != "typing" {
			t.Fatalf("sendChatAction salah: %v", a)
		}
	}

	// Lepas gateway: kursi selesai, balasan terkirim, typing berhenti.
	once.Do(func() { close(release) })
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, sent := mock.counts(); sent > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("balasan kursi tidak terkirim ke Telegram")
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	before, _ := mock.counts()
	time.Sleep(150 * time.Millisecond)
	after, _ := mock.counts()
	if after != before {
		t.Fatalf("typing tetap dikirim sesudah balasan terkirim: %d -> %d", before, after)
	}
}
