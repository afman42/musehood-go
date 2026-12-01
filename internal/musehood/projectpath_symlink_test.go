package musehood

// Tes regresi review 1 Des 2026: projectPath/sandboxPath hanya memeriksa
// path secara leksikal, sehingga symlink di dalam proyek/sandbox yang
// menunjuk keluar bisa dipakai tool file (dijalankan proses server)
// untuk membaca/menulis berkas host di luar folder yang diizinkan.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectPathSymlinkEscape(t *testing.T) {
	app := &App{dir: t.TempDir()}
	dir, err := app.ensureProject("default")
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "rahasia.txt")
	if err := os.WriteFile(secret, []byte("isi rahasia"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlink file yang menunjuk keluar proyek.
	if err := os.Symlink(secret, filepath.Join(dir, "tautan.txt")); err != nil {
		t.Skipf("symlink tidak didukung: %v", err)
	}
	if _, err := app.projectPath("default", "tautan.txt"); err == nil {
		t.Fatal("projectPath harus menolak symlink yang menunjuk keluar proyek")
	}
	// Symlink folder yang menunjuk keluar proyek.
	if err := os.Symlink(outside, filepath.Join(dir, "folder")); err != nil {
		t.Fatal(err)
	}
	if _, err := app.projectPath("default", "folder/rahasia.txt"); err == nil {
		t.Fatal("projectPath harus menolak path lewat symlink folder keluar proyek")
	}
	// Tool baca tidak boleh mengembalikan isi berkas luar.
	if result := app.toolReadFile("project:default\ntautan.txt"); strings.Contains(result, "isi rahasia") {
		t.Fatalf("read_file membocorkan berkas luar lewat symlink: %s", result)
	}
	// Symlink yang menunjuk tetap di dalam proyek tetap boleh.
	inside := filepath.Join(dir, "asli.txt")
	if err := os.WriteFile(inside, []byte("isi proyek"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(dir, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := app.projectPath("default", "alias.txt"); err != nil {
		t.Fatalf("symlink di dalam proyek harus tetap boleh: %v", err)
	}
	// Path biasa yang belum ada (untuk tulis baru) tetap boleh.
	if _, err := app.projectPath("default", "baru/sub/file.txt"); err != nil {
		t.Fatalf("path baru di dalam proyek harus boleh: %v", err)
	}
}

func TestSandboxPathSymlinkEscape(t *testing.T) {
	app := &App{dir: t.TempDir()}
	if err := os.MkdirAll(app.sandboxDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "rahasia.txt")
	if err := os.WriteFile(secret, []byte("isi rahasia"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(app.sandboxDir(), "tautan.txt")); err != nil {
		t.Skipf("symlink tidak didukung: %v", err)
	}
	if _, err := app.sandboxPath("tautan.txt"); err == nil {
		t.Fatal("sandboxPath harus menolak symlink yang menunjuk keluar sandbox")
	}
	if result := app.toolReadFile("tautan.txt"); strings.Contains(result, "isi rahasia") {
		t.Fatalf("read_file sandbox membocorkan berkas luar lewat symlink: %s", result)
	}
}

func TestWalkProjectSkipsSymlinks(t *testing.T) {
	app := &App{dir: t.TempDir()}
	dir, err := app.ensureProject("default")
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "rahasia.txt")
	if err := os.WriteFile(secret, []byte("isi rahasia"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "normal.txt"), []byte("normal"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "tautan.txt")); err != nil {
		t.Skipf("symlink tidak didukung: %v", err)
	}
	var seen []string
	walkProject(dir, 100, func(rel, full string, info os.FileInfo) bool {
		seen = append(seen, rel)
		return true
	})
	for _, rel := range seen {
		if rel == "tautan.txt" {
			t.Fatalf("walkProject tidak boleh menyerahkan symlink: %v", seen)
		}
	}
	found := false
	for _, rel := range seen {
		if rel == "normal.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("walkProject harus tetap menyerahkan berkas biasa: %v", seen)
	}
}
