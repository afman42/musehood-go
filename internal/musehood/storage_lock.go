package musehood

// Kunci direktori data: satu proses per DATA_DIR.
//
// Dua proses yang menulis direktori yang sama menimpa data.json
// bergantian (rename terakhir menang) dan satu riwayat bisa hilang.
// Karena itu openStore mengunci berkas musehood.lock di DATA_DIR
// dengan flock non-blocking sebelum membuka backend apa pun:
// proses lain yang mencoba membuka direktori yang sama langsung
// gagal dengan pesan jelas, bukan diam-diam merusak data.
//
// Batas yang perlu dicatat:
//
//   - Kunci dipegang selama proses hidup. flock lepas sendiri saat
//     proses mati, jadi restart normal sesudah proses mati tidak
//     terhalang. App.Close belum melepas kunci di dalam proses
//     (Close ada di http.go, di luar cakupan perubahan ini);
//     produksi melepasnya saat proses keluar sesudah Close.
//   - Proses yang sama boleh membuka direktori yang sama lagi
//     (kunci dipakai bersama, dihitung). Ini sengaja: tes membuka
//     dua store satu direktori, dan restart dalam proses (New,
//     Close, New lagi) harus tetap jalan.
//   - Berkas kunci tidak pernah dihapus: menghapusnya selagi proses
//     lain hendak mengunci membuka celah dua inode berbeda.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const dataDirLockName = "musehood.lock"

// errDataDirLocked menandai flock gagal karena proses lain memegang kunci.
var errDataDirLocked = errors.New("direktori data sudah terkunci proses lain")

// dataDirLock menahan kunci flock untuk satu direktori. refs menghitung
// berapa pegangan dalam proses ini yang memakai kunci yang sama.
type dataDirLock struct {
	file *os.File
	refs int
}

// dataDirLockHandle adalah satu pegangan kunci. Release boleh
// dipanggil lebih dari sekali; panggilan kedua tidak berbuat apa-apa.
type dataDirLockHandle struct {
	key  string
	lock *dataDirLock
}

var (
	dataDirLocksMu sync.Mutex
	dataDirLocks   = map[string]*dataDirLock{}
)

// canonicalDataDir mengubah direktori menjadi path mutlak tanpa
// tautan simbolik, agar ejaan path yang berbeda untuk direktori
// yang sama tetap memakai satu catatan kunci.
func canonicalDataDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// acquireDataDirLock mengunci direktori data untuk proses ini.
// Bila proses ini sudah memegang kunci, hitung naik dan kembalikan
// pegangan baru tanpa mengunci ulang (flock kedua dari proses yang
// sama akan gagal, jadi kunci dipakai bersama). Bila proses lain
// memegang kunci, kembalikan error yang jelas.
func acquireDataDirLock(dir string) (*dataDirLockHandle, error) {
	key := canonicalDataDir(dir)
	dataDirLocksMu.Lock()
	defer dataDirLocksMu.Unlock()
	if held, ok := dataDirLocks[key]; ok {
		held.refs++
		return &dataDirLockHandle{key: key, lock: held}, nil
	}
	if err := os.MkdirAll(key, 0700); err != nil {
		return nil, fmt.Errorf("tidak bisa menyiapkan direktori data %s: %w", dir, err)
	}
	f, err := os.OpenFile(filepath.Join(key, dataDirLockName), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("tidak bisa membuka kunci direktori data %s: %w", dir, err)
	}
	if err := lockFileExclusive(f); err != nil {
		_ = f.Close()
		if errors.Is(err, errDataDirLocked) {
			return nil, fmt.Errorf("direktori data %s sudah dipakai proses Musehood Go lain (berkas %s terkunci); hentikan proses lain itu dulu, atau jalankan dengan direktori data lain", dir, dataDirLockName)
		}
		return nil, fmt.Errorf("tidak bisa mengunci direktori data %s: %w", dir, err)
	}
	held := &dataDirLock{file: f, refs: 1}
	dataDirLocks[key] = held
	return &dataDirLockHandle{key: key, lock: held}, nil
}

// Release melepas satu pegangan kunci. Kunci flock baru dilepas
// saat tidak ada pegangan tersisa dalam proses ini.
func (h *dataDirLockHandle) Release() {
	if h == nil || h.lock == nil {
		return
	}
	dataDirLocksMu.Lock()
	defer dataDirLocksMu.Unlock()
	held, ok := dataDirLocks[h.key]
	if !ok || held != h.lock {
		return
	}
	held.refs--
	if held.refs > 0 {
		return
	}
	delete(dataDirLocks, h.key)
	_ = unlockFile(held.file)
	_ = held.file.Close()
	h.lock = nil
}
