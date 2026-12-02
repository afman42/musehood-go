package musehood

// Tes berat ronde 3 (29 Nov 2026): batas pelanggan SSE, skenario
// gabungan pendalaman (SSE + delegasi hub + memori pribadi + rantai
// paralel dalam satu alur), ketahanan delegasi saat gateway mati,
// delegasi konkuren, dan angka terukur ulang (state 200 ruang,
// execute 20 RPC, recall semantik 500).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// heavy3RunSeat menjalankan tool sebagai kursi tertentu.
func heavy3RunSeat(t *testing.T, f fixture, ctx context.Context, code, name, arg string) string {
	t.Helper()
	model := "plain"
	s := seat{Code: code, Name: code, Model: &model}
	f.app.mu.Lock()
	cfg := f.app.data.Settings
	f.app.mu.Unlock()
	out, _ := f.app.runTool(ctx, cfg, s, name, arg, true)
	return out
}

// TestHeavy3SSESubscriberCap: 64 pelanggan SSE diterima, pelanggan
// ke-65 ditolak 503, dan sesudah satu pelanggan putus slot bebas lagi.
func TestHeavy3SSESubscriberCap(t *testing.T) {
	f := setup(t, nil)
	cancels := make([]context.CancelFunc, 0, sseMaxSubscribers)
	for i := 0; i < sseMaxSubscribers; i++ {
		_, cancel := sseConnect(t, f)
		cancels = append(cancels, cancel)
	}
	// Pelanggan ke-65 -> 503.
	req, _ := http.NewRequest(http.MethodGet, f.server.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("pelanggan ke-65: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("pelanggan ke-65 status = %d, mau 503", res.StatusCode)
	}
	// Putuskan satu -> slot bebas -> pelanggan baru diterima.
	cancels[0]()
	deadline := time.Now().Add(10 * time.Second)
	for {
		n := f.app.sseSubscriberCount()
		if n < sseMaxSubscribers {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pelanggan putus tidak dibersihkan, masih %d", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, cancel := sseConnect(t, f)
	cancel()
	for _, c := range cancels[1:] {
		c()
	}
}

// TestHeavy3CombinedDepthScenario: satu alur gabungan — SSE
// tersambung, hub_delegate ke M02, memory_retain pribadi M01,
// rantai paralel dua langkah lewat API. Verifikasi: SSE menerima
// event state, delegasi selesai dan tampil di state, memori pribadi
// tidak bocor ke M02, hasil rantai lengkap.
func TestHeavy3CombinedDepthScenario(t *testing.T) {
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		switch {
		case strings.Contains(userText, "tugas delegasi gabungan"):
			return "HASIL-DELEGASI-GABUNGAN", 200
		case strings.Contains(userText, "langkah gabungan A"):
			return "GABUNGAN-A", 200
		case strings.Contains(userText, "langkah gabungan B"):
			return "GABUNGAN-B", 200
		default:
			return "LAIN", 200
		}
	}))
	ctx := ompRoomCtx()

	// SSE tersambung lebih dulu.
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 5*time.Second)

	// Delegasi hub ke M02.
	out := ompRun(t, f, ctx, "hub_delegate", "M02\ntugas delegasi gabungan")
	if !strings.Contains(out, "Delegasi") {
		t.Fatalf("hub_delegate = %q", out)
	}
	f.app.mu.Lock()
	delID := f.app.data.Delegations[0].ID
	f.app.mu.Unlock()

	// Memori pribadi M01.
	out = ompRun(t, f, ctx, "memory_retain", "pribadi: sandi brankas gabungan adalah ungu7")
	if !strings.Contains(out, "pribadi") {
		t.Fatalf("retain pribadi = %q", out)
	}

	// Rantai paralel dua langkah lewat API.
	chain := f.api("POST", "/api/chains", object{
		"name": "Gabungan",
		"steps": []object{
			{"seatCode": "M01", "instruction": "langkah gabungan A", "group": 1},
			{"seatCode": "M02", "instruction": "langkah gabungan B", "group": 1},
		},
	}, 201)
	chainID := chain["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "mulai gabungan"}, 202)

	// Delegasi selesai.
	deadline := time.Now().Add(20 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		status = ompRun(t, f, ctx, "hub_delegation", delID)
		if strings.Contains(status, "selesai") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(status, "HASIL-DELEGASI-GABUNGAN") {
		t.Fatalf("hub_delegation = %q", status)
	}

	// Rantai selesai dan hasil delegasi tampil di state.
	s := f.wait(func(s object) bool {
		done := 0
		del := false
		for _, m := range messages(s) {
			text, _ := m["text"].(string)
			if m["chainId"] == chainID && m["status"] == "completed" {
				done++
			}
			if strings.Contains(text, "HASIL-DELEGASI-GABUNGAN") {
				del = true
			}
		}
		return done >= 2 && del
	})
	var joined string
	for _, m := range messages(s) {
		if m["chainId"] == chainID {
			text, _ := m["text"].(string)
			joined += text + "\n"
		}
	}
	if !strings.Contains(joined, "GABUNGAN-A") || !strings.Contains(joined, "GABUNGAN-B") {
		t.Fatalf("hasil rantai gabungan tidak lengkap: %q", joined)
	}

	// SSE menerima event state selama skenario.
	sseReadUntil(t, reader, "event: state", 5*time.Second)

	// Memori pribadi tidak bocor ke M02.
	outOther := heavy3RunSeat(t, f, ctx, "M02", "memory_recall", "sandi brankas gabungan")
	if strings.Contains(outOther, "ungu7") {
		t.Fatalf("memori pribadi bocor ke M02: %q", outOther)
	}
	outOwn := ompRun(t, f, ctx, "memory_recall", "sandi brankas gabungan")
	if !strings.Contains(outOwn, "ungu7") {
		t.Fatalf("memori pribadi tidak ditemukan pemilik: %q", outOwn)
	}
}

// TestHeavy3HubDelegateGatewayDown: gateway kursi tujuan selalu
// gagal (HTTP 500) -> delegasi berstatus failed dengan pesan jelas,
// tidak menggantung.
func TestHeavy3HubDelegateGatewayDown(t *testing.T) {
	// Gateway selalu 500: tanpa fastRetry, backoff reconnect
	// (2+5+15+30 dtk) melewati batas tunggu tes ini.
	fastRetry(t)
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path == "POST /v1/chat/completions" {
			w.WriteHeader(500)
			json.NewEncoder(w).Encode(object{"error": "gateway mati uji"})
			return
		}
		http.NotFound(w, r)
	})
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "hub_delegate", "M02\ntugas saat gateway mati")
	if !strings.Contains(out, "Delegasi") {
		t.Fatalf("hub_delegate = %q", out)
	}
	f.app.mu.Lock()
	id := f.app.data.Delegations[0].ID
	f.app.mu.Unlock()

	deadline := time.Now().Add(30 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		status = ompRun(t, f, ctx, "hub_delegation", id)
		if strings.Contains(status, "gagal") || strings.Contains(status, "failed") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(status, "gagal") && !strings.Contains(status, "failed") {
		t.Fatalf("delegasi gateway mati tidak berstatus gagal: %q", status)
	}
	// Pesan kegagalan tampil di ruang.
	f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if text, _ := m["text"].(string); strings.Contains(text, "Delegasi gagal") {
				return true
			}
		}
		return false
	})
}

// TestHeavy3ConcurrentDelegations: 8 delegasi paralel ke kursi
// berbeda selesai semua tanpa balapan.
func TestHeavy3ConcurrentDelegations(t *testing.T) {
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
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": "KONKUREN-OK: " + last}}}})
	})
	ctx := ompRoomCtx()
	targets := []string{"M02", "M03", "M04", "M05", "M10", "M02", "M03", "M04"}
	var wg sync.WaitGroup
	for i, code := range targets {
		wg.Add(1)
		go func(i int, code string) {
			defer wg.Done()
			out := ompRun(t, f, ctx, "hub_delegate", fmt.Sprintf("%s\ntugas konkuren %d", code, i))
			if !strings.Contains(out, "Delegasi") {
				t.Errorf("delegasi %d ke %s = %q", i, code, out)
			}
		}(i, code)
	}
	wg.Wait()

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		f.app.mu.Lock()
		done := 0
		for _, d := range f.app.data.Delegations {
			if d.Status == "done" || d.Status == "completed" {
				done++
			}
		}
		total := len(f.app.data.Delegations)
		f.app.mu.Unlock()
		if total == len(targets) && done == total {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	t.Fatalf("delegasi konkuren tidak semua selesai: %+v", f.app.data.Delegations)
}

// TestHeavy3MeasuredNumbers: angka terukur ulang ronde 3 — state
// 200 ruang, execute 20 RPC, recall semantik atas 500 memori.
func TestHeavy3MeasuredNumbers(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()

	// 200 ruang + 995 pesan.
	f.app.mu.Lock()
	for i := 0; i < 199; i++ {
		r := room{
			ID: fmt.Sprintf("ruang-heavy3-%03d", i), Name: fmt.Sprintf("Ruang Heavy3 %d", i),
			CreatedAt: now(), SeatCodes: []string{"M01"}, Goal: fmt.Sprintf("objektif heavy3 %d", i),
		}
		f.app.data.Rooms = append(f.app.data.Rooms, r)
		for j := 0; j < 5; j++ {
			f.app.data.Messages = append(f.app.data.Messages, &message{
				ID: uuid(), CreatedAt: now(), AuthorType: "owner",
				Text:   fmt.Sprintf("pesan heavy3 ruang %d nomor %d", i, j),
				Status: "completed", RoomID: r.ID, BranchID: "main",
			})
		}
	}
	// 500 memori durable untuk recall semantik.
	for i := 0; i < 500; i++ {
		f.app.data.Memories = append(f.app.data.Memories, durableMemory{
			ID:        fmt.Sprintf("mem-heavy3-%03d", i),
			Text:      fmt.Sprintf("Catatan heavy3 nomor %d tentang penyimpanan berkas arsip dan jadwal cadangan.", i),
			CreatedAt: "2026-11-01T00:00:00.000Z",
		})
	}
	if err := f.app.saveLocked(); err != nil {
		f.app.mu.Unlock()
		t.Fatal(err)
	}
	f.app.mu.Unlock()

	start := time.Now()
	s := f.state()
	stateDur := time.Since(start)
	if len(asObjects(s["rooms"])) != 200 {
		t.Fatalf("ruang di state = %d, mau 200", len(asObjects(s["rooms"])))
	}
	t.Logf("heavy3: GET /api/state 200 ruang + 995 pesan = %v", stateDur)
	if stateDur > 5*time.Second {
		t.Fatalf("state 200 ruang terlalu lambat: %v", stateDur)
	}

	start = time.Now()
	hits := semanticSearchMemories(f.app.data.Memories, "bagaimana cara menyimpan berkas arsip", "M01", 5)
	recallDur := time.Since(start)
	if len(hits) == 0 {
		t.Fatal("recall semantik 500 tidak menemukan apa pun")
	}
	t.Logf("heavy3: recall semantik 500 memori = %v (%d hasil)", recallDur, len(hits))
	if recallDur > 5*time.Second {
		t.Fatalf("recall semantik terlalu lambat: %v", recallDur)
	}

	// execute: 20 RPC current_time dalam satu skrip.
	var sb strings.Builder
	sb.WriteString("let n = 0;\nfor (let i = 0; i < 20; i++) { const r = await tool(\"current_time\", \"\"); if (r.includes(\"2026\")) n++; }\nconsole.log(\"RPC-OK:\" + n);\n")
	start = time.Now()
	out := ompRun(t, f, ctx, "execute", sb.String())
	execDur := time.Since(start)
	if !strings.Contains(out, "RPC-OK:20") {
		t.Fatalf("execute 20 RPC = %q", out)
	}
	t.Logf("heavy3: execute 20 RPC current_time = %v", execDur)
	if execDur > 30*time.Second {
		t.Fatalf("execute 20 RPC terlalu lambat: %v", execDur)
	}
}
