package musehood

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// --- Pendalaman tes 8 kategori (29 Nov 2026): Contract + API ---

// TestContractToolsShape115: GET /api/tools mengembalikan 116 tool
// bawaan (115 sebelumnya + tool skill untuk memuat skill on-demand)
// + daftar custom/mcp.
func TestContractToolsShape115(t *testing.T) {
	f := setup(t, nil)
	out := f.api("GET", "/api/tools", nil, 200)
	builtin, ok := out["builtin"].([]any)
	if !ok {
		t.Fatalf("builtin bukan array: %T", out["builtin"])
	}
	if len(builtin) != 116 {
		t.Fatalf("jumlah builtin = %d, mau 116", len(builtin))
	}
	names := map[string]bool{}
	for _, n := range builtin {
		if s, ok := n.(string); ok {
			names[s] = true
		}
	}
	for _, want := range []string{"browser_capture", "hub_inbox", "hub_delegate", "hub_delegation", "memory_recall", "eval", "skill"} {
		if !names[want] {
			t.Fatalf("tool %q tidak ada di /api/tools", want)
		}
	}
	if _, ok := out["tools"]; !ok {
		t.Fatal("kunci tools hilang")
	}
	if _, ok := out["mcp"]; !ok {
		t.Fatal("kunci mcp hilang")
	}
}

// TestContractSSEEventShape: payload event SSE adalah JSON dengan
// type=state, roomId, dan at (RFC3339) — kontrak yang dipakai
// frontend untuk refetch.
func TestContractSSEEventShape(t *testing.T) {
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)
	f.app.broadcastEvent("state", "room-utama")
	got := sseReadUntil(t, reader, "data: ", 3*time.Second)
	idx := strings.Index(got, "data: ")
	line := strings.TrimSpace(got[idx+len("data: "):])
	if nl := strings.Index(line, "\n"); nl >= 0 {
		line = line[:nl]
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(line), &payload); err != nil {
		t.Fatalf("payload SSE bukan JSON: %v (%q)", err, line)
	}
	if payload["type"] != "state" {
		t.Fatalf("type = %v", payload["type"])
	}
	if payload["roomId"] != "room-utama" {
		t.Fatalf("roomId = %v", payload["roomId"])
	}
	at, _ := payload["at"].(string)
	if _, err := time.Parse(time.RFC3339, at); err != nil {
		t.Fatalf("at = %q bukan RFC3339: %v", at, err)
	}
	if !strings.Contains(got, "event: state") {
		t.Fatalf("baris event hilang: %q", got)
	}
}

// TestContractBackupShape: GET /api/backup adalah JSON data utuh
// dengan semua rahasia dikosongkan (kunci provider, settings, token
// pekerja) dan header unduhan.
func TestContractBackupShape(t *testing.T) {
	f := setup(t, nil)
	status, raw, header := f.raw("GET", "/api/backup", nil, "")
	if status != 200 {
		t.Fatalf("backup = %d", status)
	}
	if cd := header.Get("Content-Disposition"); !strings.Contains(cd, "cadangan-musehood.json") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("backup bukan JSON: %v", err)
	}
	for _, key := range []string{"version", "seats", "settings", "providers", "messages", "rooms"} {
		if _, ok := doc[key]; !ok {
			t.Fatalf("kunci %q hilang dari backup", key)
		}
	}
	settings, _ := doc["settings"].(map[string]any)
	for _, secretKey := range []string{"apiKey", "pinHash", "apiToken", "telegramBotToken", "githubToken"} {
		if v, _ := settings[secretKey].(string); v != "" {
			t.Fatalf("settings.%s bocor di backup: %q", secretKey, v)
		}
	}
	if v, _ := doc["workerToken"].(string); v != "" {
		t.Fatal("workerToken bocor di backup")
	}
	providers, _ := doc["providers"].([]any)
	if len(providers) == 0 {
		t.Fatal("providers kosong di backup")
	}
	for _, p := range providers {
		pm, _ := p.(map[string]any)
		if v, _ := pm["apiKey"].(string); v != "" {
			t.Fatalf("apiKey provider bocor di backup: %q", v)
		}
	}
	if strings.Contains(string(raw), secret) {
		t.Fatal("kunci fixture bocor di backup")
	}
}

// TestContractChainsShape: rantai dengan field pendalaman (group,
// condition, retries, schedule) tersimpan dan terbaca kembali utuh
// lewat GET /api/chains.
func TestContractChainsShape(t *testing.T) {
	f := setup(t, nil)
	out := f.api("POST", "/api/chains", object{
		"name": "Kontrak",
		"steps": []object{
			{"seatCode": "M01", "instruction": "langkah satu", "group": 1, "retries": 2, "retryBackoffMs": 10},
			{"seatCode": "M02", "instruction": "langkah dua", "group": 1, "condition": "contains:halo"},
		},
		"schedule":      "0 9 * * *",
		"scheduleInput": "mulai",
	}, 201)
	if out["nextRunAt"] == nil || out["nextRunAt"] == "" {
		t.Fatalf("nextRunAt tidak dihitung: %v", out)
	}
	list := f.api("GET", "/api/chains", nil, 200)
	chains, _ := list["chains"].([]any)
	if len(chains) != 1 {
		t.Fatalf("chains = %v", list)
	}
	c, _ := chains[0].(map[string]any)
	if c["name"] != "Kontrak" || c["schedule"] != "0 9 * * *" || c["scheduleInput"] != "mulai" {
		t.Fatalf("rantai terbaca beda: %v", c)
	}
	steps, _ := c["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("steps = %v", c)
	}
	s0, _ := steps[0].(map[string]any)
	if s0["group"] != float64(1) || s0["retries"] != float64(2) {
		t.Fatalf("step0 group/retries = %v", s0)
	}
	s1, _ := steps[1].(map[string]any)
	if s1["condition"] != "contains:halo" {
		t.Fatalf("step1 condition = %v", s1)
	}
}

// --- API endpoint ---

// TestAPIEventsHeaders: header stream SSE sesuai kontrak proxy
// (tanpa cache, tanpa buffering) dan baris pembuka terkirim segera.
func TestAPIEventsHeaders(t *testing.T) {
	f := setup(t, nil)
	req, err := http.NewRequest(http.MethodGet, f.server.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control = %q, mau no-cache", cc)
	}
	if xb := res.Header.Get("X-Accel-Buffering"); xb != "no" {
		t.Fatalf("X-Accel-Buffering = %q, mau no", xb)
	}
	if conn := res.Header.Get("Connection"); conn != "keep-alive" {
		t.Fatalf("Connection = %q, mau keep-alive", conn)
	}
	buf := make([]byte, 32)
	n, _ := res.Body.Read(buf)
	if string(buf[:n]) != ": terhubung\n\n" {
		t.Fatalf("baris pembuka = %q", buf[:n])
	}
}

// TestAPIChainsValidationNewFields: validasi field pendalaman rantai
// di endpoint — retries/grup/backoff di luar rentang, kondisi tak
// dikenal, cron rusak, dan jadwal tanpa input semuanya 400 dengan
// pesan {error}.
func TestAPIChainsValidationNewFields(t *testing.T) {
	f := setup(t, nil)
	base := func(step object) object {
		return object{"name": "Uji", "steps": []object{step}}
	}
	ok := object{"seatCode": "M01", "instruction": "kerja"}
	cases := []struct {
		name string
		body object
	}{
		{"retries 9", base(object{"seatCode": "M01", "instruction": "kerja", "retries": 9})},
		{"retries -1", base(object{"seatCode": "M01", "instruction": "kerja", "retries": -1})},
		{"grup 7", base(object{"seatCode": "M01", "instruction": "kerja", "group": 7})},
		{"backoff 60001", base(object{"seatCode": "M01", "instruction": "kerja", "retryBackoffMs": 60001})},
		{"kondisi bogus", base(object{"seatCode": "M01", "instruction": "kerja", "condition": "bogus"})},
		{"kondisi contains kosong", base(object{"seatCode": "M01", "instruction": "kerja", "condition": "contains:"})},
		{"cron rusak", object{"name": "Uji", "steps": []object{ok}, "schedule": "bukan cron", "scheduleInput": "x"}},
		{"jadwal tanpa input", object{"name": "Uji", "steps": []object{ok}, "schedule": "* * * * *"}},
		{"ruang jadwal tak dikenal", object{"name": "Uji", "steps": []object{ok}, "schedule": "* * * * *", "scheduleInput": "x", "scheduleRoomId": "ruang-ngawur"}},
	}
	for _, tc := range cases {
		out := f.api("POST", "/api/chains", tc.body, 400)
		if msg, _ := out["error"].(string); msg == "" {
			t.Fatalf("%s: respons 400 tanpa pesan error: %v", tc.name, out)
		}
	}
	// Yang sah tetap diterima.
	f.api("POST", "/api/chains", object{
		"name": "Sah", "steps": []object{{"seatCode": "M01", "instruction": "kerja", "retries": 3, "group": 2, "condition": "notempty"}},
		"schedule": "*/15 * * * *", "scheduleInput": "jalan",
	}, 201)
}

// TestAPIGitHubIssuesStateClosedAll: state closed/all diteruskan ke
// API GitHub dan label PR di dalam daftar issue tetap dibedakan
// (melengkapi TestDeepGitHubIssuePRList yang menguji open).
func TestAPIGitHubIssuesStateClosedAll(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	var states []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		states = append(states, r.URL.Path+"?state="+r.URL.Query().Get("state"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"number":9,"title":"Sudah beres","state":"closed","user":{"login":"siti"},"html_url":"https://github.com/o/r/issues/9"}]`)
	}))
	defer server.Close()
	t.Setenv("MUSEHOOD_GITHUB_API", server.URL)

	out := ompRun(t, f, ctx, "github_read", "issues o/r closed")
	if !strings.Contains(out, "issue #9 Sudah beres") {
		t.Fatalf("issues closed = %q", out)
	}
	out = ompRun(t, f, ctx, "github_read", "prs o/r all")
	if !strings.Contains(out, "PR #9") {
		t.Fatalf("prs all = %q", out)
	}
	want := []string{"/repos/o/r/issues?state=closed", "/repos/o/r/pulls?state=all"}
	if strings.Join(states, ",") != strings.Join(want, ",") {
		t.Fatalf("query diteruskan = %v, mau %v", states, want)
	}
}

// TestAPIEventsSlowSubscriberDropped: pelanggan SSE yang tidak
// membaca (buffer penuh) dilewati tanpa memblokir pelanggan lain
// maupun broadcast berikutnya.
func TestAPIEventsSlowSubscriberDropped(t *testing.T) {
	f := setup(t, nil)
	// Pelanggan lambat: kanal buffer 1 yang tidak pernah dibaca.
	slow := &sseSubscriber{ch: make(chan string, 1)}
	f.app.sseMu.Lock()
	if f.app.sseSubs == nil {
		f.app.sseSubs = map[*sseSubscriber]bool{}
	}
	f.app.sseSubs[slow] = true
	f.app.sseMu.Unlock()
	defer func() {
		f.app.sseMu.Lock()
		delete(f.app.sseSubs, slow)
		f.app.sseMu.Unlock()
	}()

	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)

	// Isi buffer pelanggan lambat lalu broadcast beruntun: tidak boleh
	// memblokir, pelanggan sehat tetap menerima.
	start := time.Now()
	for i := 0; i < 20; i++ {
		f.app.sseMu.Lock()
		f.app.sendEventLocked("state", "room-utama")
		f.app.sseMu.Unlock()
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("broadcast dengan pelanggan lambat memblokir %v", d)
	}
	sseReadUntil(t, reader, `"type":"state"`, 3*time.Second)
}
