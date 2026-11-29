package musehood

import (
	"context"
	"strings"
	"testing"
	"time"
)

// mockSandboxUnavailable mengganti deteksi bwrap agar selalu gagal
// (mensimulasikan VPS tanpa user namespace).
func mockSandboxUnavailable(t *testing.T) {
	t.Helper()
	old := bwrapProbeFunc
	bwrapProbeFunc = func() (bool, string) { return false, "mock: creating new namespace failed: Permission denied" }
	t.Cleanup(func() { bwrapProbeFunc = old })
}

// approveNext menunggu satu persetujuan tertunda lalu menyetujuinya.
func approveNext(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pending := app.pendingApprovals(); len(pending) == 1 {
			if !app.decideApproval(pending[0].ID, true) {
				t.Fatal("decideApproval gagal")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("persetujuan tidak muncul")
}

func TestSandboxProbeEnvOverride(t *testing.T) {
	t.Setenv("MUSEHOOD_NO_BWRAP", "1")
	if ok, reason := probeBwrap(); ok || !strings.Contains(reason, "MUSEHOOD_NO_BWRAP") {
		t.Fatalf("probeBwrap dengan env override = %v, %q", ok, reason)
	}
}

func TestSandboxStatusMock(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	if app.sandboxAvailable() {
		t.Fatal("sandbox harus tidak tersedia dengan mock gagal")
	}
	if note := app.sandboxNote(); !strings.Contains(note, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("sandboxNote = %q", note)
	}
	// Deteksi di-cache: panggilan kedua tidak menjalankan probe lagi.
	calls := 0
	bwrapProbeFunc = func() (bool, string) { calls++; return true, "" }
	if app.sandboxAvailable() || calls != 0 {
		t.Fatalf("deteksi harus ter-cache: available=%v calls=%d", app.sandboxAvailable(), calls)
	}
}

func TestRunCodeFallbackRequiresApproval(t *testing.T) {
	mockSandboxUnavailable(t)
	oldTimeout := approvalTimeout
	approvalTimeout = 300 * time.Millisecond
	t.Cleanup(func() { approvalTimeout = oldTimeout })

	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}
	// Kode aman pun harus meminta persetujuan dalam mode cadangan;
	// tanpa persetujuan (kedaluwarsa) kode tidak dijalankan.
	out := app.toolRunCode(context.Background(), s, "python\nprint(6 * 7)")
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("run_code mode cadangan tanpa persetujuan = %q", out)
	}
}

func TestRunCodeFallbackApprovedRuns(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}

	done := make(chan string, 1)
	go func() { done <- app.toolRunCode(context.Background(), s, "python\nprint(6 * 7)") }()
	approveNext(t, app)
	out := <-done
	if !strings.Contains(out, "42") {
		t.Fatalf("run_code mode cadangan = %q", out)
	}
	if !strings.Contains(out, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("hasil mode cadangan harus memuat catatan sandbox: %q", out)
	}
}

func TestRunCodeSandboxAvailableNoApproval(t *testing.T) {
	if ok, reason := probeBwrap(); !ok {
		t.Skipf("bwrap tidak tersedia di lingkungan tes: %s", reason)
	}
	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}
	out := app.toolRunCode(context.Background(), s, "python\nprint(6 * 7)")
	if !strings.Contains(out, "42") {
		t.Fatalf("run_code jalur bwrap = %q", out)
	}
	if strings.Contains(out, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("jalur bwrap tidak boleh memuat catatan cadangan: %q", out)
	}
	if len(app.pendingApprovals()) != 0 {
		t.Fatal("kode aman di jalur bwrap tidak boleh meminta persetujuan")
	}
}

func TestExecInProjectFallback(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	dir := t.TempDir()

	out, err := app.execInProject(context.Background(), dir, []string{"python3", "-c", "print('halo-proyek')"}, 30, nil)
	if err != nil || !strings.Contains(out, "halo-proyek") {
		t.Fatalf("execInProject mode cadangan = %q, err=%v", out, err)
	}

	// Timeout dihormati: sleep 5 dengan batas 1 detik harus gagal cepat.
	start := time.Now()
	_, err = app.execInProject(context.Background(), dir, []string{"sleep", "5"}, 1, nil)
	if err == nil {
		t.Fatal("sleep 5 dengan timeout 1 detik harus error")
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("timeout tidak dihormati: %v", elapsed)
	}
}

func TestExecuteRPCFallback(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	handler := func(name, arg string) string { return "hasil-rpc" }
	out := app.executeCodeRPC(context.Background(), `console.log("halo-rpc")`, handler)
	if !strings.Contains(out, "halo-rpc") {
		t.Fatalf("execute RPC mode cadangan = %q", out)
	}
	if !strings.Contains(out, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("hasil execute mode cadangan harus memuat catatan sandbox: %q", out)
	}
}

func TestEvalFallback(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	s := seat{Code: "M99", Name: "UjiEval"}
	defer app.toolEval(context.Background(), s, "python\nreset")

	done := make(chan string, 1)
	go func() { done <- app.toolEval(context.Background(), s, "python\nprint(2 + 3)") }()
	approveNext(t, app)
	out := <-done
	if !strings.Contains(out, "5") {
		t.Fatalf("eval mode cadangan = %q", out)
	}
	if !strings.Contains(out, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("hasil eval mode cadangan harus memuat catatan sandbox: %q", out)
	}
}

func TestRunServerFallbackApproval(t *testing.T) {
	mockSandboxUnavailable(t)
	oldTimeout := approvalTimeout
	approvalTimeout = 300 * time.Millisecond
	t.Cleanup(func() { approvalTimeout = oldTimeout })

	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}

	// Tanpa persetujuan: server tidak dijalankan.
	out := app.toolRunServer(context.Background(), s, "python3 -m http.server")
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("run_server mode cadangan tanpa persetujuan = %q", out)
	}

	// Dengan persetujuan: server berjalan, lalu dihentikan.
	approvalTimeout = 10 * time.Second
	done := make(chan string, 1)
	go func() { done <- app.toolRunServer(context.Background(), s, "python3 -m http.server") }()
	approveNext(t, app)
	out = <-done
	if !strings.Contains(out, "berjalan di http://127.0.0.1:") {
		t.Fatalf("run_server mode cadangan dengan persetujuan = %q", out)
	}
	if !strings.Contains(out, "sandbox bubblewrap tidak tersedia") {
		t.Fatalf("pesan server mode cadangan harus memuat catatan sandbox: %q", out)
	}
	out = app.toolRunServer(context.Background(), s, "stop")
	if !strings.Contains(out, "dihentikan") {
		t.Fatalf("stop server = %q", out)
	}
}
