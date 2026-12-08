package musehood

// Abstraksi penyimpanan data (fitur 34). Backend JSON (bawaan produksi)
// menyimpan seluruh data sebagai satu blob di data.json; backend SQLite
// menyimpan blob yang sama di tabel kv (kunci "data") pada data.db.
// Pemilihan backend: env MUSEHOOD_STORAGE=sqlite|json; bila tidak diset,
// SQLite dipakai hanya bila data.db sudah ada, selain itu JSON —
// produksi yang berjalan tetap JSON kecuali env diset. Saat backend
// SQLite dibuka dan tabelnya masih kosong, data dimigrasi dari data.json
// (berkas JSON dipertahankan sebagai cadangan).

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

type dataStore interface {
	load() (data, error)
	save(d data) error
}

type jsonStore struct{ dir string }

func (s jsonStore) load() (data, error) { return loadData(s.dir) }

func (s jsonStore) save(d data) error {
	return writeJSONFile(filepath.Join(s.dir, "data.json"), d)
}

// openStore memilih backend penyimpanan untuk direktori data.
// Sebelum backend dibuka, direktori dikunci (lihat storage_lock.go):
// proses lain yang memakai direktori yang sama langsung gagal dengan
// pesan jelas. Bila backend gagal dibuka, kunci dilepas lagi.
func openStore(dir string) (dataStore, error) {
	lock, err := acquireDataDirLock(dir)
	if err != nil {
		return nil, err
	}
	choice := strings.ToLower(strings.TrimSpace(os.Getenv("MUSEHOOD_STORAGE")))
	useSQLite := false
	switch choice {
	case "sqlite":
		useSQLite = true
	case "json":
		useSQLite = false
	default:
		if _, err := os.Stat(filepath.Join(dir, "data.db")); err == nil {
			useSQLite = true
		}
	}
	if useSQLite {
		store, err := openSQLiteStore(dir)
		if err != nil {
			lock.Release()
			return nil, err
		}
		return store, nil
	}
	return jsonStore{dir: dir}, nil
}

// persistLocked menyimpan data lewat backend aktif. App tanpa store
// (dibuat langsung di tes) jatuh ke berkas JSON seperti perilaku lama.
// Pemanggil wajib memegang a.mu.
func (a *App) persistLocked(d data) error {
	// Siarkan perubahan state ke pelanggan SSE (non-blocking,
	// dibatasi laju di broadcastEvent). Semua jalur simpan melewati
	// fungsi ini, jadi hook di sini mencakup pesan, job, settings,
	// dan tool sekaligus.
	a.broadcastEvent("state", d.ActiveRoomID)
	start := time.Now()
	var err error
	if a.store != nil {
		err = a.store.save(d)
	} else {
		err = writeJSONFile(filepath.Join(a.dir, "data.json"), d)
	}
	if err == nil {
		// Saklar log proses mengikuti pengaturan yang baru tersimpan.
		a.events.enabled.Store(d.Settings.eventLogOn())
		// Ukur simpan (ukuran blob + durasi) dan majukan nomor urut
		// (lihat save_seq.go). Kegagalan pencatatan tidak
		// menggagalkan simpan yang sudah berhasil.
		recordSave(a.dir, a.store, time.Since(start))
	}
	return err
}
