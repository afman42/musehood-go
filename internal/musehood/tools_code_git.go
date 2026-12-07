package musehood

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// --- Grup D: git dalam (di folder proyek) ---

var gitBranchNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,80}$`)

// gitHardeningArgs mematikan jalur eksekusi yang bisa ditanam model
// lewat .git/config repo proyek (hooks, fsmonitor, diff eksternal,
// protokol ext::) pada semua pemanggilan git sebagai user server.
func gitHardeningArgs() []string {
	return []string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.fsmonitor=",
		"-c", "core.pager=cat",
		"-c", "protocol.ext.allow=never",
	}
}

// gitNoExtDiffArgs menyisipkan --no-ext-diff/--no-textconv untuk
// subperintah yang bisa menjalankan program diff/textconv dari
// config atau .gitattributes repo (diff.external= kosong justru
// membuat git gagal "external diff died").
func gitNoExtDiffArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}
	switch args[0] {
	case "diff", "log", "show":
		return append([]string{args[0], "--no-ext-diff", "--no-textconv"}, args[1:]...)
	}
	return args
}

// redactRemoteURL membuang userinfo (user:token@) dari URL remote
// agar kredensial tertanam tidak bocor ke detail persetujuan, log,
// atau respons API.
func redactRemoteURL(remote string) string {
	if i := strings.Index(remote, "://"); i >= 0 {
		rest := remote[i+3:]
		if j := strings.Index(rest, "@"); j >= 0 {
			return remote[:i+3] + rest[j+1:]
		}
	}
	return remote
}

// redactRemoteURLsInText menyensor userinfo pada semua URL yang
// muncul di teks bebas (keluaran git remote -v/get-url, pesan error
// push) agar token tertanam tidak bocor ke hasil tool/log.
var remoteURLPattern = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\s]+@`)

func redactRemoteURLsInText(text string) string {
	return remoteURLPattern.ReplaceAllString(text, "$1")
}

// runProjectGit menjalankan git di folder proyek (langsung, seperti
// toolGit pada sandbox) dengan identitas musehood-go.
func (a *App) runProjectGit(ctx context.Context, dir string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	full := append([]string{"-C", dir, "-c", "user.name=musehood-go", "-c", "user.email=musehood@local", "-c", "safe.directory=" + dir}, gitHardeningArgs()...)
	full = append(full, gitNoExtDiffArgs(args)...)
	cmd := exec.CommandContext(runCtx, "git", full...)
	cmd.Env = append(os.Environ(), "HOME="+dir, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1")
	out, err := runCappedOutput(cmd)
	return string(out), err
}

func (a *App) ensureProjectGit(ctx context.Context, dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return nil
	}
	_, err := a.runProjectGit(ctx, dir, "init", "-q")
	return err
}
