package musehood

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Backup otomatis terjadwal (launch-checks): sekali sehari isi cadangan
// yang sama dengan GET /api/backup (rahasia dikosongkan) ditulis ke
// folder backups/ di samping data, 7 berkas terakhir dipertahankan.
// Bisa dimatikan lewat settings.AutoBackupEnabled (nil = aktif).

const (
	autoBackupKeep     = 7
	autoBackupInterval = 24 * time.Hour
	autoBackupCheck    = time.Hour
	autoBackupLayout   = "20060102-150405"
)

// autoBackupOn melaporkan apakah backup otomatis aktif. Nil berarti
// AKTIF (bawaan): cadangan harian melindungi data tanpa perlu diatur.
func (s settings) autoBackupOn() bool {
	return s.AutoBackupEnabled == nil || *s.AutoBackupEnabled
}

// autoBackupDue melaporkan apakah cadangan otomatis sudah jatuh tempo:
// belum ada berkas backup-*.json yang bisa diuraikan waktunya, atau yang
// terbaru sudah lebih tua dari autoBackupInterval.
func autoBackupDue(dir string, now time.Time) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	var newest time.Time
	for _, e := range entries {
		stamp, ok := strings.CutPrefix(e.Name(), "backup-")
		if !ok {
			continue
		}
		stamp, ok = strings.CutSuffix(stamp, ".json")
		if !ok {
			continue
		}
		t, err := time.ParseInLocation(autoBackupLayout, stamp, time.Local)
		if err == nil && t.After(newest) {
			newest = t
		}
	}
	return newest.IsZero() || now.Sub(newest) >= autoBackupInterval
}

// rotateBackups menghapus berkas backup-*.json tertua sampai tersisa
// keep berkas. Nama berkas berformat waktu sehingga urutan nama adalah
// urutan kronologis. Sisa berkas .tmp dari penulisan yang terputus
// ikut dibersihkan. Berkas lain tidak disentuh.
func rotateBackups(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := []string{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "backup-") && strings.HasSuffix(e.Name(), ".json.tmp") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
			continue
		}
		if strings.HasPrefix(e.Name(), "backup-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// writeAutoBackup menulis satu berkas cadangan otomatis sekarang lalu
// merotasi folder backups/.
func (a *App) writeAutoBackup() error {
	dir := filepath.Join(a.dir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	a.mu.Lock()
	raw, err := a.backupJSONLocked()
	a.mu.Unlock()
	if err != nil {
		return err
	}
	name := "backup-" + time.Now().Format(autoBackupLayout) + ".json"
	// Tulis ke berkas sementara lalu rename: crash di tengah tulis
	// tidak menyisakan cadangan rusak yang terhitung "terbaru".
	tmp := filepath.Join(dir, name+".tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := rotateBackups(dir, autoBackupKeep); err != nil {
		return err
	}
	a.logEvent(eventLogEntry{
		Kind: "backup", OK: boolPtr(true),
		Summary: "backup otomatis ditulis: " + name,
	})
	return nil
}

// autoBackupLoop memeriksa tiap jam apakah cadangan otomatis jatuh
// tempo, sampai aplikasi ditutup. Pemeriksaan pertama jalan segera
// setelah start agar instalasi baru langsung punya cadangan.
func (a *App) autoBackupLoop() {
	check := func() {
		a.mu.Lock()
		enabled := a.data.Settings.autoBackupOn()
		a.mu.Unlock()
		if !enabled {
			return
		}
		if autoBackupDue(filepath.Join(a.dir, "backups"), time.Now()) {
			if err := a.writeAutoBackup(); err != nil {
				slog.Error("backup otomatis gagal; periksa penyimpanan lokal")
				a.logEvent(eventLogEntry{
					Kind: "backup", OK: boolPtr(false),
					Summary: "backup otomatis gagal: " + err.Error(),
				})
			}
		}
	}
	first := time.NewTimer(5 * time.Second)
	defer first.Stop()
	ticker := time.NewTicker(autoBackupCheck)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-first.C:
			check()
		case <-ticker.C:
			check()
		}
	}
}
