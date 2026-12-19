package musehood

// Tes kunci direktori data (satu proses per DATA_DIR, lihat
// storage_lock.go): proses kedua yang membuka direktori yang sama
// harus gagal dengan pesan jelas, proses yang sama boleh membuka
// lagi (tes dan restart dalam proses), dan kunci lepas saat proses
// pemegang mati.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDataDirLockSecondProcess: dua openStore pada DATA_DIR yang
// sama dari dua proses — yang kedua gagal jelas. Anak (proses kedua)
// memegang kunci lewat variabel env, induk mencoba openStore.
func TestDataDirLockSecondProcess(t *testing.T) {
	if os.Getenv("MUSEHOOD_TEST_LOCK_HOLDER") == "1" {
		holdDataDirLockForTest()
		return
	}
	dir := t.TempDir()
	ready := filepath.Join(t.TempDir(), "ready")
	cmd := exec.Command(os.Args[0], "-test.run=^TestDataDirLockSecondProcess$", "-test.count=1")
	cmd.Env = append(os.Environ(),
		"MUSEHOOD_TEST_LOCK_HOLDER=1",
		"MUSEHOOD_TEST_LOCK_DIR="+dir,
		"MUSEHOOD_TEST_LOCK_READY="+ready,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if got, err := os.ReadFile(ready); err == nil {
			if string(got) != "ok" {
				t.Fatalf("proses anak gagal mengunci: %s (output: %s)", got, out.String())
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("proses anak tidak siap dalam 30 detik (output: %s)", out.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Proses kedua membuka direktori yang sama: harus gagal jelas.
	if _, err := openStore(dir); err == nil {
		t.Fatal("openStore dari proses kedua pada DATA_DIR yang sama harus gagal")
	} else if !strings.Contains(err.Error(), "sudah dipakai") || !strings.Contains(err.Error(), "proses") {
		t.Fatalf("pesan error kurang jelas: %v", err)
	}
	// Matikan pemegang kunci: buka ulang harus berhasil lagi
	// (restart normal sesudah proses mati tidak terhalang kunci).
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if _, err := openStore(dir); err != nil {
		t.Fatalf("openStore sesudah pemegang kunci mati harus berhasil: %v", err)
	}
}

// holdDataDirLockForTest: mode anak — kunci direktori, beri tahu
// induk lewat berkas ready, lalu tidur sampai induk mematikan.
// Hanya dipakai lewat env MUSEHOOD_TEST_LOCK_HOLDER=1.
func holdDataDirLockForTest() {
	dir := os.Getenv("MUSEHOOD_TEST_LOCK_DIR")
	ready := os.Getenv("MUSEHOOD_TEST_LOCK_READY")
	fail := func(msg string) {
		_ = os.WriteFile(ready, []byte(msg), 0600)
		os.Exit(2)
	}
	if dir == "" || ready == "" {
		fail("env MUSEHOOD_TEST_LOCK_DIR / MUSEHOOD_TEST_LOCK_READY kosong")
	}
	if _, err := acquireDataDirLock(dir); err != nil {
		fail("gagal mengunci: " + err.Error())
	}
	if err := os.WriteFile(ready, []byte("ok"), 0600); err != nil {
		os.Exit(2)
	}
	time.Sleep(120 * time.Second)
}

// TestDataDirLockSameProcessShares: proses yang sama membuka
// direktori yang sama dua kali — keduanya berhasil (berbagi kunci).
// Perilaku ini dipakai tes berat (dua store satu direktori) dan
// restart dalam proses, jadi tidak boleh rusak.
func TestDataDirLockSameProcessShares(t *testing.T) {
	dir := t.TempDir()
	first, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := openStore(dir)
	if err != nil {
		t.Fatalf("openStore kedua dalam proses yang sama harus berbagi kunci, bukan gagal: %v", err)
	}
	d, err := first.load()
	if err != nil {
		t.Fatal(err)
	}
	if err := second.save(d); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "musehood.lock"))
	if err != nil {
		t.Fatal("berkas musehood.lock tidak ada sesudah openStore:", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("izin musehood.lock %o, mau 0600", info.Mode().Perm())
	}
}

// TestDataDirLockAcquireRelease: acquire dua kali menaikkan hitung,
// Release menurunkannya, dan kunci hilang dari catatan sesudah
// semua Release.
func TestDataDirLockAcquireRelease(t *testing.T) {
	dir := t.TempDir()
	h1, err := acquireDataDirLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := acquireDataDirLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := canonicalDataDir(dir)
	dataDirLocksMu.Lock()
	held := dataDirLocks[key]
	dataDirLocksMu.Unlock()
	if held == nil || held.refs != 2 {
		t.Fatalf("refs sesudah dua acquire: %+v, mau refs 2", held)
	}
	h1.Release()
	dataDirLocksMu.Lock()
	held = dataDirLocks[key]
	dataDirLocksMu.Unlock()
	if held == nil || held.refs != 1 {
		t.Fatalf("refs sesudah satu Release: %+v, mau refs 1", held)
	}
	h2.Release()
	dataDirLocksMu.Lock()
	_, ok := dataDirLocks[key]
	dataDirLocksMu.Unlock()
	if ok {
		t.Fatal("kunci masih tercatat sesudah semua Release")
	}
	h3, err := acquireDataDirLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	h3.Release()
}

// TestDataDirLockFailedOpenReleases: openStore yang gagal sesudah
// kunci didapat (data.db rusak) harus melepas kunci, agar buka
// ulang sebagai JSON bisa jalan.
func TestDataDirLockFailedOpenReleases(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.db"), []byte("bukan sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSEHOOD_STORAGE", "sqlite")
	store, err := openStore(dir)
	if err == nil {
		if _, lerr := store.load(); lerr == nil {
			t.Fatal("data.db rusak harus gagal di open atau load")
		}
		return
	}
	key := canonicalDataDir(dir)
	dataDirLocksMu.Lock()
	_, ok := dataDirLocks[key]
	dataDirLocksMu.Unlock()
	if ok {
		t.Fatal("kunci masih tercatat sesudah openStore gagal")
	}
	t.Setenv("MUSEHOOD_STORAGE", "json")
	if _, err := openStore(dir); err != nil {
		t.Fatalf("openStore sesudah gagal harus bisa: %v", err)
	}
}

// TestDataDirLockRestartSameProcess: New, Close, lalu New lagi pada
// direktori yang sama dalam proses yang sama harus berhasil.
func TestDataDirLockRestartSameProcess(t *testing.T) {
	dir := t.TempDir()
	first, err := New(Options{DataDir: dir, PollInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	second, err := New(Options{DataDir: dir, PollInterval: time.Hour})
	if err != nil {
		t.Fatalf("restart dalam proses yang sama sesudah Close harus berhasil: %v", err)
	}
	defer second.Close()
}

// TestDataDirLockDoubleRelease: Release kedua pada pegangan yang sama
// tidak berbuat apa-apa, juga saat pegangan lain masih memegang kunci.
func TestDataDirLockDoubleRelease(t *testing.T) {
	dir := t.TempDir()
	h1, err := acquireDataDirLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := acquireDataDirLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	h1.Release()
	h1.Release()
	// h2 masih memegang: catatan kunci harus tetap ada dengan refs=1.
	dataDirLocksMu.Lock()
	held, ok := dataDirLocks[canonicalDataDir(dir)]
	refs := 0
	if ok {
		refs = held.refs
	}
	dataDirLocksMu.Unlock()
	if !ok || refs != 1 {
		t.Fatalf("sesudah double-release h1: ok=%v refs=%d, mau ok=true refs=1", ok, refs)
	}
	h2.Release()
	h2.Release()
}
