package musehood

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Push dari Panel Git: ke repo bare lokal (file://) berhasil sesudah
// persetujuan; remote GitHub tanpa token memberi pesan jelas.

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitPanelPushLocalBare(t *testing.T) {
	f := setup(t, nil)
	project := "uji-push"
	dir := filepath.Join(f.app.projectsDir(), project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(t.TempDir(), "bare.git")
	gitRun(t, t.TempDir(), "init", "--bare", bare)
	gitRun(t, dir, "init", "-b", "main")
	gitRun(t, dir, "config", "user.email", "uji@musehood.local")
	gitRun(t, dir, "config", "user.name", "Uji")
	if err := os.WriteFile(filepath.Join(dir, "halo.txt"), []byte("halo panel\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "halo.txt")
	gitRun(t, dir, "commit", "-m", "commit awal")
	gitRun(t, dir, "remote", "add", "origin", "file://"+bare)

	done := make(chan object, 1)
	go func() {
		done <- f.api("POST", "/api/git/push", object{"project": project}, 200)
	}()
	// Setujui permintaan persetujuan yang muncul.
	waitForTimeout(t, "permintaan persetujuan push", 10*time.Second, func() bool {
		st := f.state()
		for _, raw := range asObjects(st["pendingApprovals"]) {
			f.api("POST", "/api/approvals/"+raw["id"].(string), object{"approved": true}, 200)
			return true
		}
		return false
	})
	select {
	case out := <-done:
		if out["error"] != nil {
			t.Fatalf("push gagal: %v", out)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("push tidak selesai")
	}
	if log := gitRun(t, bare, "log", "--oneline", "-1", "main"); !strings.Contains(log, "commit awal") {
		t.Fatalf("bare tidak menerima commit: %q", log)
	}
}

func TestGitPanelPushGitHubNoToken(t *testing.T) {
	f := setup(t, nil)
	project := "uji-push-gh"
	dir := filepath.Join(f.app.projectsDir(), project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-b", "main")
	gitRun(t, dir, "remote", "add", "origin", "https://github.com/contoh/repo.git")
	out := f.api("POST", "/api/git/push", object{"project": project}, 400)
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "token") {
		t.Fatalf("pesan harus menyebut token: %v", out)
	}
}
