package musehood

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"
)

// --- Deteksi sandbox bubblewrap + mode cadangan ---
//
// Sandbox run_code/run_shell/tool proyek memakai bubblewrap dengan
// --unshare-user, yang memerlukan user namespace tak-privilege di
// kernel host. Di sebagian VPS/container user namespace dimatikan
// host sehingga bwrap gagal ("creating new namespace failed:
// Permission denied") dan semua tool eksekusi ikut gagal. Deteksi di
// sini menguji bwrap sekali (di-cache per App); bila tidak tersedia,
// eksekusi jatuh ke mode cadangan: perintah dijalankan langsung tanpa
// bwrap dengan batas waktu/direktori/env yang sama sebisa mungkin,
// dan kode bebas dari model (run_code, execute, run_server) selalu
// memerlukan persetujuan pemilik. Env MUSEHOOD_NO_BWRAP=1 memaksa
// mode cadangan (untuk tes atau bila pemilik memang menginginkannya).

// bwrapProbeFunc adalah fungsi deteksi bwrap; var agar tes dapat
// menggantinya dengan mock.
var bwrapProbeFunc = probeBwrap

// probeBwrap menguji apakah bubblewrap dapat membuat user namespace.
// Mengembalikan (tersedia, alasan bila tidak).
func probeBwrap() (bool, string) {
	if v := strings.TrimSpace(os.Getenv("MUSEHOOD_NO_BWRAP")); v == "1" || strings.EqualFold(v, "true") {
		return false, "dimatikan lewat env MUSEHOOD_NO_BWRAP"
	}
	path, err := exec.LookPath("bwrap")
	if err != nil {
		return false, "binary bwrap tidak ditemukan di PATH"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--unshare-user", "--ro-bind", "/", "/", "true").CombinedOutput()
	if err != nil {
		reason := strings.TrimSpace(string(out))
		if i := strings.IndexByte(reason, '\n'); i >= 0 {
			reason = reason[:i]
		}
		if reason == "" {
			reason = err.Error()
		}
		return false, reason
	}
	return true, ""
}

// sandboxStatus mengembalikan ketersediaan sandbox bwrap (deteksi
// malas, sekali per App) beserta alasannya bila tidak tersedia.
func (a *App) sandboxStatus() (bool, string) {
	a.sandboxOnce.Do(func() {
		a.sandboxOK, a.sandboxReason = bwrapProbeFunc()
		if !a.sandboxOK {
			slog.Warn("sandbox bubblewrap tidak tersedia; eksekusi kode memakai mode cadangan tanpa isolasi", "reason", a.sandboxReason)
		}
	})
	return a.sandboxOK, a.sandboxReason
}

func (a *App) sandboxAvailable() bool {
	ok, _ := a.sandboxStatus()
	return ok
}

// sandboxNote adalah catatan transparansi yang ditempel pada hasil
// tool eksekusi saat mode cadangan aktif; kosong bila sandbox jalan.
func (a *App) sandboxNote() string {
	ok, reason := a.sandboxStatus()
	if ok {
		return ""
	}
	return "\n[Catatan: sandbox bubblewrap tidak tersedia di server ini (" + reason + "); perintah dijalankan tanpa isolasi filesystem/jaringan.]"
}

// withSandboxNote menempelkan sandboxNote pada hasil tool.
func (a *App) withSandboxNote(result string) string {
	return result + a.sandboxNote()
}

// directCodeEnv adalah env minimal untuk menjalankan kode langsung
// tanpa bwrap: hanya PATH dan TMPDIR di folder kerja, tanpa env
// sensitif dari proses server.
func directCodeEnv(dir string) []string {
	return []string{
		"PATH=/usr/bin:/bin",
		"TMPDIR=" + dir,
	}
}

// projectDirectEnv menyusun env untuk menjalankan perintah proyek
// langsung tanpa bwrap, meniru --setenv pada projectSandboxArgs
// tetapi dengan path nyata (tanpa bind mount /goroot dan /work).
func projectDirectEnv(projectDir string, extraEnv []string) []string {
	path := "/usr/bin:/bin"
	env := []string{}
	if goroot := findGoToolchain(); goroot != "" {
		path = goroot + "/bin:" + path
		env = append(env, "GOROOT="+goroot, "GOTELEMETRY=off")
	}
	env = append(env,
		"PATH="+path,
		"HOME="+projectDir,
		"GOCACHE="+projectDir+"/.gocache",
		"GOMODCACHE="+projectDir+"/.gomodcache",
		"GOPROXY=off",
		"GOFLAGS=-mod=mod",
		"GOTOOLCHAIN=local",
		"CGO_ENABLED=0",
		"npm_config_cache="+projectDir+"/.npm",
		"PYTHONDONTWRITEBYTECODE=1",
	)
	return append(env, extraEnv...)
}
