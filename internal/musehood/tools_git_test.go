package musehood

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Folder sandbox pada data-dir terpisah bukan repo git; tool git harus
// tetap bisa menjawab status (repo kosong diinisialisasi), bukan gagal
// "not a git repository".
func TestToolGitSandboxStatus(t *testing.T) {
	app := &App{dir: t.TempDir()}
	out := app.toolGit(context.Background(), "status --short")
	if strings.HasPrefix(out, "Error") {
		t.Fatalf("git status di sandbox baru harus berhasil: %q", out)
	}
	if _, err := os.Stat(filepath.Join(app.sandboxDir(), ".git")); err != nil {
		t.Fatalf("repo sandbox harus terinisialisasi: %v", err)
	}
	// Perintah tulis tetap ditolak.
	if out := app.toolGit(context.Background(), "push origin main"); !strings.Contains(out, "baca-saja") {
		t.Fatalf("push harus ditolak: %q", out)
	}
}

// Awalan project:<nama> menjalankan git di folder proyek.
func TestToolGitProjectPrefix(t *testing.T) {
	app := &App{dir: t.TempDir()}
	out := app.toolGit(context.Background(), "project:uji-git-tool\nstatus --short")
	if strings.HasPrefix(out, "Error") {
		t.Fatalf("git status proyek harus berhasil: %q", out)
	}
	if _, err := os.Stat(filepath.Join(app.projectDir("uji-git-tool"), ".git")); err != nil {
		t.Fatalf("repo proyek harus terinisialisasi: %v", err)
	}
}
