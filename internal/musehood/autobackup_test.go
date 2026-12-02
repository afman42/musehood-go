package musehood

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRotateBackups: rotasi menyimpan N berkas cadangan terbaru dan
// membuang sisanya; berkas lain tidak disentuh.
func TestRotateBackups(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 9; i++ {
		name := fmt.Sprintf("backup-2026010%d-000000.json", i+1)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "lain.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateBackups(dir, 7); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	backups := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "backup-") {
			backups++
		}
	}
	if backups != 7 {
		t.Fatalf("cadangan tersisa = %d, mau 7", backups)
	}
	if _, err := os.Stat(filepath.Join(dir, "backup-20260101-000000.json")); !os.IsNotExist(err) {
		t.Fatal("cadangan tertua seharusnya terhapus")
	}
	if _, err := os.Stat(filepath.Join(dir, "backup-20260109-000000.json")); err != nil {
		t.Fatal("cadangan terbaru seharusnya dipertahankan")
	}
	if _, err := os.Stat(filepath.Join(dir, "lain.txt")); err != nil {
		t.Fatal("berkas non-cadangan tidak boleh disentuh")
	}
}

// TestAutoBackupDue: belum ada cadangan → jatuh tempo; cadangan segar →
// belum; cadangan >24 jam → jatuh tempo.
func TestAutoBackupDue(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if !autoBackupDue(dir, now) {
		t.Fatal("folder kosong harus jatuh tempo")
	}
	fresh := filepath.Join(dir, "backup-20261201-110000.json")
	if err := os.WriteFile(fresh, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if autoBackupDue(dir, now) {
		t.Fatal("cadangan 1 jam lalu belum jatuh tempo")
	}
	if !autoBackupDue(dir, now.Add(25*time.Hour)) {
		t.Fatal("cadangan 26 jam lalu harus jatuh tempo")
	}
}

// TestWriteAutoBackup: berkas tertulis di backups/ tanpa rahasia
// (kunci API provider tidak ikut), mode 0600.
func TestWriteAutoBackup(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/providers", object{
		"name": "Rahasia", "baseUrl": "http://127.0.0.1:9/v1", "apiKey": "kunci-sangat-rahasia", "protocol": "openai",
	}, 201)
	if err := f.app.writeAutoBackup(); err != nil {
		t.Fatal(err)
	}
	backupsDir := filepath.Join(f.dir, "backups")
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("berkas cadangan = %d, mau 1", len(entries))
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode berkas = %v, mau 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(filepath.Join(backupsDir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "kunci-sangat-rahasia") || strings.Contains(string(raw), secret) {
		t.Fatal("cadangan otomatis membocorkan kunci API")
	}
	if !strings.Contains(string(raw), "Rahasia") {
		t.Fatal("cadangan seharusnya memuat provider")
	}
}

// TestWriteAutoBackupAtomic: penulisan cadangan lewat berkas .tmp +
// rename, sehingga tidak ada sisa .tmp dan sisa .tmp lama dari
// penulisan terputus dibersihkan rotasi.
func TestWriteAutoBackupAtomic(t *testing.T) {
	f := setup(t, nil)
	backupsDir := filepath.Join(f.dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(backupsDir, "backup-20260101-000000.json.tmp")
	if err := os.WriteFile(stale, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.app.writeAutoBackup(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("sisa berkas .tmp tidak dibersihkan: %s", e.Name())
		}
	}
	if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".json") {
		t.Fatalf("berkas cadangan = %v, mau 1 berkas .json", entries)
	}
}
