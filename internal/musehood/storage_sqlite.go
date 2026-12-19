//go:build (linux && (386 || amd64 || arm || arm64 || loong64 || ppc64le || riscv64 || s390x)) || (darwin && (amd64 || arm64)) || (windows && (386 || amd64 || arm64)) || (freebsd && (386 || amd64 || arm || arm64)) || (netbsd && amd64) || (openbsd && (amd64 || arm64)) || (android && arm64) || (illumos && amd64)

package musehood

// Backend SQLite (fitur 34) — hanya untuk platform yang didukung
// driver pure-Go modernc.org/sqlite (lewat modernc.org/libc).
// Platform lain memakai stub di storage_sqlite_stub.go dan tetap
// bisa memakai backend JSON.

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type sqliteStore struct {
	dir string
	db  *sql.DB
}

func openSQLiteStore(dir string) (*sqliteStore, error) {
	// busy_timeout: proses lain (mis. instans lama saat restart tumpang
	// tindih) tidak langsung gagal "database is locked". WAL: pembaca
	// tidak memblokir penulis. MaxOpenConns(1) tetap menyerialkan
	// akses dalam proses ini.
	dbPath := filepath.Join(dir, "data.db")
	// data.db memuat semua kunci API/token/hash PIN: buat dengan
	// izin 0600 sejak awal (SQLite membuat -wal/-shm mengikuti
	// izin berkas utama), jangan mengikuti umask.
	if f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		_ = f.Close()
	}
	// Escape karakter URI di path: direktori bernama "a?1" atau "b#1"
	// tidak boleh memotong path dan menulis database ke berkas lain.
	escaped := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(dbPath)
	dsn := "file:" + escaped + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS kv (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		db.Close()
		return nil, err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Chmod(dbPath+suffix, 0o600)
	}
	return &sqliteStore{dir: dir, db: db}, nil
}

func (s *sqliteStore) load() (data, error) {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM kv WHERE key = 'data'`).Scan(&raw)
	if err == sql.ErrNoRows {
		// Migrasi dari data.json bila ada; berkas JSON tetap sebagai cadangan.
		d, err := loadData(s.dir)
		if err != nil {
			return d, err
		}
		if err := s.save(d); err != nil {
			return d, err
		}
		return d, nil
	}
	if err != nil {
		return data{}, err
	}
	d, err := parseData([]byte(raw))
	if err == nil {
		return d, nil
	}
	// Blob data.db korup: pulihkan dari cadangan seperti jalur JSON.
	// Blob korup dikarantina ke berkas agar tidak hilang tanpa jejak,
	// lalu data pulih langsung ditulis kembali ke baris kv.
	recovered, backupName, recErr := tryRecoverFromBackups(s.dir, []byte(raw))
	if recErr != nil {
		return data{}, err
	}
	quarantine := filepath.Join(s.dir, "data.db.corrupt-"+time.Now().Format(autoBackupLayout)+".json")
	if werr := os.WriteFile(quarantine, []byte(raw), 0o600); werr != nil {
		slog.Error("blob data.db korup tidak bisa dikarantina", "error", werr)
	} else {
		slog.Warn("blob data.db korup dikarantina", "karantina", quarantine, "cadangan", backupName)
	}
	if serr := s.save(recovered); serr != nil {
		slog.Error("data pulih gagal ditulis kembali ke data.db", "error", serr)
	}
	return recovered, nil
}

func (s *sqliteStore) save(d data) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO kv (key, value) VALUES ('data', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(raw))
	return err
}
