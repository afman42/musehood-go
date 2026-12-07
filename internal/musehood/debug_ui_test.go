package musehood

// Tes panel Debug (#34): breakpoint tertunda, filter breakpoint
// nonaktif, dan alur API penuh lewat server DAP palsu (tanpa delve
// asli): launch → breakpoint → watch/evaluate → step → stop.

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDebugPendingBreakpoints(t *testing.T) {
	room := "room-uji-debug"
	addPendingBreakpoint(room, "p1", debugBreakpoint{Path: "/p/main.go", Line: 3})
	addPendingBreakpoint(room, "p1", debugBreakpoint{Path: "/p/main.go", Line: 3, Condition: "x > 1"})
	addPendingBreakpoint(room, "p1", debugBreakpoint{Path: "/p/util.go", Line: 9})
	addPendingBreakpoint(room, "p2", debugBreakpoint{Path: "/p/main.go", Line: 3})

	bps := pendingBreakpointsFor(room, "p1")
	if len(bps) != 2 {
		t.Fatalf("breakpoint tertunda p1 = %d, mau 2", len(bps))
	}
	if bps[0].Condition != "x > 1" {
		t.Fatalf("pasang ulang tidak memperbarui kondisi: %+v", bps[0])
	}
	if !togglePendingBreakpoint(room, "p1", "/p/main.go", 3, false) {
		t.Fatal("toggle breakpoint tertunda gagal")
	}
	if bps := pendingBreakpointsFor(room, "p1"); !bps[0].Disabled {
		t.Fatal("breakpoint harus nonaktif sesudah toggle")
	}
	if !removePendingBreakpoint(room, "p1", "/p/util.go", 9) {
		t.Fatal("hapus breakpoint tertunda gagal")
	}
	if len(pendingBreakpointsFor(room, "p1")) != 1 {
		t.Fatal("hapus breakpoint tertunda tidak mengurangi daftar")
	}
	if removePendingBreakpoint(room, "p1", "/p/tidak-ada.go", 1) {
		t.Fatal("hapus breakpoint yang tidak ada harus gagal")
	}
}

func TestDebugBreakpointPointsEnabled(t *testing.T) {
	bps := []debugBreakpoint{
		{Path: "/p/main.go", Line: 3},
		{Path: "/p/main.go", Line: 5, Disabled: true},
		{Path: "/p/main.go", Line: 7, Condition: "x > 0"},
	}
	points := breakpointPoints(bps)
	if len(points) != 2 {
		t.Fatalf("breakpoint aktif terkirim = %d, mau 2", len(points))
	}
	if points[0]["line"] != 3 || points[1]["line"] != 7 {
		t.Fatalf("baris terkirim salah: %v", points)
	}
	if points[1]["condition"] != "x > 0" {
		t.Fatalf("kondisi tidak ikut terkirim: %v", points[1])
	}
}

// debugAPICall memanggil handler panel Debug seperti HTTP biasa.
func debugAPICall(t *testing.T, f fixture, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	status, payload, err := f.app.debugUI(rec, req)
	if err != nil {
		if apiErr, ok := err.(*apiError); ok {
			return apiErr.status, map[string]any{"error": apiErr.message}
		}
		t.Fatalf("debugUI %s: %v", path, err)
	}
	var out map[string]any
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			t.Fatalf("debugUI %s: JSON tidak valid: %v", path, err)
		}
	}
	return status, out
}

func TestDebugUIFakeDAP(t *testing.T) {
	f := setup(t, nil)
	script := filepath.Join(t.TempDir(), "fake-dlv")
	if err := os.WriteFile(script, []byte(fakeDAPServer), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSEHOOD_DLV", script)
	ompWriteProjectFile(t, f, "debug-panel", "main.go", "package main\n\nfunc main() {}\n")
	room := defaultRoomID
	project := "debug-panel"

	// Tanpa sesi: state kosong, breakpoint tertunda tercatat.
	status, out := debugAPICall(t, f, "GET", "/api/debug/state?room="+room+"&project="+project, nil)
	if status != 200 {
		t.Fatalf("state tanpa sesi = %d: %v", status, out)
	}
	if out["active"] != false {
		t.Fatalf("state tanpa sesi harus active=false: %v", out)
	}
	status, out = debugAPICall(t, f, "POST", "/api/debug/breakpoint", map[string]any{
		"room": room, "project": project, "file": "main.go", "line": 6,
	})
	if status != 200 || !strings.Contains(out["message"].(string), "tercatat") {
		t.Fatalf("breakpoint sebelum launch = %d: %v", status, out)
	}

	// Launch (persetujuan otomatis seperti tool).
	done := make(chan struct{})
	go func() {
		defer close(done)
		status, out := debugAPICall(t, f, "POST", "/api/debug/launch", map[string]any{
			"room": room, "project": project, "program": ".",
		})
		if status != 200 {
			t.Errorf("launch = %d: %v", status, out)
			return
		}
		if !strings.Contains(out["message"].(string), "Sesi debug dimulai") {
			t.Errorf("launch = %v", out)
		}
	}()
	ompApproveNext(t, f, "")
	<-done

	// Breakpoint tertunda ikut terbawa ke sesi dan terverifikasi.
	status, out = debugAPICall(t, f, "GET", "/api/debug/state?room="+room+"&project="+project, nil)
	if status != 200 {
		t.Fatalf("state sesudah launch = %d: %v", status, out)
	}
	if out["active"] != true || out["stopped"] != true {
		t.Fatalf("state sesudah launch harus aktif + berhenti: %v", out)
	}
	bps, _ := out["breakpoints"].([]any)
	if len(bps) != 1 {
		t.Fatalf("breakpoint sesi = %d, mau 1: %v", len(bps), out["breakpoints"])
	}
	if bp, _ := bps[0].(map[string]any); bp["verified"] != true {
		t.Fatalf("breakpoint harus terverifikasi: %v", bp)
	}
	vars, _ := out["variables"].([]any)
	if len(vars) != 1 {
		t.Fatalf("variabel = %d, mau 1: %v", len(vars), out["variables"])
	}
	if v, _ := vars[0].(map[string]any); v["name"] != "x" || v["value"] != "42" {
		t.Fatalf("variabel lokal salah: %v", v)
	}
	stack, _ := out["stack"].([]any)
	if len(stack) == 0 {
		t.Fatal("stack trace kosong")
	}
	if frame, _ := stack[0].(map[string]any); frame["line"] != float64(6) {
		t.Fatalf("baris berhenti = %v, mau 6", frame["line"])
	}

	// Nonaktifkan breakpoint, lalu aktifkan lagi.
	status, out = debugAPICall(t, f, "POST", "/api/debug/breakpoint/toggle", map[string]any{
		"room": room, "project": project, "file": "main.go", "line": 6, "enabled": false,
	})
	if status != 200 {
		t.Fatalf("toggle breakpoint = %d: %v", status, out)
	}
	_, out = debugAPICall(t, f, "GET", "/api/debug/state?room="+room+"&project="+project, nil)
	bps, _ = out["breakpoints"].([]any)
	if bp, _ := bps[0].(map[string]any); bp["enabled"] != false {
		t.Fatalf("breakpoint harus nonaktif: %v", bp)
	}
	status, _ = debugAPICall(t, f, "POST", "/api/debug/breakpoint/toggle", map[string]any{
		"room": room, "project": project, "file": "main.go", "line": 6, "enabled": true,
	})
	if status != 200 {
		t.Fatalf("toggle balik breakpoint = %d", status)
	}

	// Watch: tambah lalu nilai terhitung benar (x=42 → x*2=84).
	status, out = debugAPICall(t, f, "POST", "/api/debug/watch", map[string]any{
		"room": room, "expression": "x * 2",
	})
	if status != 200 {
		t.Fatalf("tambah watch = %d: %v", status, out)
	}
	state, _ := out["state"].(map[string]any)
	watches, _ := state["watches"].([]any)
	if len(watches) != 1 {
		t.Fatalf("watch = %d, mau 1: %v", len(watches), state["watches"])
	}
	if w, _ := watches[0].(map[string]any); w["value"] != "84" {
		t.Fatalf("nilai watch = %v, mau 84", w)
	}
	status, out = debugAPICall(t, f, "POST", "/api/debug/evaluate", map[string]any{
		"room": room, "expression": "x * 2",
	})
	if status != 200 || out["value"] != "84" {
		t.Fatalf("evaluate x * 2 = %d: %v", status, out)
	}
	// Watch ganda ditolak.
	status, _ = debugAPICall(t, f, "POST", "/api/debug/watch", map[string]any{
		"room": room, "expression": "x * 2",
	})
	if status != 400 {
		t.Fatalf("watch ganda harus 400, dapat %d", status)
	}
	// Hapus watch.
	status, out = debugAPICall(t, f, "POST", "/api/debug/watch/remove", map[string]any{
		"room": room, "expression": "x * 2",
	})
	if status != 200 {
		t.Fatalf("hapus watch = %d: %v", status, out)
	}

	// Step continue: program berhenti lagi (server palsu).
	status, out = debugAPICall(t, f, "POST", "/api/debug/step", map[string]any{
		"room": room, "action": "continue",
	})
	if status != 200 || !strings.Contains(out["message"].(string), "berhenti") {
		t.Fatalf("step continue = %d: %v", status, out)
	}
	// Aksi langkah salah ditolak.
	status, _ = debugAPICall(t, f, "POST", "/api/debug/step", map[string]any{
		"room": room, "action": "lompat",
	})
	if status != 400 {
		t.Fatalf("aksi langkah salah harus 400, dapat %d", status)
	}

	// Hapus breakpoint.
	status, _ = debugAPICall(t, f, "POST", "/api/debug/breakpoint/remove", map[string]any{
		"room": room, "project": project, "file": "main.go", "line": 6,
	})
	if status != 200 {
		t.Fatalf("hapus breakpoint = %d", status)
	}
	_, out = debugAPICall(t, f, "GET", "/api/debug/state?room="+room+"&project="+project, nil)
	bps, _ = out["breakpoints"].([]any)
	if len(bps) != 0 {
		t.Fatalf("breakpoint sesudah hapus = %d, mau 0", len(bps))
	}

	// Stop: sesi hilang.
	status, out = debugAPICall(t, f, "POST", "/api/debug/stop", map[string]any{"room": room})
	if status != 200 || !strings.Contains(out["message"].(string), "dihentikan") {
		t.Fatalf("stop = %d: %v", status, out)
	}
	_, out = debugAPICall(t, f, "GET", "/api/debug/state?room="+room+"&project="+project, nil)
	if out["active"] != false {
		t.Fatalf("state sesudah stop harus active=false: %v", out)
	}
	// Step tanpa sesi ditolak.
	status, _ = debugAPICall(t, f, "POST", "/api/debug/step", map[string]any{
		"room": room, "action": "continue",
	})
	if status != 400 {
		t.Fatalf("step tanpa sesi harus 400, dapat %d", status)
	}
}
