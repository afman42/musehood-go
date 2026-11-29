package musehood

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// --- Pendalaman tes 8 kategori (30 Nov 2026): Contract + API +
// Integration + E2E service + Database ---

// authAPI memanggil API fixture dengan header sesi (cookie + sesi
// halaman) dan mengembalikan badan JSON terurai.
func authAPI(t *testing.T, f fixture, method, path string, body any, headers map[string]string, want int) object {
	t.Helper()
	status, _, raw := doRaw(t, method, f.server.URL+path, body, headers)
	if status != want {
		t.Fatalf("%s %s = %d, mau %d: %s", method, path, status, want, raw)
	}
	var out object
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s %s: JSON tidak valid: %v", method, path, err)
	}
	return out
}

// stringList mengubah []any berisi string menjadi []string.
func stringList(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// TestContractToolsSandboxField: GET /api/tools memuat field sandbox
// {available, mode, reason} yang konsisten (mode bubblewrap hanya bila
// available; fallback selalu membawa alasan).
func TestContractToolsSandboxField(t *testing.T) {
	f := setup(t, nil)
	out := f.api("GET", "/api/tools", nil, 200)
	sb, ok := out["sandbox"].(map[string]any)
	if !ok {
		t.Fatalf("field sandbox hilang/bukan objek: %v", out["sandbox"])
	}
	available, ok := sb["available"].(bool)
	if !ok {
		t.Fatalf("sandbox.available bukan bool: %v", sb["available"])
	}
	mode, _ := sb["mode"].(string)
	reason, _ := sb["reason"].(string)
	switch mode {
	case "bubblewrap":
		if !available {
			t.Fatalf("mode bubblewrap tapi available=false: %v", sb)
		}
	case "fallback":
		if available {
			t.Fatalf("mode fallback tapi available=true: %v", sb)
		}
		if reason == "" {
			t.Fatal("mode fallback wajib membawa reason")
		}
	default:
		t.Fatalf("mode sandbox tidak dikenal: %q", mode)
	}
}

// TestContractSeatHealthJSONShape: bentuk JSON seat.health di
// /api/state — ok bool, checkedAt RFC3339, error hanya saat tidak ok,
// dan kursi yang belum dicek tidak membawa kunci health (omitempty).
func TestContractSeatHealthJSONShape(t *testing.T) {
	app := newSeatHealthApp(t)
	app.healthMu.Lock()
	app.health["p-baik"] = providerHealth{OK: true, LatencyMs: 12, CheckedAt: now()}
	app.health["p-buruk"] = providerHealth{OK: false, LatencyMs: 3, CheckedAt: now(), Error: "koneksi ditolak"}
	app.healthMu.Unlock()

	server := httptest.NewServer(app)
	defer server.Close()
	status, _, raw := doRaw(t, "GET", server.URL+"/api/state", nil, nil)
	if status != 200 {
		t.Fatalf("state = %d %s", status, raw)
	}
	var state struct {
		Seats []map[string]any `json:"seats"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	byCode := map[string]map[string]any{}
	for _, s := range state.Seats {
		if code, _ := s["code"].(string); code != "" {
			byCode[code] = s
		}
	}

	opus := byCode["M10"]
	health, ok := opus["health"].(map[string]any)
	if !ok {
		t.Fatalf("M10 harus membawa health: %v", opus)
	}
	if health["ok"] != true {
		t.Fatalf("M10 health.ok = %v", health["ok"])
	}
	if _, hasErr := health["error"]; hasErr {
		t.Fatalf("health OK tidak boleh membawa error: %v", health)
	}
	checkedAt, _ := health["checkedAt"].(string)
	if _, err := time.Parse(time.RFC3339Nano, checkedAt); err != nil {
		t.Fatalf("checkedAt bukan RFC3339: %q", checkedAt)
	}
	if _, isNum := health["latencyMs"].(float64); !isNum {
		t.Fatalf("latencyMs bukan angka: %v", health["latencyMs"])
	}

	plamo := byCode["M01"]
	health, ok = plamo["health"].(map[string]any)
	if !ok || health["ok"] != false || health["error"] != "koneksi ditolak" {
		t.Fatalf("M01 health harus error koneksi ditolak: %v", plamo["health"])
	}

	if _, has := byCode["MUSE"]["health"]; has {
		t.Fatalf("kursi belum dicek tidak boleh membawa health: %v", byCode["MUSE"])
	}
}

// TestAPITemplateUpdate: endpoint update template (sebelumnya 0%
// coverage — UI hanya membuat/menghapus) — update parsial terbaca
// kembali, id gaib 404, kursi gaib ditolak 400.
func TestAPITemplateUpdate(t *testing.T) {
	f := setup(t, nil)
	created := f.api("POST", "/api/templates", object{"name": "Awal", "seats": []any{"M01", "M02"}, "instruction": "Instruksi awal."}, 201)
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("template tanpa id: %v", created)
	}

	updated := f.api("POST", "/api/templates/"+id, object{"name": "Baru", "instruction": "Instruksi baru."}, 200)
	if updated["name"] != "Baru" || updated["instruction"] != "Instruksi baru." {
		t.Fatalf("hasil update = %v", updated)
	}
	list := f.api("GET", "/api/templates", nil, 200)
	items := asObjects(list["templates"])
	if len(items) != 1 || items[0]["name"] != "Baru" {
		t.Fatalf("daftar sesudah update = %v", list)
	}
	// Seats tidak berubah oleh update parsial.
	if seats := stringList(items[0]["seats"]); len(seats) != 2 || seats[0] != "M01" {
		t.Fatalf("seats berubah oleh update parsial: %v", items[0]["seats"])
	}

	f.api("POST", "/api/templates/id-gaib", object{"name": "X"}, 404)
	f.api("POST", "/api/templates/"+id, object{"seats": []any{"ZZZ"}}, 400)
}

// TestAPILockGetDoesNotLock: GET /api/lock tidak boleh menggugurkan
// sesi halaman (kunci hanya lewat POST) — kontrak keamanan agar tautan
// GET tidak bisa mengunci sesi pemilik.
func TestAPILockGetDoesNotLock(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	status, header, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("login = %d %s", status, raw)
	}
	auth := sessionHeaders(t, header, raw)

	if status, _, _ := doRaw(t, "GET", base+"/api/lock", nil, auth); status == 200 {
		t.Fatal("GET /api/lock tidak boleh 200")
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, auth); status != 200 {
		t.Fatalf("sesi gugur oleh GET /api/lock: state = %d", status)
	}
}

// TestEphemeralStateNotPersisted (Database): kesehatan provider dan id
// sesi halaman hanya hidup di memori — sesudah save, data.json mentah
// tidak memuat keduanya.
func TestEphemeralStateNotPersisted(t *testing.T) {
	dir := t.TempDir()
	app, err := New(Options{
		DataDir:      dir,
		Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		PollInterval: 5 * time.Millisecond,
		MuseWait:     150 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)

	app.healthMu.Lock()
	app.health["p-uji"] = providerHealth{OK: false, CheckedAt: now(), Error: "penanda-ephemeral-9"}
	app.healthMu.Unlock()
	pageSession, err := app.newPageSession()
	if err != nil {
		t.Fatal(err)
	}

	app.mu.Lock()
	err = app.saveLocked()
	app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "penanda-ephemeral-9") || strings.Contains(string(raw), `"health"`) {
		t.Fatal("kesehatan provider bocor ke data.json")
	}
	if strings.Contains(string(raw), pageSession) {
		t.Fatal("id sesi halaman bocor ke data.json")
	}
}

// TestHealthLoopAutoCheck (Integration): healthLoop memeriksa provider
// secara otomatis sesudah start tanpa pemanggilan manual — provider
// stub lokal yang sehat terisi OK di peta kesehatan.
func TestHealthLoopAutoCheck(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"model-a"}]}`))
	}))
	defer stub.Close()

	app, err := New(Options{
		DataDir:      t.TempDir(),
		Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		PollInterval: 5 * time.Millisecond,
		MuseWait:     150 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	app.mu.Lock()
	app.data.Providers = []gatewayProvider{
		{ID: "p-stub", Name: "Stub", BaseURL: stub.URL + "/v1", Protocol: "openai", APIKey: "kunci-stub"},
	}
	app.data.Settings.ActiveProviderID = "p-stub"
	app.mu.Unlock()

	deadline := time.Now().Add(20 * time.Second)
	for {
		app.healthMu.Lock()
		h, ok := app.health["p-stub"]
		app.healthMu.Unlock()
		if ok {
			if !h.OK {
				t.Fatalf("health stub harus OK, dapat error %q", h.Error)
			}
			if h.CheckedAt == "" {
				t.Fatal("checkedAt kosong")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("healthLoop tidak memeriksa provider dalam 20 detik")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestE2EPINLockHealthFlow (E2E service): alur layanan utuh lewat
// HTTP — set PIN, login, cek kesehatan provider manual, state memuat
// health, kunci, terkunci 401, login lagi terbuka.
func TestE2EPINLockHealthFlow(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	status, header, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("login = %d %s", status, raw)
	}
	auth := sessionHeaders(t, header, raw)

	state := authAPI(t, f, "GET", "/api/state", nil, auth, 200)
	providers := asObjects(state["providers"])
	if len(providers) == 0 {
		t.Fatal("tidak ada provider di state")
	}
	pid, _ := providers[0]["id"].(string)
	if pid == "" {
		t.Fatalf("provider tanpa id: %v", providers[0])
	}
	checked := authAPI(t, f, "POST", "/api/providers/"+pid+"/health", object{}, auth, 200)
	health, ok := checked["health"].(map[string]any)
	if !ok || health["ok"] != true {
		t.Fatalf("cek kesehatan gateway mock harus OK: %v", checked)
	}

	// State kini memuat health pada kursi gateway (provider aktif).
	state = authAPI(t, f, "GET", "/api/state", nil, auth, 200)
	foundHealth := false
	for _, s := range asObjects(state["seats"]) {
		if h, ok := s["health"].(map[string]any); ok && h["ok"] == true {
			foundHealth = true
		}
	}
	if !foundHealth {
		t.Fatal("tidak ada kursi dengan health OK di state sesudah cek")
	}

	// Kunci → terkunci → login lagi → terbuka.
	if status, _, raw := doRaw(t, "POST", base+"/api/lock", object{}, auth); status != 200 {
		t.Fatalf("lock = %d %s", status, raw)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, auth); status != 401 {
		t.Fatalf("state sesudah lock = %d, mau 401", status)
	}
	status, header, raw = doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("login lagi = %d %s", status, raw)
	}
	auth = sessionHeaders(t, header, raw)
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, auth); status != 200 {
		t.Fatalf("state sesudah login lagi = %d, mau 200", status)
	}
}
