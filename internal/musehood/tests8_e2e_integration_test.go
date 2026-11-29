package musehood

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func ungzip8(t *testing.T, body []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip decode: %v", err)
	}
	return raw
}

// --- Pendalaman tes 8 kategori (29 Nov 2026): E2E + Integration ---

// TestE2EHubDelegateFullScenario: skenario delegasi ujung-ke-ujung —
// hub_delegate membuat delegasi, kursi tujuan mengerjakan lewat
// gateway, hub_delegation melaporkan selesai, hasil terlihat sebagai
// pesan ruang lewat /api/state, dan daftar delegasi memuatnya.
func TestE2EHubDelegateFullScenario(t *testing.T) {
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path != "POST /v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []struct {
				Role    string
				Content string
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		last := ""
		for _, m := range body.Messages {
			if m.Role == "user" {
				last = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": "SELESAI-DELEGASI: " + last}}}})
	})
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "hub_delegate", "M02\ntulis ringkasan arsip")
	if !strings.Contains(out, "Delegasi") {
		t.Fatalf("hub_delegate = %q", out)
	}
	f.app.mu.Lock()
	id := f.app.data.Delegations[0].ID
	f.app.mu.Unlock()

	deadline := time.Now().Add(15 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		status = ompRun(t, f, ctx, "hub_delegation", id)
		if strings.Contains(status, "selesai") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(status, "SELESAI-DELEGASI") {
		t.Fatalf("hub_delegation = %q", status)
	}
	// Hasil terlihat lewat state publik sebagai pesan kursi tujuan.
	s := f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if text, _ := m["text"].(string); strings.Contains(text, "SELESAI-DELEGASI") && m["seat"] == "M02" {
				return true
			}
		}
		return false
	})
	_ = s
	// Daftar delegasi (tanpa id) memuat delegasi ini berstatus selesai.
	list := ompRun(t, f, ctx, "hub_delegation", "")
	if !strings.Contains(list, id) {
		t.Fatalf("daftar delegasi tidak memuat %s: %q", id, list)
	}
	// Delegasi ke kursi sendiri dan kursi tak dikenal ditolak.
	if out := ompRun(t, f, ctx, "hub_delegate", "M01\nke diri sendiri"); !strings.Contains(out, "sendiri") {
		t.Fatalf("delegasi ke diri sendiri = %q", out)
	}
	if out := ompRun(t, f, ctx, "hub_delegate", "M99\nke kursi gaib"); !strings.Contains(out, "tidak ditemukan") {
		t.Fatalf("delegasi ke kursi gaib = %q", out)
	}
}

// TestE2EMemoryPrivateAndSummaryScenario: memori pribadi per kursi
// tidak bocor, memori bersama terlihat semua, dan sesudah ringkasan
// paksa recall semantik tetap menemukan isi lewat entri ringkasan.
func TestE2EMemoryPrivateAndSummaryScenario(t *testing.T) {
	oldThreshold, oldKeep, oldGroup := memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup
	memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = 6, 3, 2
	defer func() {
		memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = oldThreshold, oldKeep, oldGroup
	}()

	f := setup(t, nil)
	ctx := ompRoomCtx()
	// M01 menyimpan memori pribadi + beberapa memori bersama se-tag.
	ompRun(t, f, ctx, "memory_retain", "pribadi: sandi wifi kantor adalah kucingoren")
	for i := 0; i < 6; i++ {
		out := ompRun(t, f, ctx, "memory_retain", fmt.Sprintf("jadwal penyimpanan cadangan arsip malam ke-%d\narsip", i))
		if !strings.Contains(out, "tersimpan") && !strings.Contains(out, "disimpan") {
			t.Fatalf("retain %d = %q", i, out)
		}
	}
	// Kursi lain tidak melihat yang pribadi.
	f.app.mu.Lock()
	cfg := f.app.data.Settings
	f.app.mu.Unlock()
	other := seat{Code: "M02", Name: "GLM"}
	outOther, _ := f.app.runTool(ctx, cfg, other, "memory_recall", "sandi wifi", true)
	if strings.Contains(outOther, "kucingoren") {
		t.Fatalf("memori pribadi bocor: %q", outOther)
	}
	// Ringkasan paksa lewat tool: entri tua se-tag digabung.
	out := ompRun(t, f, ctx, "memory_edit", "summarize")
	if !strings.Contains(strings.ToLower(out), "ringkas") {
		t.Fatalf("memory_edit summarize = %q", out)
	}
	// Recall semantik (kata berbeda bentuk) tetap menemukan topik
	// arsip — lewat entri segar atau ringkasannya.
	out = ompRun(t, f, ctx, "memory_recall", "menyimpan berkas cadangan")
	if !strings.Contains(out, "arsip") && !strings.Contains(out, "cadangan") {
		t.Fatalf("recall sesudah ringkasan = %q", out)
	}
	// Memori pribadi pemilik tetap bisa di-recall pemiliknya.
	out = ompRun(t, f, ctx, "memory_recall", "sandi wifi kantor")
	if !strings.Contains(out, "kucingoren") {
		t.Fatalf("recall pribadi pemilik = %q", out)
	}
}

// TestE2EChainParallelRetryScenario: rantai dengan grup paralel +
// retry + kondisi dijalankan ujung-ke-ujung lewat API — langkah
// paralel digabung, retry menyelamatkan kegagalan sementara, dan
// langkah berkondisi tak terpenuhi dilewati.
func TestE2EChainParallelRetryScenario(t *testing.T) {
	var attemptsMu sync.Mutex
	attempts := map[string]int{}
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		attemptsMu.Lock()
		attempts[userText]++
		n := attempts[userText]
		attemptsMu.Unlock()
		switch {
		case strings.Contains(userText, "langkah rapuh"):
			if n < 3 {
				return "gateway sibuk", 400
			}
			return "RAPUH-BERHASIL", 200
		case strings.Contains(userText, "paralel A"):
			return "HASIL-A", 200
		case strings.Contains(userText, "paralel B"):
			return "HASIL-B", 200
		case strings.Contains(userText, "penutup"):
			return "PENUTUP[" + userText + "]", 200
		default:
			return "LAIN", 200
		}
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "Skenario",
		"steps": []object{
			{"seatCode": "M01", "instruction": "paralel A", "group": 1},
			{"seatCode": "M02", "instruction": "paralel B", "group": 1},
			{"seatCode": "M01", "instruction": "langkah rapuh", "retries": 2, "retryBackoffMs": 1},
			{"seatCode": "M02", "instruction": "penutup", "condition": "contains:TIDAK-ADA"},
		},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "mulai"}, 202)

	s := f.wait(func(s object) bool {
		done := 0
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				done++
			}
		}
		return done >= 3
	})
	var joined string
	penutupRan := false
	for _, m := range messages(s) {
		if m["chainId"] != chainID {
			continue
		}
		text, _ := m["text"].(string)
		joined += text + "\n"
		if strings.Contains(text, "PENUTUP[") {
			penutupRan = true
		}
	}
	if !strings.Contains(joined, "HASIL-A") || !strings.Contains(joined, "HASIL-B") {
		t.Fatalf("hasil paralel tidak lengkap: %q", joined)
	}
	if !strings.Contains(joined, "RAPUH-BERHASIL") {
		t.Fatalf("retry tidak menyelamatkan langkah rapuh: %q", joined)
	}
	if penutupRan {
		t.Fatal("langkah berkondisi tak terpenuhi seharusnya dilewati")
	}
}

// --- Integration antar-subsistem ---

// TestIntegrationSettingsChangeTriggersSSE: perubahan pengaturan
// (jalur simpan mana pun) menyiarkan event SSE lewat hook
// persistLocked — bukan hanya pesan baru.
func TestIntegrationSettingsChangeTriggersSSE(t *testing.T) {
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)
	f.api("POST", "/api/settings", object{"settings": object{"darkMode": true}}, 200)
	got := sseReadUntil(t, reader, `"type":"state"`, 5*time.Second)
	if !strings.Contains(got, "event: state") {
		t.Fatalf("event dari perubahan settings = %q", got)
	}
	// Pembuatan rantai (subsistem lain) juga menyiarkan.
	f.api("POST", "/api/chains", object{"name": "SSE", "steps": []object{{"seatCode": "M01", "instruction": "x"}}}, 201)
	sseReadUntil(t, reader, `"type":"state"`, 5*time.Second)
}

// TestIntegrationRetainTriggersAutoSummary: memory_retain memicu
// ringkasan otomatis saat ambang terlampaui — tanpa perintah manual.
func TestIntegrationRetainTriggersAutoSummary(t *testing.T) {
	oldThreshold, oldKeep, oldGroup := memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup
	memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = 8, 4, 2
	defer func() {
		memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = oldThreshold, oldKeep, oldGroup
	}()

	f := setup(t, nil)
	ctx := ompRoomCtx()
	for i := 0; i < 10; i++ {
		ompRun(t, f, ctx, "memory_retain", fmt.Sprintf("catatan rapat mingguan nomor %d\nrapat", i))
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	summaries := 0
	for _, m := range f.app.data.Memories {
		for _, tag := range m.Tags {
			if tag == "ringkasan" {
				summaries++
			}
		}
	}
	if summaries == 0 {
		t.Fatalf("ringkasan otomatis tidak jalan sesudah 10 retain (total memori %d)", len(f.app.data.Memories))
	}
	if len(f.app.data.Memories) >= 10 {
		t.Fatalf("memori tidak terkompresi: %d", len(f.app.data.Memories))
	}
}

// TestIntegrationChainRunThenHubInbox: sesudah rantai berjalan di
// ruang, pesan hub antar-kursi di ruang yang sama masuk antrean dan
// dibaca kursi tujuan lewat hub_inbox (rantai + hub berbagi state).
func TestIntegrationChainRunThenHubInbox(t *testing.T) {
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		return "HASIL-RANTAI", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "Integrasi", "steps": []object{{"seatCode": "M01", "instruction": "kerja"}},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "awal"}, 202)
	f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				return true
			}
		}
		return false
	})

	ctx := ompRoomCtx()
	out2 := ompRun(t, f, ctx, "hub_message", "M02\nrantai selesai, lanjutkan")
	if !strings.Contains(out2, "terkirim") {
		t.Fatalf("hub_message = %q", out2)
	}
	inbox := f.app.toolHubInbox(seat{Code: "M02", Name: "GLM"})
	if !strings.Contains(inbox, "rantai selesai, lanjutkan") {
		t.Fatalf("hub_inbox = %q", inbox)
	}
	// State publik memuat pesan rantai + pesan hub berdampingan.
	s := f.state()
	var sawChain, sawHub bool
	for _, m := range messages(s) {
		text, _ := m["text"].(string)
		if strings.Contains(text, "HASIL-RANTAI") {
			sawChain = true
		}
		if strings.Contains(text, "[hub →") {
			sawHub = true
		}
	}
	if !sawChain || !sawHub {
		t.Fatalf("state: rantai=%v hub=%v", sawChain, sawHub)
	}
}

// TestIntegrationBrotliStateRoundtrip: /api/state terkompresi brotli
// bila diterima, gzip bila br ditolak q=0, dan polos tanpa
// Accept-Encoding — ketiganya mengurai ke JSON yang sama.
func TestIntegrationBrotliStateRoundtrip(t *testing.T) {
	f := setup(t, nil)
	get := func(enc string) (string, []byte) {
		req, err := http.NewRequest(http.MethodGet, f.server.URL+"/api/state", nil)
		if err != nil {
			t.Fatal(err)
		}
		if enc != "" {
			req.Header.Set("Accept-Encoding", enc)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := res.Body.Read(buf)
			body = append(body, buf[:n]...)
			if err != nil {
				break
			}
		}
		// Transport Go mengurai gzip otomatis bila ia yang meminta;
		// di sini header diset manual sehingga badan mentah diterima
		// untuk br, dan gzip diurai manual di bawah bila perlu.
		return res.Header.Get("Content-Encoding"), body
	}

	enc, body := get("br")
	if enc != "br" {
		t.Fatalf("Content-Encoding br = %q", enc)
	}
	plain := unbrotli(t, body)
	var doc map[string]any
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatalf("state brotli bukan JSON: %v", err)
	}
	if _, ok := doc["messages"]; !ok {
		t.Fatal("state brotli tanpa kunci messages")
	}
	if len(body) >= len(plain) {
		t.Fatalf("brotli tidak mengecilkan: %d vs %d", len(body), len(plain))
	}

	enc, body = get("br;q=0, gzip")
	if enc != "gzip" {
		t.Fatalf("Content-Encoding fallback = %q, mau gzip", enc)
	}
	if got := ungzip8(t, body); string(got) != string(plain) {
		t.Fatal("state gzip != state brotli sesudah diurai")
	}

	enc, body = get("")
	if enc != "" {
		t.Fatalf("tanpa Accept-Encoding Content-Encoding = %q", enc)
	}
	if string(body) != string(plain) {
		t.Fatal("state polos != state terkompresi sesudah diurai")
	}
}
