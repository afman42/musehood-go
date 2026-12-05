package musehood

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
	for _, want := range []string{"core.hooksPath=", "core.fsmonitor=", "protocol.ext.allow=never"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("gitHardeningArgs tidak memuat %q: %s", want, joined)
		}
	}
}

// TestRestoreKeepsLocalTOTP: restore tidak boleh mematikan TOTP
// yang aktif di mesin ini (cadangan memang mengosongkan secret,
// sama seperti PINHash yang dipertahankan).
func TestRestoreKeepsLocalTOTP(t *testing.T) {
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

	_, _, backupRaw := doRaw(t, "GET", base+"/api/backup", nil, auth)
	var backup object
	if err := json.Unmarshal(backupRaw, &backup); err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/restore", backup, auth); status != 200 {
		t.Fatalf("restore = %d %s", status, raw)
	}
	// Sesudah restore, login PIN saja harus tetap meminta TOTP.
	status, _, raw = doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 401 || !strings.Contains(string(raw), "Kode TOTP diperlukan") {
		t.Fatalf("login sesudah restore harus tetap meminta TOTP: %d %s", status, raw)
	}
}

// TestExportProjectNameUnpredictable: nama zip ekspor tidak boleh
// hanya timestamp per detik (file statis /exports/ bisa diunduh
// tanpa PIN oleh siapa pun yang bisa mencapai host).
func TestExportProjectNameUnpredictable(t *testing.T) {
	app := &App{dir: t.TempDir()}
	if _, err := app.ensureProject("uji"); err != nil {
		t.Fatal(err)
	}
	out1 := app.toolExportProject("uji")
	out2 := app.toolExportProject("uji")
	name1 := strings.TrimSpace(out1[strings.LastIndex(out1, "/exports/")+len("/exports/"):])
	name2 := strings.TrimSpace(out2[strings.LastIndex(out2, "/exports/")+len("/exports/"):])
	if name1 == name2 {
		t.Fatalf("dua ekspor berurutan menghasilkan nama sama %q (dapat ditebak)", name1)
	}
	if len(name1) < len("uji-20060102-150405.zip")+8 {
		t.Fatalf("nama ekspor %q terlalu pendek untuk memuat komponen acak", name1)
	}
}

// TestSQLiteStoreFilePerms: data.db memuat semua kunci API/token,
// jadi izinnya harus 0600, bukan mengikuti umask.
func TestSQLiteStoreFilePerms(t *testing.T) {
	dir := t.TempDir()
	s, err := openSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if err := s.save(defaultData()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data.db", "data.db-wal", "data.db-shm"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue // -wal/-shm boleh belum ada
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s izin = %o, mau 600", name, info.Mode().Perm())
		}
	}
}

// TestGitRemoteOutputRedactsCredentials: URL remote dengan kredensial
// tertanam (user:token@) tidak boleh bocor lewat keluaran tool git
// baca-saja (remote -v/get-url) ke hasil tool/log.
func TestGitRemoteOutputRedactsCredentials(t *testing.T) {
	f := setup(t, nil)
	model := "plain"
	s := seat{Code: "M02", Name: "GLM", Model: &model}
	dir := filepath.Join(f.dir, "projects", "uji-remote")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("remote", "add", "origin", "https://user:TOKENRAHASIA@github.com/contoh/repo.git")
	out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "git", "project:uji-remote\nremote -v", true)
	if strings.Contains(out, "TOKENRAHASIA") {
		t.Fatalf("kredensial remote bocor di keluaran tool git: %q", out)
	}
	if !strings.Contains(out, "github.com/contoh/repo.git") {
		t.Fatalf("URL remote tersensor harus tetap terlihat: %q", out)
	}
}
