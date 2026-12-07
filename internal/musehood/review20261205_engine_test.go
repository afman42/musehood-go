package musehood

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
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

// TestFallbackSkipsKnownDeadModel: fallback ke model yang ditandai
// mati oleh cek kesehatan berkala dilewati — gateway tidak dipanggil
// untuk model itu, dan kegagalan model utama tetap dilaporkan.
func TestFallbackSkipsKnownDeadModel(t *testing.T) {
	// Persingkat jeda retry gateway agar tes tidak menunggu backoff
	// produksi (2+5+15+30 detik per panggilan gagal).
	oldDelays := retryDelays
	retryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryDelays = oldDelays })
	var calls atomic.Int32
	var cadanganCalls atomic.Int32
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[{"id":"model-utama"},{"id":"model-cadangan"}]}`))
			return
		}
		var body struct {
			Model string `json:"model"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		if body.Model == "model-cadangan" {
			cadanganCalls.Add(1)
		}
		calls.Add(1)
		http.Error(w, `{"error":{"message":"gagal"}}`, 500)
	}))
	defer stub.Close()
	app := modelHealthApp(t, stub)
	app.mu.Lock()
	utama := "uji/model-utama"
	for i := range app.data.Seats {
		if app.data.Seats[i].Code == "M01" {
			app.data.Seats[i].Model = &utama
			app.data.Seats[i].FallbackModel = "uji/model-cadangan"
		}
	}
	app.mu.Unlock()
	// Tandai model cadangan mati lewat cek kesehatan.
	app.checkModelHealthOnce(context.Background())
	if h, ok := app.modelHealthOf("p-uji", "model-cadangan"); !ok || h.OK {
		t.Fatalf("prasyarat: model-cadangan harus terdeteksi mati: %+v ok=%v", h, ok)
	}
	before := calls.Load()
	beforeCadangan := cadanganCalls.Load()
	server := httptest.NewServer(app)
	defer server.Close()
	resp, err := http.Post(server.URL+"/api/message", "application/json", strings.NewReader(`{"text":"@Plamo uji fallback mati"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		app.mu.Lock()
		done := false
		for _, m := range app.data.Messages {
			if m.AuthorType == "seat" && (m.Status == "error" || m.Status == "completed") {
				done = true
			}
		}
		app.mu.Unlock()
		if done {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Model cadangan yang ditandai mati tidak boleh dipanggil sama
	// sekali sesudah cek kesehatan.
	if got := cadanganCalls.Load() - beforeCadangan; got != 0 {
		t.Fatalf("model cadangan mati tetap dipanggil %d kali (total panggilan sesudah cek: %d)", got, calls.Load()-before)
	}
	// Dan lewatan itu tercatat di log proses (model ditulis tanpa
	// awalan alias sesudah resolusi provider).
	found := false
	entries, _ := app.readEventLog(500, 0, eventLogFilter{})
	for _, entry := range entries {
		if strings.Contains(entry.Summary, "model-cadangan") && strings.Contains(entry.Summary, "dilewati") {
			found = true
		}
	}
	if !found {
		t.Fatalf("fallback model mati tidak tercatat dilewati di log proses")
	}
}
