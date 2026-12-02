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
)

func TestFormatTelegramMessages(t *testing.T) {
	done := formatTelegramCompleted("Plamo", "Utama", "Halo dunia")
	if !strings.Contains(done, "*Plamo selesai menjawab di ruang Utama*") || !strings.Contains(done, "Halo dunia") {
		t.Fatalf("format selesai salah: %q", done)
	}
	failed := formatTelegramError("Plamo", "", "gateway timeout")
	if !strings.Contains(failed, "*Plamo gagal menjawab*") || !strings.Contains(failed, "gateway timeout") {
		t.Fatalf("format error salah: %q", failed)
	}
	approval := formatTelegramApproval("Plamo", "shell", "rm -rf /tmp/x")
	if !strings.Contains(approval, "*Persetujuan menunggu: Plamo (shell)*") || !strings.Contains(approval, `rm \-rf /tmp/x`) {
		t.Fatalf("format persetujuan salah: %q", approval)
	}
	long := formatTelegramCompleted("Plamo", "", strings.Repeat("a", 9000))
	if len([]rune(long)) < 9000 {
		t.Fatalf("format selesai memotong teks: %d rune (pemotongan tugas splitter)", len([]rune(long)))
	}
	// Splitter: teks panjang jadi beberapa potongan ≤ batas, urutan utuh.
	chunks := splitTelegramText(long, 4000)
	if len(chunks) < 3 {
		t.Fatalf("splitter menghasilkan %d potongan, mau ≥3", len(chunks))
	}
	for i, c := range chunks {
		if len([]rune(c)) > 4000 {
			t.Fatalf("potongan %d melebihi batas: %d rune", i, len([]rune(c)))
		}
	}
	if !strings.HasPrefix(chunks[0], "*Plamo selesai menjawab*") {
		t.Fatalf("judul tidak di potongan pertama: %q", chunks[0][:40])
	}
	// Splitter menghormati batas baris.
	byLine := splitTelegramText("satu\ndua\ntiga\nempat", 10)
	if len(byLine) != 2 || byLine[0] != "satu\ndua" || byLine[1] != "tiga\nempat" {
		t.Fatalf("splitter batas baris salah: %q", byLine)
	}
	// Teks dinamis dengan karakter khusus MarkdownV2 wajib ter-escape
	// agar Telegram tidak menolak pesan atau menafsirkannya sebagai format.
	tricky := formatTelegramCompleted("A*B_C[D]", "Ruang (1)", "halo *dunia* _x_ [y](z) `kode` #tag a.b! c+d-e=f|g{h} ~i~ >j< \\")
	for _, want := range []string{`A\*B\_C\[D\]`, `Ruang \(1\)`, `_dunia_`, `_x_`, `[y](z)`, "`kode`", `\#tag`, `a\.b\!`, `c\+d\-e\=f\|g\{h\}`, `\~i\~`, `\>j<`, `\\`} {
		if !strings.Contains(tricky, want) {
			t.Fatalf("escape MarkdownV2 hilang %q di: %q", want, tricky)
		}
	}
	// Potongan tidak boleh menyisakan backslash menggantung.
	cut := formatTelegramCompleted("Plamo", "", strings.Repeat(".", 9000))
	if strings.HasSuffix(cut, "\\") && !strings.HasSuffix(cut, "\\\\") {
		t.Fatalf("potongan menyisakan escape menggantung: ...%q", cut[len(cut)-8:])
	}
	// unescape mengembalikan teks polos untuk kiriman cadangan.
	if got := unescapeMarkdownV2(`a\.b \*c\* \\`); got != `a.b *c* \` {
		t.Fatalf("unescapeMarkdownV2 salah: %q", got)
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
	// Library go-telegram/bot mengirim multipart/form-data.
	_ = r.ParseMultipartForm(1 << 20)
	body := map[string]string{}
	for key, values := range r.MultipartForm.Value {
		if len(values) > 0 {
			body[key] = values[0]
		}
	}
	m.mu.Lock()
	m.sent = append(m.sent, body)
	m.mu.Unlock()
	io.WriteString(w, `{"ok":true,"result":{"message_id":1,"date":1700000000,"chat":{"id":424242,"type":"private"}}}`)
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
	previous := telegramBase()
	telegramBaseURL.Store(server.URL)
	defer func() { telegramBaseURL.Store(previous) }()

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
		if msg["parse_mode"] != "MarkdownV2" {
			t.Fatalf("parse_mode bukan MarkdownV2: %v", msg)
		}
		joined += msg["text"] + "\n---\n"
	}
	for _, want := range []string{"selesai menjawab", `Jawaban selesai\.`, "gagal menjawab", "gateway timeout", "Persetujuan menunggu", `ls \-la`} {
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
	previous := telegramBase()
	telegramBaseURL.Store(server.URL)
	defer func() { telegramBaseURL.Store(previous) }()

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

// TestTelegramSendFormattedFallback memastikan penolakan format dari
// Telegram memicu kiriman ulang teks polos tanpa parse_mode.
func TestTelegramSendFormattedFallback(t *testing.T) {
	var mu sync.Mutex
	var sent []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		body := map[string]string{}
		for key, values := range r.MultipartForm.Value {
			if len(values) > 0 {
				body[key] = values[0]
			}
		}
		mu.Lock()
		sent = append(sent, body)
		first := len(sent) == 1
		mu.Unlock()
		if first {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"result":{"message_id":2,"date":1700000000,"chat":{"id":424242,"type":"private"}}}`)
	}))
	defer server.Close()
	previous := telegramBase()
	telegramBaseURL.Store(server.URL)
	defer func() { telegramBaseURL.Store(previous) }()

	f := setup(t, nil)
	f.app.telegramSendFormatted("123456789:AAEabcdefghijklmnopqrstuvwxyz123", "424242", `*Judul* isi\.`)

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 2 {
		t.Fatalf("mau 2 kiriman (format + cadangan), dapat %d: %v", len(sent), sent)
	}
	if sent[0]["parse_mode"] != "MarkdownV2" {
		t.Fatalf("kiriman pertama bukan MarkdownV2: %v", sent[0])
	}
	if _, ok := sent[1]["parse_mode"]; ok {
		t.Fatalf("kiriman cadangan masih membawa parse_mode: %v", sent[1])
	}
	if sent[1]["text"] != "*Judul* isi." {
		t.Fatalf("teks cadangan bukan teks polos hasil unescape: %q", sent[1]["text"])
	}
}
