package musehood

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"
)

// menuMock mencatat semua panggilan Bot API ke server Telegram palsu.
type menuMock struct {
	mu    sync.Mutex
	calls []menuCall
}

type menuCall struct {
	method string
	form   map[string]string
}

func (m *menuMock) handler(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(1 << 20)
	form := map[string]string{}
	for key, values := range r.MultipartForm.Value {
		if len(values) > 0 {
			form[key] = values[0]
		}
	}
	method := r.URL.Path
	if i := strings.LastIndex(method, "/"); i >= 0 {
		method = method[i+1:]
	}
	m.mu.Lock()
	m.calls = append(m.calls, menuCall{method: method, form: form})
	m.mu.Unlock()
	switch method {
	case "sendMessage", "editMessageText":
		io.WriteString(w, `{"ok":true,"result":{"message_id":9,"date":1700000000,"chat":{"id":424242,"type":"private"}}}`)
	case "answerCallbackQuery", "sendChatAction":
		io.WriteString(w, `{"ok":true,"result":true}`)
	default: // getUpdates dan lain-lain: kosong.
		io.WriteString(w, `{"ok":true,"result":[]}`)
	}
}

func (m *menuMock) byMethod(method string) []menuCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []menuCall
	for _, c := range m.calls {
		if c.method == method {
			out = append(out, c)
		}
	}
	return out
}

func (m *menuMock) waitMethod(t *testing.T, method string, want int) []menuCall {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		got := m.byMethod(method)
		if len(got) >= want {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("mock menerima %d %s, mau %d", len(got), method, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func menuFixture(t *testing.T) (fixture, *menuMock) {
	t.Helper()
	mock := &menuMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	t.Cleanup(server.Close)
	previousBase := telegramBase()
	telegramBaseURL.Store(server.URL)
	t.Cleanup(func() { telegramBaseURL.Store(previousBase) })
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{
		"telegramBotToken": "tok-uji", "telegramChatId": "424242", "telegramEnabled": true,
	}}, 200)
	return f, mock
}

func menuMessageUpdate(id int64, chatID int64, text string) *models.Update {
	return &models.Update{ID: id, Message: &models.Message{
		Text: text,
		Chat: models.Chat{ID: chatID},
	}}
}

func menuCallbackUpdate(id int64, chatID int64, data string) *models.Update {
	return &models.Update{ID: id, CallbackQuery: &models.CallbackQuery{
		ID:   "cb-uji",
		From: models.User{ID: chatID},
		Data: data,
		Message: models.MaybeInaccessibleMessage{Message: &models.Message{
			ID:   9,
			Chat: models.Chat{ID: chatID},
		}},
	}}
}

// TestTelegramMenuStart memeriksa /start: pesan sambutan dengan tombol
// Menu persisten + menu utama inline berisi empat tombol.
func TestTelegramMenuStart(t *testing.T) {
	f, mock := menuFixture(t)
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(100, 424242, "/start"))

	sent := mock.waitMethod(t, "sendMessage", 2)
	if !strings.Contains(sent[0].form["reply_markup"], `"keyboard"`) || !strings.Contains(sent[0].form["reply_markup"], "Menu") {
		t.Fatalf("tombol Menu persisten tidak ada: %v", sent[0].form)
	}
	markup := sent[1].form["reply_markup"]
	for _, want := range []string{"tg:seat", "tg:status", "tg:room", "tg:help", "Pilih Kursi", "Ganti Ruang", "Bantuan"} {
		if !strings.Contains(markup, want) {
			t.Fatalf("menu utama kehilangan %q: %s", want, markup)
		}
	}
	if !strings.Contains(sent[1].form["text"], "Menu Musehood Go") {
		t.Fatalf("teks menu utama salah: %q", sent[1].form["text"])
	}

	// Teks "Menu" (dari tombol persisten) membuka menu utama lagi.
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(101, 424242, "Menu"))
	sent = mock.waitMethod(t, "sendMessage", 3)
	if !strings.Contains(sent[2].form["reply_markup"], "tg:seat") {
		t.Fatalf("teks Menu tidak membuka menu utama: %v", sent[2].form)
	}
}

// TestTelegramMenuSeatChoice memeriksa daftar kursi, pilihan tersimpan
// per chat, dan pesan berikutnya diarahkan ke kursi pilihan.
func TestTelegramMenuSeatChoice(t *testing.T) {
	f, mock := menuFixture(t)

	// Ketuk Pilih Kursi: pesan diedit menjadi daftar kursi.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(200, 424242, tgSeatList))
	edits := mock.waitMethod(t, "editMessageText", 1)
	if !strings.Contains(edits[0].form["reply_markup"], "tg:seat:M01") || !strings.Contains(edits[0].form["reply_markup"], "tg:seat:default") {
		t.Fatalf("daftar kursi salah: %s", edits[0].form["reply_markup"])
	}
	mock.waitMethod(t, "answerCallbackQuery", 1)

	// Ketuk kursi M01: pilihan tersimpan + toast nama kursi.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(201, 424242, "tg:seat:M01"))
	answers := mock.waitMethod(t, "answerCallbackQuery", 2)
	if !strings.HasPrefix(answers[1].form["text"], "Kursi: ") {
		t.Fatalf("toast pilihan kursi salah: %v", answers[1].form)
	}
	f.app.mu.Lock()
	chosen := f.app.data.TelegramPrefsByChat["424242"].Seat
	f.app.mu.Unlock()
	if chosen != "M01" {
		t.Fatalf("pilihan kursi tidak tersimpan: %q", chosen)
	}

	// Pesan biasa berikutnya diarahkan ke M01.
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(202, 424242, "halo kursi pilihan"))
	f.app.mu.Lock()
	var last *job
	if n := len(f.app.data.Jobs); n > 0 {
		last = f.app.data.Jobs[n-1]
	}
	f.app.mu.Unlock()
	if last == nil || len(last.Steps) == 0 || last.Steps[0].Seat != "M01" {
		t.Fatalf("pesan tidak diarahkan ke M01: %+v", last)
	}

	// Ketuk Bawaan: pilihan dibersihkan.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(203, 424242, tgSeatDef))
	f.app.mu.Lock()
	chosen = f.app.data.TelegramPrefsByChat["424242"].Seat
	f.app.mu.Unlock()
	if chosen != "" {
		t.Fatalf("pilihan kursi tidak dibersihkan: %q", chosen)
	}
}

// TestTelegramMenuRoomChoice memeriksa daftar ruang dan ruang pilihan
// dipakai pesan berikutnya.
func TestTelegramMenuRoomChoice(t *testing.T) {
	f, mock := menuFixture(t)
	f.app.mu.Lock()
	f.app.data.Rooms = append(f.app.data.Rooms, room{ID: "ruang-kedua", Name: "Kedua", CreatedAt: now()})
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(300, 424242, tgRoomList))
	edits := mock.waitMethod(t, "editMessageText", 1)
	if !strings.Contains(edits[0].form["reply_markup"], "tg:room:ruang-kedua") || !strings.Contains(edits[0].form["reply_markup"], "Kedua") {
		t.Fatalf("daftar ruang salah: %s", edits[0].form["reply_markup"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(301, 424242, "tg:room:ruang-kedua"))
	answers := mock.waitMethod(t, "answerCallbackQuery", 2)
	if answers[1].form["text"] != "Ruang: Kedua" {
		t.Fatalf("toast pilihan ruang salah: %v", answers[1].form)
	}
	f.app.mu.Lock()
	chosen := f.app.data.TelegramPrefsByChat["424242"].RoomID
	f.app.mu.Unlock()
	if chosen != "ruang-kedua" {
		t.Fatalf("pilihan ruang tidak tersimpan: %q", chosen)
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(302, 424242, "halo ruang kedua"))
	f.app.mu.Lock()
	var last *job
	if n := len(f.app.data.Jobs); n > 0 {
		last = f.app.data.Jobs[n-1]
	}
	f.app.mu.Unlock()
	if last == nil || last.RoomID != "ruang-kedua" {
		t.Fatalf("pesan tidak masuk ruang pilihan: %+v", last)
	}
}

// TestTelegramMenuStatusHelp memeriksa layar Status dan Bantuan.
func TestTelegramMenuStatusHelp(t *testing.T) {
	f, mock := menuFixture(t)

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(400, 424242, tgStatus))
	edits := mock.waitMethod(t, "editMessageText", 1)
	if !strings.Contains(edits[0].form["text"], "Status Musehood Go") || !strings.Contains(edits[0].form["text"], "Pekerjaan berjalan") {
		t.Fatalf("teks status salah: %q", edits[0].form["text"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(401, 424242, tgHelp))
	edits = mock.waitMethod(t, "editMessageText", 2)
	if !strings.Contains(edits[1].form["text"], "Bantuan") || !strings.Contains(edits[1].form["text"], "Pilih Kursi") {
		t.Fatalf("teks bantuan salah: %q", edits[1].form["text"])
	}
	mock.waitMethod(t, "answerCallbackQuery", 2)
}

// TestTelegramMenuUnregistered memastikan chat lain tidak diproses:
// tidak ada jawaban callback, tidak ada kiriman, tidak ada pekerjaan.
func TestTelegramMenuUnregistered(t *testing.T) {
	f, mock := menuFixture(t)
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(500, 999, tgSeatList))
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(501, 999, "/start"))
	time.Sleep(150 * time.Millisecond)
	for _, method := range []string{"answerCallbackQuery", "editMessageText", "sendMessage"} {
		if got := mock.byMethod(method); len(got) != 0 {
			t.Fatalf("chat tak terdaftar memicu %s: %v", method, got)
		}
	}
	f.app.mu.Lock()
	jobs := len(f.app.data.Jobs)
	f.app.mu.Unlock()
	if jobs != 0 {
		t.Fatalf("chat tak terdaftar membuat %d pekerjaan", jobs)
	}
}
