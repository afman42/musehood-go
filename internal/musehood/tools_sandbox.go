package musehood

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const codeTimeout = 10 * time.Second

// approvalTimeout adalah batas menunggu persetujuan pemilik; var agar tes
// dapat memperpendeknya.
var approvalTimeout = 180 * time.Second

// dangerousCodePatterns mendeteksi kode yang memerlukan persetujuan
// pemilik sebelum dijalankan (pola seperti deteksi perintah berbahaya
// pada agent terminal; berbasis pola, bukan jaminan).
var dangerousCodePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\brm\s+-[a-z]*[rf]`),
	regexp.MustCompile(`(?i)\b(sudo|su\s+-|doas)\b`),
	regexp.MustCompile(`(?i)\b(curl|wget|nc|netcat|ssh|scp|ftp)\b`),
	regexp.MustCompile(`(?i)\b(socket|urllib|axios|XMLHttpRequest)\b|\b(requests\.|http\.client|fetch\s*\()`),
	regexp.MustCompile(`(?i)\b(os\.system|subprocess|child_process|__import__)\b|\b(exec|eval|compile)\s*\(`),
	regexp.MustCompile(`(?i)(/etc/(passwd|shadow)|muse-secrets|\.ssh|id_rsa|credentials)`),
	regexp.MustCompile(`(?i)\b(shutil\.rmtree|os\.remove|os\.unlink|fs\.rm|unlinkSync|rmdir)\b`),
	regexp.MustCompile(`(?i)\b(chmod|chown|mkfs|dd\s+if=|shutdown|reboot|killall|pkill)\b`),
	regexp.MustCompile(`(?i)\bwhile\s+(True|1)\b|for\s*\(\s*;\s*;`),
	regexp.MustCompile(`(?i)\b(open|readFileSync|createReadStream)\s*\(\s*['"]/`), // baca path absolut
}

func dangerousCode(code string) (string, bool) {
	for _, pattern := range dangerousCodePatterns {
		if match := pattern.FindString(code); match != "" {
			return match, true
		}
	}
	return "", false
}

// approval adalah permintaan persetujuan pemilik untuk tindakan kursi
// yang berisiko: menjalankan kode berbahaya (kind "code"), perintah
// shell (kind "shell"), atau menghapus file (kind "delete"). Detail
// berisi kode/perintah/nama file yang akan dijalankan; Language hanya
// untuk kind "code".
type approval struct {
	ID        string `json:"id"`
	SeatCode  string `json:"seatCode"`
	SeatName  string `json:"seatName"`
	Kind      string `json:"kind"`
	Language  string `json:"language,omitempty"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
	done      chan bool
}

func (a *App) requestApproval(ctx context.Context, s seat, kind, language, detail string) bool {
	req := &approval{
		ID: uuid(), SeatCode: s.Code, SeatName: s.Name,
		Kind: kind, Language: language, Detail: detail, CreatedAt: now(),
		done: make(chan bool, 1),
	}
	a.approvalMu.Lock()
	if a.approvals == nil {
		a.approvals = map[string]*approval{}
	}
	a.approvals[req.ID] = req
	a.approvalMu.Unlock()
	a.notifyApprovalTelegram(s, req.ID, kind, detail)
	defer func() {
		a.approvalMu.Lock()
		delete(a.approvals, req.ID)
		a.approvalMu.Unlock()
	}()
	select {
	case approved := <-req.done:
		return approved
	case <-time.After(approvalTimeout):
		return false
	case <-ctx.Done():
		return false
	}
}

// projectExecFallbackBlocked adalah gerbang persetujuan untuk tool
// eksekusi proyek (run_build/run_tests/run_lint/format_code/
// allowlist_shell) di mode cadangan: tanpa bubblewrap, perintah
// proyek berjalan langsung sebagai user server, jadi persetujuan
// pemilik wajib seperti run_code. Di mode sandbox mengembalikan ""
// (tidak memblokir). Mengembalikan pesan penolakan bila diblokir.
func (a *App) projectExecFallbackBlocked(ctx context.Context, s seat, name, arg string) string {
	if a.sandboxAvailable() {
		return ""
	}
	if !a.requestApproval(ctx, s, "code", name, arg) {
		return fmt.Sprintf("Perintah TIDAK dijalankan: sandbox bubblewrap tidak tersedia di server ini sehingga eksekusi proyek memerlukan persetujuan pemilik, dan pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
	}
	return ""
}

func (a *App) pendingApprovals() []approval {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	out := make([]approval, 0, len(a.approvals))
	for _, req := range a.approvals {
		out = append(out, *req)
	}
	slices.SortFunc(out, func(a, b approval) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	return out
}

func (a *App) decideApproval(id string, approved bool) bool {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	approval, ok := a.approvals[id]
	if !ok {
		return false
	}
	select {
	case approval.done <- approved:
	default:
	}
	a.logApprovalEvent(approval, approved)
	return true
}

func (a *App) toolRunCode(ctx context.Context, s seat, arg string) string {
	language, code, found := strings.Cut(arg, "\n")
	language = strings.ToLower(strings.TrimSpace(language))
	if !found || strings.TrimSpace(code) == "" {
		return "Error: format run_code adalah baris pertama bahasa (python/javascript), baris berikutnya kode."
	}
	var ext, interpreter string
	switch language {
	case "python", "py":
		language, ext, interpreter = "python", "py", "python3"
	case "javascript", "js", "node":
		language, ext, interpreter = "javascript", "js", "node"
	default:
		return "Error: bahasa harus python atau javascript."
	}
	if len(code) > maxSandboxFileBytes {
		return "Error: kode terlalu besar (maks 100 KB)."
	}
	if !a.sandboxAvailable() {
		// Mode cadangan tanpa isolasi bwrap: kode berjalan sebagai
		// user server, jadi SEMUA eksekusi memerlukan persetujuan
		// pemilik (pola yang sama dengan run_shell).
		if !a.requestApproval(ctx, s, "code", language, code) {
			return fmt.Sprintf("Kode TIDAK dijalankan: sandbox bubblewrap tidak tersedia di server ini sehingga semua kode memerlukan persetujuan pemilik, dan pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
		}
	} else if match, dangerous := dangerousCode(code); dangerous {
		if !a.requestApproval(ctx, s, "code", language, code) {
			return fmt.Sprintf("Kode TIDAK dijalankan: terdeteksi pola berbahaya (%q) dan pemilik menolak atau tidak menyetujui dalam %d detik. Tulis ulang kode yang lebih aman atau jelaskan kebutuhanmu.", match, int(approvalTimeout.Seconds()))
		}
	}
	return a.executeCode(ctx, interpreter, ext, code)
}

// executeCode menjalankan kode di sandbox bubblewrap sebagai user nobody:
// filesystem di luar folder kerja tidak terlihat, tanpa jaringan, dengan
// batas CPU/memori/proses lewat cgroup systemd-run --scope.
func (a *App) executeCode(ctx context.Context, interpreter, ext, code string) string {
	return a.executeCodeStdin(ctx, interpreter, ext, code, "")
}

// sandboxBwrapArgs menyusun argumen bubblewrap untuk menjalankan
// interpreter di folder kerja sandbox: filesystem di luar folder kerja
// tidak terlihat, tanpa jaringan, sebagai user nobody.
func sandboxBwrapArgs(dir, interpreter, name string, timeout time.Duration) []string {
	return sandboxBwrapArgsWorkdir(dir, interpreter, name, timeout, "")
}

// sandboxBwrapArgsWorkdir seperti sandboxBwrapArgs, tetapi proses
// dimulai di subfolder subdir di dalam folder kerja (workdir shell
// gaya OpenCode). Subdir kosong = akar folder kerja.
func sandboxBwrapArgsWorkdir(dir, interpreter, name string, timeout time.Duration, subdir string) []string {
	workdir := "/work"
	if subdir != "" {
		workdir = "/work/" + filepath.ToSlash(subdir)
	}
	return []string{
		"--ro-bind", "/usr", "/usr",
		"--ro-bind", "/lib", "/lib",
		"--ro-bind", "/lib64", "/lib64",
		"--ro-bind", "/bin", "/bin",
		"--ro-bind", "/etc/alternatives", "/etc/alternatives",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--bind", dir, "/work",
		"--chdir", workdir,
		"--unshare-user", "--unshare-ipc", "--unshare-net", "--unshare-uts", "--unshare-cgroup",
		"--die-with-parent",
		"--uid", "65534", "--gid", "65534",
		"--clearenv", "--setenv", "PATH", "/usr/bin:/bin",
		"timeout", fmt.Sprint(int(timeout.Seconds())), interpreter, name,
	}
}

// formatCodeOutput memformat hasil eksekusi kode (jalur bwrap maupun
// mode cadangan) menjadi teks hasil tool.
func formatCodeOutput(out []byte, err error, timedOut bool, note string) string {
	text := strings.TrimSpace(string(out))
	if err != nil {
		if timedOut {
			return truncateToolResult("Error: kode melebihi batas waktu.\n" + text + note)
		}
		if text == "" {
			text = err.Error()
		}
		return truncateToolResult("Kode selesai dengan error:\n" + text + note)
	}
	if text == "" {
		text = "(tidak ada output)"
	}
	return truncateToolResult(text + note)
}

// executeCodeDirectTimeout menjalankan kode langsung tanpa bubblewrap (mode
// cadangan saat user namespace tidak tersedia): direktori kerja folder
// sandbox, env minimal, batas waktu yang dapat diatur pemanggil (timeout
// shell gaya OpenCode / bash oh-my-pi), dan batas cgroup lewat
// systemd-run --scope bila tersedia.
func (a *App) executeCodeDirectTimeout(ctx context.Context, dir, name, interpreter, stdin string, timeout time.Duration) string {
	runCtx, cancel := context.WithTimeout(ctx, timeout+15*time.Second)
	defer cancel()

	argv := []string{"timeout", fmt.Sprint(int(timeout.Seconds())), interpreter, name}
	scopeArgs := append([]string{"--quiet", "--scope", "-p", "MemoryMax=256M", "-p", "TasksMax=64", "-p", "CPUQuota=50%"}, argv...)
	cmd := exec.CommandContext(runCtx, "systemd-run", scopeArgs...)
	cmd.Dir = dir
	cmd.Env = directCodeEnv(dir)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil && systemdRunUnavailable(out) {
		// systemd-run tidak tersedia: jalankan langsung.
		cmd = exec.CommandContext(runCtx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = directCodeEnv(dir)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		out, err = cmd.CombinedOutput()
	}
	return formatCodeOutput(out, err, runCtx.Err() == context.DeadlineExceeded, a.sandboxNote())
}

// systemdRunUnavailable melaporkan apakah keluaran gabungan menunjukkan
// systemd-run gagal memulai scope (perintahnya sendiri tidak pernah
// berjalan), sehingga aman mengulang perintah tanpa systemd-run. Hanya
// pesan kegagalan khas systemd-run yang dikenali; keluaran program yang
// sekadar memuat frasa "Failed to" tidak boleh memicu eksekusi ulang.
func systemdRunUnavailable(out []byte) bool {
	text := strings.TrimSpace(string(out))
	for _, marker := range []string{
		"Failed to connect to bus",
		"Failed to start transient scope",
		"Failed to start unit",
		"Failed to create control group",
		"Failed to set unit properties",
		"Failed to allocate",
	} {
		if strings.HasPrefix(text, marker) {
			return true
		}
	}
	return false
}

// executeCodeStdin seperti executeCode, tetapi memberi stdin ke proses
// (dipakai tool kustom javascript, fitur 23).
func (a *App) executeCodeStdin(ctx context.Context, interpreter, ext, code, stdin string) string {
	return a.executeCodeStdinOpts(ctx, interpreter, ext, code, stdin, codeTimeout, "")
}

// executeCodeStdinOpts seperti executeCodeStdin dengan batas waktu
// dan subfolder kerja yang dapat diatur (timeout/workdir shell gaya
// OpenCode / bash oh-my-pi). Subdir selalu di dalam folder sandbox.
func (a *App) executeCodeStdinOpts(ctx context.Context, interpreter, ext, code, stdin string, timeout time.Duration, subdir string) string {
	dir := a.sandboxDir()
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	workDir := dir
	if subdir != "" {
		workDir = filepath.Join(dir, subdir)
		if err := os.MkdirAll(workDir, 0o777); err != nil {
			return "Error: gagal membuat folder kerja."
		}
		_ = os.Chmod(workDir, 0o777)
	}
	name := "run-" + uuid() + "." + ext
	full := filepath.Join(workDir, name)
	if err := os.WriteFile(full, []byte(code), 0o644); err != nil {
		return "Error: gagal menulis berkas kode."
	}
	defer os.Remove(full)

	if !a.sandboxAvailable() {
		return a.executeCodeDirectTimeout(ctx, workDir, name, interpreter, stdin, timeout)
	}

	bwrapArgs := sandboxBwrapArgsWorkdir(dir, interpreter, name, timeout, subdir)
	runCtx, cancel := context.WithTimeout(ctx, timeout+15*time.Second)
	defer cancel()

	args := append([]string{"--quiet", "--scope", "-p", "MemoryMax=256M", "-p", "TasksMax=64", "-p", "CPUQuota=50%", "bwrap"}, bwrapArgs...)
	cmd := exec.CommandContext(runCtx, "systemd-run", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil && systemdRunUnavailable(out) {
		// systemd-run tidak tersedia di lingkungan ini: jalankan bwrap langsung.
		cmd = exec.CommandContext(runCtx, "bwrap", bwrapArgs...)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		out, err = cmd.CombinedOutput()
	}
	return formatCodeOutput(out, err, runCtx.Err() == context.DeadlineExceeded, "")
}

// --- Tool tambahan: edit/append/delete/download file, shell, gambar, memori ---

func (a *App) toolRunShell(ctx context.Context, s seat, arg string) string {
	command, timeoutSec, workdirRaw := parseShellDirectives(arg)
	command = strings.TrimSpace(command)
	if command == "" {
		return "Error: perintah shell kosong."
	}
	if len(command) > maxSandboxFileBytes {
		return "Error: perintah terlalu besar (maks 100 KB)."
	}
	workdir, err := cleanShellWorkdir(workdirRaw)
	if err != nil {
		return "Error: " + err.Error() + "."
	}
	if blocked := a.shellApprovalBlocked(ctx, a.settingsSnapshot(), s, command, "Perintah"); blocked != "" {
		return blocked
	}
	return a.executeCodeStdinOpts(ctx, "sh", "sh", command+"\n", "", clampShellTimeout(timeoutSec), workdir)
}
