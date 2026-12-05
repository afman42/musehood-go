package musehood

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCancelledJobNotRerunByTick: job berstatus "error" (dibatalkan
// atau yatim sesudah restart) adalah terminal — tick berikutnya
// tidak boleh menjalankannya lagi.
func TestCancelledJobNotRerunByTick(t *testing.T) {
	app := &App{dir: t.TempDir(), data: defaultData(), running: map[*job]context.CancelFunc{}, ctx: context.Background()}
	j := &job{
		ID: uuid(), Prompt: "uji", Kind: "chat", CreatedAt: now(),
		Status: "error", RoomID: defaultRoomID, BranchID: "main",
		Steps: []step{{Seat: "M10", Kind: "chat", Status: "error"}},
	}
	app.data.Jobs = append(app.data.Jobs, j)
	before := len(app.data.Messages)

	app.mu.Lock()
	app.tickLocked()
	app.mu.Unlock()

	if len(app.data.Messages) != before {
		t.Fatalf("job error dijalankan lagi oleh tick: pesan %d → %d", before, len(app.data.Messages))
	}
	if j.Status != "error" || j.Steps[0].Status != "error" {
		t.Fatalf("status job berubah: job=%q langkah=%q", j.Status, j.Steps[0].Status)
	}
}

// TestCancelJobRemovesQueueFiles: pembatalan job antrean Muse harus
// menghapus file request agar pekerja tidak tetap memprosesnya.
func TestCancelJobRemovesQueueFiles(t *testing.T) {
	app := &App{dir: t.TempDir(), data: defaultData(), running: map[*job]context.CancelFunc{}, ctx: context.Background()}
	id := uuid()
	reqPath := app.queuePath("requests", id)
	if err := os.MkdirAll(filepath.Dir(reqPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := &job{
		ID: uuid(), Prompt: "uji", Kind: "chat", CreatedAt: now(),
		Status: "waiting", RoomID: defaultRoomID, BranchID: "main",
		Steps: []step{{Seat: "MUSE", Kind: "chat", Status: "waiting", QueueID: id}},
	}
	app.data.Jobs = append(app.data.Jobs, j)

	app.mu.Lock()
	app.cancelJobLocked(j, "dibatalkan uji")
	app.mu.Unlock()

	if _, err := os.Stat(reqPath); !os.IsNotExist(err) {
		t.Fatalf("file antrean job yang dibatalkan masih ada: %v", err)
	}
	if pending := app.pendingLocked(); len(pending) != 0 {
		t.Fatalf("job error masih muncul di pendingLocked: %v", pending)
	}
}

// TestGatewaySlowReplyNotCutByClientTimeout: balasan gateway yang
// lebih lambat dari Timeout klien umum (60 dtk di produksi) tidak
// boleh terpotong — panggilan gateway memakai klien tanpa Timeout
// total, batasnya konteks pemanggil.
func TestGatewaySlowReplyNotCutByClientTimeout(t *testing.T) {
	f := setupProto(t, "openai", "lambat", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"lambat"}]}`)
			return
		}
		time.Sleep(400 * time.Millisecond)
		io.WriteString(w, `{"choices":[{"message":{"content":"halo lambat"}}]}`)
	})
	// Klien umum dibuat sangat pendek: bila jalur gateway masih
	// memakainya, panggilan di bawah pasti gagal timeout.
	f.app.client.Timeout = 50 * time.Millisecond
	if f.app.gwClient().Timeout != 0 {
		t.Fatalf("klien gateway tidak boleh punya Timeout total, dapat %v", f.app.gwClient().Timeout)
	}
	f.app.mu.Lock()
	cfg := f.app.data.Settings
	s := *f.app.data.findSeat("M10")
	f.app.mu.Unlock()
	out, err := f.app.chat(context.Background(), cfg, s, []gatewayMessage{{Role: "user", Content: "halo"}})
	if err != nil {
		t.Fatalf("chat gateway lambat gagal: %v", err)
	}
	if !strings.Contains(out, "halo lambat") {
		t.Fatalf("balasan gateway = %q", out)
	}
}

// TestRunCappedOutputBoundsMemory: keluaran proses dibatasi —
// awal dan akhir dipertahankan, tengah dibuang dengan penanda.
func TestRunCappedOutputBoundsMemory(t *testing.T) {
	cmd := exec.Command("sh", "-c", "printf 'AWAL-'; head -c 300000 /dev/zero | tr '\\0' 'a'; printf -- '-AKHIR'")
	out, err := runCappedOutputLimit(cmd, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 4096+200 {
		t.Fatalf("keluaran tidak dibatasi: %d byte", len(out))
	}
	text := string(out)
	if !strings.HasPrefix(text, "AWAL-") || !strings.HasSuffix(text, "-AKHIR") {
		t.Fatalf("awal/akhir hilang: %.40q … %.40q", text, text[len(text)-40:])
	}
	if !strings.Contains(text, "keluaran dipotong") {
		t.Fatalf("penanda potong hilang: %.80q", text)
	}
}

// TestScheduleFailureAdvancesNextAt: jadwal yang gagal terkirim
// (mis. ruangnya sudah dihapus) tidak boleh dicoba lagi tiap tick —
// NextAt dimajukan ke kejadian berikutnya.
func TestScheduleFailureAdvancesNextAt(t *testing.T) {
	app := &App{dir: t.TempDir(), data: defaultData(), running: map[*job]context.CancelFunc{}, ctx: context.Background()}
	past := time.Now().Add(-time.Hour)
	app.data.Scheduled = []scheduledMessage{{
		ID: uuid(), Text: "halo terjadwal", RoomID: "ruang-hilang",
		Enabled: true, Recur: "daily", NextAt: formatScheduleTime(past),
	}}
	app.mu.Lock()
	app.runSchedulesLocked()
	app.mu.Unlock()
	if len(app.data.Scheduled) != 1 {
		t.Fatalf("jadwal hilang: %v", app.data.Scheduled)
	}
	next, err := parseScheduleTime(app.data.Scheduled[0].NextAt)
	if err != nil {
		t.Fatal(err)
	}
	if !next.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("NextAt tidak dimajukan sesudah gagal: %v", app.data.Scheduled[0].NextAt)
	}
}

// TestModelHealthFetchErrorKeepsPrevious: satu fetch /models yang
// gagal (gateway sesaat tak terjangkau) tidak boleh menandai semua
// model mati — hasil cek sebelumnya dipertahankan.
func TestModelHealthFetchErrorKeepsPrevious(t *testing.T) {
	stub := fakeModelProvider(t)
	app := modelHealthApp(t, stub)
	// Kursi memakai model-baik agar model itu masuk daftar yang dites.
	app.mu.Lock()
	baik := "uji/model-baik"
	for i := range app.data.Seats {
		if app.data.Seats[i].Code == "M01" {
			app.data.Seats[i].Model = &baik
		}
	}
	app.mu.Unlock()
	app.checkModelHealthOnce(context.Background())
	good, ok := app.modelHealthOf("p-uji", "model-baik")
	if !ok || !good.OK {
		t.Fatalf("prasyarat: model-baik harus sehat dulu: %+v ok=%v", good, ok)
	}
	stub.Close() // gateway mati: fetch berikutnya gagal
	app.checkModelHealthOnce(context.Background())
	after, ok := app.modelHealthOf("p-uji", "model-baik")
	if !ok || !after.OK {
		t.Fatalf("fetch gagal menimpa hasil sehat sebelumnya: %+v ok=%v", after, ok)
	}
}
