package musehood

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// --- Tes regresi audit ulang 18 skill (29 Nov 2026) ---

// TestAudit2SSESubscriberCap: koneksi SSE di atas batas ditolak 503
// agar goroutine server tidak habis oleh klien yang membuka koneksi
// tanpa henti.
func TestAudit2SSESubscriberCap(t *testing.T) {
	f := setup(t, nil)
	f.app.sseMu.Lock()
	if f.app.sseSubs == nil {
		f.app.sseSubs = map[*sseSubscriber]bool{}
	}
	for i := 0; i < sseMaxSubscribers; i++ {
		f.app.sseSubs[&sseSubscriber{ch: make(chan string, 1)}] = true
	}
	f.app.sseMu.Unlock()

	res, err := http.Get(f.server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status di atas batas = %d, mau 503", res.StatusCode)
	}
}

// TestAudit2EvalPartialCap: keluaran parsial streaming yang sangat
// besar tidak diakumulasi tanpa batas di memori server.
func TestAudit2EvalPartialCap(t *testing.T) {
	f := setup(t, nil)
	session, err := f.app.startEvalSession("python", "uji-cap")
	if err != nil {
		t.Skip("kernel eval tidak bisa dimulai: " + err.Error())
	}
	defer session.stop()

	var chunks atomic.Int32
	output, errText := session.evalCallStream(context.Background(),
		"for i in range(400):\n    print('x' * 5000)",
		func(string) { chunks.Add(1) })
	if errText != "" {
		t.Fatalf("eval cap error: %q", errText)
	}
	if chunks.Load() == 0 {
		t.Fatal("tidak ada partial diteruskan ke callback")
	}
	// Akumulasi berhenti di sekitar batas (satu potongan terakhir
	// boleh melewatinya), bukan 2 MB penuh.
	if len(output) > evalPartialLimit+8192 {
		t.Fatalf("output terakumulasi %d byte, melewati batas %d", len(output), evalPartialLimit)
	}
	if len(output) < evalPartialLimit/2 {
		t.Fatalf("output terlalu kecil (%d byte); batas tidak seharusnya memotong sedini ini", len(output))
	}
}

// TestAudit2ChainRetryStopsOnCancel: retry langkah rantai berhenti
// segera sesudah konteks aplikasi dibatalkan, juga tanpa backoff.
func TestAudit2ChainRetryStopsOnCancel(t *testing.T) {
	var calls atomic.Int32
	var f fixture
	f = setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		if calls.Add(1) == 1 {
			f.app.stop() // batalkan konteks aplikasi di tengah retry
		}
		return "selalu ditolak", 400
	}))
	out := f.api("POST", "/api/chains", object{
		"name":  "RetryBatal",
		"steps": []object{{"seatCode": "M01", "instruction": "gagal terus", "retries": 3}},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "x"}, 202)
	f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "error" {
				return true
			}
		}
		return false
	})
	if got := calls.Load(); got != 1 {
		t.Fatalf("panggilan gateway = %d, mau 1 (retry berhenti saat konteks batal)", got)
	}
}

// TestAudit2ChainScheduleAdvancesOnFailure: jadwal rantai yang gagal
// permanen (ruang tujuan hilang) memajukan NextRunAt, tidak dicoba
// ulang tiap tick selamanya.
func TestAudit2ChainScheduleAdvancesOnFailure(t *testing.T) {
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		return "tidak akan dipanggil", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name":          "JadwalGagal",
		"steps":         []object{{"seatCode": "M01", "instruction": "kerja"}},
		"schedule":      "* * * * *",
		"scheduleInput": "input",
	}, 201)
	chainID := out["id"].(string)

	past := formatScheduleTime(time.Now().Add(-time.Minute))
	f.app.mu.Lock()
	for i := range f.app.data.Chains {
		if f.app.data.Chains[i].ID == chainID {
			f.app.data.Chains[i].ScheduleRoomID = "ruang-yang-sudah-dihapus"
			f.app.data.Chains[i].NextRunAt = past
		}
	}
	f.app.tickLocked()
	var next string
	for _, c := range f.app.data.Chains {
		if c.ID == chainID {
			next = c.NextRunAt
		}
	}
	f.app.mu.Unlock()

	if next == "" || next == past {
		t.Fatalf("nextRunAt tidak maju sesudah kegagalan permanen: %q", next)
	}
	parsed, err := parseScheduleTime(next)
	if err != nil || !parsed.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("nextRunAt hasil = %q (err %v)", next, err)
	}
}

// TestAudit2MemoryCosineMismatch: vektor beda panjang tidak panic.
func TestAudit2MemoryCosineMismatch(t *testing.T) {
	if got := memoryCosine([]float64{1, 0}, []float64{1}); got != 0 {
		t.Fatalf("cosine beda panjang = %v, mau 0", got)
	}
	if got := memoryCosine([]float64{1, 0}, []float64{1, 0}); got != 1 {
		t.Fatalf("cosine identik = %v, mau 1", got)
	}
}

// TestAudit2HubTaskTruncateRunes: delegasi hub memotong sub-tugas
// per rune, bukan per byte (UTF-8 tidak rusak).
func TestAudit2HubTaskTruncateRunes(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	longTask := strings.Repeat("é", 4500) // 2 byte per rune
	out := ompRun(t, f, ctx, "hub_delegate", "M02\n"+longTask)
	if strings.Contains(out, "Error") {
		t.Fatalf("hub_delegate gagal: %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if len(f.app.data.Delegations) != 1 {
		t.Fatalf("delegasi = %d, mau 1", len(f.app.data.Delegations))
	}
	task := f.app.data.Delegations[0].Task
	if !strings.HasSuffix(task, "…") || len([]rune(task)) != 4001 {
		t.Fatalf("task terpotong = %d rune, mau 4000 + elipsis", len([]rune(task)))
	}
	if strings.ContainsRune(task, '�') {
		t.Fatal("task mengandung rune rusak (potongan byte)")
	}
}
