package musehood

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"
)

// featMock adalah server Telegram palsu untuk fitur lanjutan: sama
// seperti menuMock ditambah getFile + unduhan file untuk lampiran.
type featMock struct {
	mu    sync.Mutex
	calls []menuCall
}

func (m *featMock) handler(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/file/bot") {
		io.WriteString(w, "isi-lampiran-uji")
		return
	}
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
	case "getFile":
		io.WriteString(w, `{"ok":true,"result":{"file_id":"`+form["file_id"]+`","file_unique_id":"u1","file_path":"photos/uji.jpg"}}`)
	default:
		io.WriteString(w, `{"ok":true,"result":[]}`)
	}
}

func (m *featMock) byMethod(method string) []menuCall {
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

func (m *featMock) waitMethod(t *testing.T, method string, want int) []menuCall {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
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

func featFixture(t *testing.T) (fixture, *featMock) {
	t.Helper()
	mock := &featMock{}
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

func TestTelegramMainMenuNewButtons(t *testing.T) {
	f, mock := featFixture(t)
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(100, 424242, "/start"))
	sent := mock.waitMethod(t, "sendMessage", 2)
	markup := sent[1].form["reply_markup"]
	for _, want := range []string{tgNew, tgHist, tgSched, tgCost, tgSkill, tgGit, tgMute, "Percakapan Baru", "Riwayat", "Biaya", "Mode Senyap"} {
		if !strings.Contains(markup, want) {
			t.Fatalf("menu utama kehilangan %q: %s", want, markup)
		}
	}
}

func TestTelegramNewConversation(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	before := len(f.app.data.Rooms)
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(200, 424242, "/baru"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "Percakapan baru") {
		t.Fatalf("balasan /baru salah: %q", sent[0].form["text"])
	}
	f.app.mu.Lock()
	rooms := len(f.app.data.Rooms)
	pref := f.app.data.TelegramPrefsByChat["424242"].RoomID
	f.app.mu.Unlock()
	if rooms != before+1 || pref == "" {
		t.Fatalf("ruang baru tidak dibuat/dipilih: rooms=%d pref=%q", rooms, pref)
	}

	// Pesan berikutnya masuk ke ruang baru.
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(201, 424242, "halo percakapan baru"))
	f.app.mu.Lock()
	var last *job
	if n := len(f.app.data.Jobs); n > 0 {
		last = f.app.data.Jobs[n-1]
	}
	f.app.mu.Unlock()
	if last == nil || last.RoomID != pref {
		t.Fatalf("pesan tidak masuk ruang baru: %+v", last)
	}
}

func TestTelegramHistoryContinue(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	f.app.data.Rooms = append(f.app.data.Rooms, room{ID: "ruang-lama", Name: "Lama", CreatedAt: now()})
	f.app.data.Messages = append(f.app.data.Messages, &message{
		ID: uuid(), CreatedAt: now(), AuthorType: "owner", Text: "pesan lama sekali", Status: "completed", RoomID: "ruang-lama",
	})
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(300, 424242, "/riwayat"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "Riwayat") || !strings.Contains(sent[0].form["text"], "pesan lama") {
		t.Fatalf("teks riwayat salah: %q", sent[0].form["text"])
	}
	if !strings.Contains(sent[0].form["reply_markup"], tgHistPfx+"ruang-lama") {
		t.Fatalf("tombol riwayat salah: %s", sent[0].form["reply_markup"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(301, 424242, tgHistPfx+"ruang-lama"))
	answers := mock.waitMethod(t, "answerCallbackQuery", 1)
	if !strings.Contains(answers[0].form["text"], "Lama") {
		t.Fatalf("toast riwayat salah: %v", answers[0].form)
	}
	f.app.mu.Lock()
	pref := f.app.data.TelegramPrefsByChat["424242"].RoomID
	f.app.mu.Unlock()
	if pref != "ruang-lama" {
		t.Fatalf("ruang riwayat tidak dipilih: %q", pref)
	}
}

func TestTelegramStopJob(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	j := &job{ID: uuid(), Prompt: "tugas panjang uji", Kind: "chat", CreatedAt: now(), Status: "processing",
		Steps: []step{{Seat: "M01", Kind: "chat", Status: "processing"}}, RoomID: f.app.data.ActiveRoomID}
	f.app.data.Jobs = append(f.app.data.Jobs, j)
	f.app.mu.Unlock()

	// Status menampilkan tombol hentikan.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(400, 424242, tgStatus))
	edits := mock.waitMethod(t, "editMessageText", 1)
	if !strings.Contains(edits[0].form["reply_markup"], tgStopPfx+j.ID) {
		t.Fatalf("tombol hentikan tidak ada: %s", edits[0].form["reply_markup"])
	}

	// Ketuk hentikan: pekerjaan menjadi error.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(401, 424242, tgStopPfx+j.ID))
	answers := mock.waitMethod(t, "answerCallbackQuery", 2)
	if answers[1].form["text"] != "Pekerjaan dihentikan" {
		t.Fatalf("toast hentikan salah: %v", answers[1].form)
	}
	f.app.mu.Lock()
	status := ""
	for _, job := range f.app.data.Jobs {
		if job.ID == j.ID {
			status = job.Status
		}
	}
	f.app.mu.Unlock()
	if status != "error" {
		t.Fatalf("status pekerjaan sesudah dihentikan = %q, mau error", status)
	}

	// /stop tanpa pekerjaan berjalan menjawab jujur.
	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(402, 424242, "/stop"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "Tidak ada pekerjaan") {
		t.Fatalf("balasan /stop salah: %q", sent[0].form["text"])
	}
}

func TestTelegramApprovalButtons(t *testing.T) {
	f, mock := featFixture(t)
	s := seat{}
	s.Code, s.Name = "M01", "Uji"
	done := make(chan bool, 1)
	go func() { done <- f.app.requestApproval(context.Background(), s, "shell", "", "ls -la") }()

	deadline := time.Now().Add(5 * time.Second)
	var pending []approval
	for time.Now().Before(deadline) {
		if pending = f.app.pendingApprovals(); len(pending) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pending) != 1 {
		t.Fatalf("persetujuan tidak terdaftar: %v", pending)
	}
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["reply_markup"], tgApvPfx+pending[0].ID) ||
		!strings.Contains(sent[0].form["reply_markup"], tgRejPfx+pending[0].ID) {
		t.Fatalf("tombol persetujuan tidak ada: %s", sent[0].form["reply_markup"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(500, 424242, tgApvPfx+pending[0].ID))
	select {
	case approved := <-done:
		if !approved {
			t.Fatal("requestApproval mengembalikan false sesudah Setujui")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("requestApproval tidak selesai sesudah Setujui")
	}

	// Jalur Tolak.
	done2 := make(chan bool, 1)
	go func() { done2 <- f.app.requestApproval(context.Background(), s, "shell", "", "rm x") }()
	for time.Now().Before(deadline) {
		if pending = f.app.pendingApprovals(); len(pending) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pending) != 1 {
		t.Fatal("persetujuan kedua tidak terdaftar")
	}
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(501, 424242, tgRejPfx+pending[0].ID))
	select {
	case approved := <-done2:
		if approved {
			t.Fatal("requestApproval mengembalikan true sesudah Tolak")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("requestApproval tidak selesai sesudah Tolak")
	}
}

func photoUpdate(id int64, chatID int64, caption string) *models.Update {
	return &models.Update{ID: id, Message: &models.Message{
		Caption: caption,
		Chat:    models.Chat{ID: chatID},
		Photo:   []models.PhotoSize{{FileID: "foto-1", FileUniqueID: "u-foto", Width: 10, Height: 10, FileSize: 17}},
	}}
}

func TestTelegramAttachmentPhoto(t *testing.T) {
	f, mock := featFixture(t)
	f.app.telegramUpdateHandler(context.Background(), nil, photoUpdate(600, 424242, "lihat foto ini"))
	mock.waitMethod(t, "getFile", 1)

	deadline := time.Now().Add(5 * time.Second)
	var att *attachment
	for time.Now().Before(deadline) {
		f.app.mu.Lock()
		for _, m := range f.app.data.Messages {
			if m.Attachment != nil {
				att = m.Attachment
			}
		}
		f.app.mu.Unlock()
		if att != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if att == nil {
		t.Fatal("pesan lampiran tidak dibuat")
	}
	if att.Name != "foto-telegram.jpg" || att.Size != int64(len("isi-lampiran-uji")) {
		t.Fatalf("metadata lampiran salah: %+v", att)
	}
	stored := filepath.Join(f.dir, "uploads", strings.TrimPrefix(att.URL, "/uploads/"))
	if raw, err := os.ReadFile(stored); err != nil || string(raw) != "isi-lampiran-uji" {
		t.Fatalf("file lampiran tersimpan salah: %v %q", err, raw)
	}
}

func TestTelegramAttachmentRejected(t *testing.T) {
	f, mock := featFixture(t)
	doc := &models.Update{ID: 700, Message: &models.Message{
		Chat:     models.Chat{ID: 424242},
		Document: &models.Document{FileID: "doc-1", FileName: "jahat.exe", FileSize: 10},
	}}
	f.app.telegramUpdateHandler(context.Background(), nil, doc)
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "ditolak") {
		t.Fatalf("penolakan exe salah: %q", sent[0].form["text"])
	}

	voice := &models.Update{ID: 701, Message: &models.Message{
		Chat:  models.Chat{ID: 424242},
		Voice: &models.Voice{FileID: "v-1"},
	}}
	f.app.telegramUpdateHandler(context.Background(), nil, voice)
	sent = mock.waitMethod(t, "sendMessage", 2)
	if !strings.Contains(sent[1].form["text"], "belum didukung") {
		t.Fatalf("penolakan voice salah: %q", sent[1].form["text"])
	}

	f.app.mu.Lock()
	jobs := len(f.app.data.Jobs)
	f.app.mu.Unlock()
	if jobs != 0 {
		t.Fatalf("lampiran ditolak tetap membuat %d pekerjaan", jobs)
	}
	if got := mock.byMethod("getFile"); len(got) != 0 {
		t.Fatalf("lampiran ditolak tetap diunduh: %v", got)
	}
}

func TestTelegramMute(t *testing.T) {
	f, mock := featFixture(t)
	msg := &message{ID: uuid(), CreatedAt: now(), AuthorType: "seat", Seat: "M01", Text: "halo", Status: "completed", RoomID: f.app.data.ActiveRoomID}

	// Senyapkan "selesai": notifikasi tidak terkirim.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(800, 424242, tgMutePfx+"done"))
	f.app.mu.Lock()
	muted := f.app.data.TelegramPrefsByChat["424242"].MuteDone
	f.app.notifyCompletedLocked(msg)
	f.app.mu.Unlock()
	if !muted {
		t.Fatal("MuteDone tidak tersimpan")
	}
	time.Sleep(200 * time.Millisecond)
	if got := mock.byMethod("sendMessage"); len(got) != 0 {
		t.Fatalf("notifikasi selesai terkirim walau senyap: %v", got)
	}

	// Aktifkan lagi: notifikasi terkirim.
	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(801, 424242, tgMutePfx+"done"))
	f.app.mu.Lock()
	f.app.notifyCompletedLocked(msg)
	f.app.mu.Unlock()
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "selesai menjawab") {
		t.Fatalf("notifikasi selesai salah: %q", sent[0].form["text"])
	}
}

func TestTelegramCost(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	f.app.data.DailyUsage = map[string]map[string]*dailyUsage{
		dailyUsageKey(): {"M01": {TokensIn: 1000, TokensOut: 500, CostUSD: 0.0123}},
	}
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(900, 424242, "/biaya"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	text := sent[0].form["text"]
	if !strings.Contains(text, "Biaya hari ini") || !strings.Contains(text, "1000") || !strings.Contains(text, "0.0123") {
		t.Fatalf("teks biaya salah: %q", text)
	}
	if !strings.Contains(text, "streaming") {
		t.Fatalf("catatan streaming tidak ada: %q", text)
	}
}

func TestTelegramScheduleRun(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	sched := scheduledMessage{ID: uuid(), RoomID: f.app.data.ActiveRoomID, Text: "tugas terjadwal uji", Enabled: true, CreatedAt: now()}
	f.app.data.Scheduled = append(f.app.data.Scheduled, sched)
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(1000, 424242, "/jadwal"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["reply_markup"], tgSchedRun+sched.ID) {
		t.Fatalf("tombol jalankan jadwal tidak ada: %s", sent[0].form["reply_markup"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(1001, 424242, tgSchedRun+sched.ID))
	answers := mock.waitMethod(t, "answerCallbackQuery", 1)
	if answers[0].form["text"] != "Tugas dijalankan" {
		t.Fatalf("toast jadwal salah: %v", answers[0].form)
	}
	f.app.mu.Lock()
	jobs := len(f.app.data.Jobs)
	lastSent := f.app.data.Scheduled[0].LastSentAt
	f.app.mu.Unlock()
	if jobs != 1 || lastSent == "" {
		t.Fatalf("jadwal tidak dijalankan: jobs=%d lastSent=%q", jobs, lastSent)
	}
}

func TestTelegramSkillList(t *testing.T) {
	f, mock := featFixture(t)
	dir := filepath.Join(f.dir, "skills", "skill-uji")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: skill-uji\ndescription: Skill untuk tes Telegram\n---\n\nIsi skill uji.\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// Beri pemakaian tinggi agar skill uji tampil di 25 baris pertama
	// walau direktori skill ekosistem ikut terpindai.
	f.app.mu.Lock()
	f.app.data.SkillUsage = map[string]int{"skill-uji": 999}
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(1100, 424242, "/skill"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], `skill\-uji`) {
		t.Fatalf("daftar skill salah: %q", sent[0].form["text"])
	}
}

func TestTelegramGitReadOnly(t *testing.T) {
	f, mock := featFixture(t)
	dir := filepath.Join(f.dir, "projects", "uji-git")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "uji@example.com")
	run("config", "user.name", "Uji")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("satu\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "commit awal uji")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("dua\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(1200, 424242, "/git"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	if !strings.Contains(sent[0].form["text"], "1 perubahan") || !strings.Contains(sent[0].form["reply_markup"], tgGitPfx+"uji-git") {
		t.Fatalf("daftar proyek git salah: %q %s", sent[0].form["text"], sent[0].form["reply_markup"])
	}

	f.app.telegramUpdateHandler(context.Background(), nil, menuCallbackUpdate(1201, 424242, tgGitPfx+"uji-git"))
	edits := mock.waitMethod(t, "editMessageText", 1)
	text := edits[0].form["text"]
	if !strings.Contains(text, `a\.txt`) || !strings.Contains(text, "commit awal uji") {
		t.Fatalf("status git salah: %q", text)
	}
	// Baca-saja: file tetap berubah, tidak ada commit baru.
	out, err := exec.Command("git", "-C", dir, "log", "--oneline").CombinedOutput()
	if err != nil || strings.Count(string(out), "\n") != 1 {
		t.Fatalf("git berubah oleh tampilan Telegram: %v %q", err, out)
	}
	_ = strconv.Itoa
}
