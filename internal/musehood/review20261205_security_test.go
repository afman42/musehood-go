package musehood

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestLoginEmptyTOTPCountsAsFailure: PIN benar + kode TOTP kosong
// harus dihitung kegagalan rate-limit. Tanpa itu, pesan "Kode TOTP
// diperlukan" menjadi oracle untuk menebak PIN tanpa batas.
func TestLoginEmptyTOTPCountsAsFailure(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	status, pinHeader, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, pinHeader, raw)

	status, _, raw = doRaw(t, "POST", base+"/api/totp/setup", object{}, auth)
	if status != 200 {
		t.Fatalf("totp setup = %d %s", status, raw)
	}
	var setupOut struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &setupOut); err != nil || setupOut.Secret == "" {
		t.Fatalf("respons setup tidak berisi secret: %s", raw)
	}
	code, err := totpCodeAt(setupOut.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/enable", object{"secret": setupOut.Secret, "code": code}, auth); status != 200 {
		t.Fatalf("enable = %d %s", status, raw)
	}

	// Lima kali PIN benar tanpa kode TOTP: tiap kali 401 dengan
	// pesan yang sama seperti sebelumnya (UX tidak berubah).
	for i := 0; i < loginMaxFailures; i++ {
		status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
		if status != 401 || !strings.Contains(string(raw), "Kode TOTP diperlukan") {
			t.Fatalf("percobaan %d = %d %s", i, status, raw)
		}
	}
	// Percobaan berikutnya harus terblokir rate-limit (429), bukan
	// lagi oracle PIN.
	if status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil); status != 429 {
		t.Fatalf("sesudah %d kegagalan harus 429, dapat %d %s", loginMaxFailures, status, raw)
	}
}

// TestProjectExecFallbackNeedsApproval: di mode cadangan (tanpa
// bwrap), tool eksekusi proyek (run_build/run_tests/run_lint/
// format_code/allowlist_shell/debug_launch) menjalankan kode model
// sebagai user server, jadi wajib persetujuan pemilik seperti
// run_code. Tanpa persetujuan tidak boleh ada eksekusi.
func TestProjectExecFallbackNeedsApproval(t *testing.T) {
	mockSandboxUnavailable(t)
	oldTimeout := approvalTimeout
	approvalTimeout = 200 * time.Millisecond
	t.Cleanup(func() { approvalTimeout = oldTimeout })

	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}
	for _, name := range []string{"run_build", "run_tests", "run_lint", "format_code", "allowlist_shell", "debug_launch"} {
		out, _ := app.runToolInner(context.Background(), settings{}, s, name, "ls", true)
		if !strings.Contains(out, "TIDAK dijalankan") {
			t.Fatalf("%s mode cadangan tanpa persetujuan = %q", name, out)
		}
	}
}

// TestAllowlistShellDirectRejectsOutsidePaths: di mode cadangan,
// allowlist_shell tidak boleh membaca path absolut atau keluar
// folder proyek lewat "..".
func TestAllowlistShellDirectRejectsOutsidePaths(t *testing.T) {
	mockSandboxUnavailable(t)
	app := &App{dir: t.TempDir()}
	for _, cmd := range []string{"cat /etc/passwd", "grep -r x /home", "ls ../..", "cat ../../data.json"} {
		out := app.toolAllowlistShell(context.Background(), cmd)
		if !strings.Contains(out, "Error:") {
			t.Fatalf("allowlist_shell %q harus ditolak di mode cadangan, dapat %q", cmd, out)
		}
	}
}

// TestRunServerSandboxNeedsApproval: run_server di mode bwrap
// membuka jaringan host (tanpa --unshare-net), jadi tetap wajib
// persetujuan pemilik di kedua mode.
func TestRunServerSandboxNeedsApproval(t *testing.T) {
	old := bwrapProbeFunc
	bwrapProbeFunc = func() (bool, string) { return true, "" }
	t.Cleanup(func() { bwrapProbeFunc = old })
	oldTimeout := approvalTimeout
	approvalTimeout = 200 * time.Millisecond
	t.Cleanup(func() { approvalTimeout = oldTimeout })

	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}
	out := app.toolRunServer(context.Background(), s, "python3 -m http.server")
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("run_server mode bwrap tanpa persetujuan = %q", out)
	}
}

// TestProjectPathRejectsGitDir: model tidak boleh menulis .git/
// lewat tool file proyek (config/hooks di sana dieksekusi git
// sebagai user server pada perintah git berikutnya).
func TestProjectPathRejectsGitDir(t *testing.T) {
	app := &App{dir: t.TempDir()}
	for _, rel := range []string{".git/config", ".git/hooks/pre-commit", "sub/.git/config", ".git"} {
		if _, err := app.projectPath("default", rel); err == nil {
			t.Fatalf("projectPath %q harus ditolak", rel)
		}
	}
	if _, err := app.projectPath("default", "main.go"); err != nil {
		t.Fatalf("projectPath normal ditolak: %v", err)
	}
}

// TestGitReadOnlyRejectsMutations: tool git "baca-saja" tidak boleh
// memutasi repo lewat subperintah branch/remote.
func TestGitReadOnlyRejectsMutations(t *testing.T) {
	app := &App{dir: t.TempDir()}
	for _, arg := range []string{
		"branch -D main",
		"branch -d fitur",
		"branch cabang-baru",
		"branch -m lama baru",
		"remote add jahat https://example.com/x.git",
		"remote set-url origin https://example.com/x.git",
		"remote remove origin",
	} {
		out := app.toolGit(context.Background(), arg)
		if !strings.Contains(out, "Error:") {
			t.Fatalf("git %q harus ditolak, dapat %q", arg, out)
		}
	}
}

// TestGitHardeningArgs: semua pemanggilan git membawa flag yang
// mematikan hooks/fsmonitor/diff eksternal/protokol ext dari
// config repo yang bisa ditulis model.
func TestGitHardeningArgs(t *testing.T) {
	joined := strings.Join(gitHardeningArgs(), " ")
	for _, want := range []string{"core.hooksPath=", "core.fsmonitor=", "protocol.ext.allow=never", "diff.external="} {
		if !strings.Contains(joined, want) {
			t.Fatalf("gitHardeningArgs tidak memuat %q: %s", want, joined)
		}
	}
}
