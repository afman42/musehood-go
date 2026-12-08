package musehood

// Tes nomor urut simpan (save-seq) + pengukuran ukuran blob dan durasi
// simpan. Tiap tes memakai direktori data sendiri agar peta ingatan
// nomor per direktori tidak saling memengaruhi antar tes.

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// captureSlog mengarahkan log slog bawaan ke buffer selama tes berjalan.
func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func newSaveSeqApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Options{DataDir: dir, PollInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, dir
}

func readSaveSeq(t *testing.T, dir string) uint64 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, saveSeqFileName))
	if err != nil {
		t.Fatalf("baca %s: %v", saveSeqFileName, err)
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		t.Fatalf("isi %s bukan angka: %q (%v)", saveSeqFileName, raw, err)
	}
	return n
}

func TestSaveSeqMonotonic(t *testing.T) {
	a, dir := newSaveSeqApp(t)
	// New() sudah menyimpan sekali saat start: nomor pertama 1.
	if got := readSaveSeq(t, dir); got != 1 {
		t.Fatalf("sesudah New, save-seq = %d, mau 1", got)
	}
	for i := 0; i < 3; i++ {
		if err := a.saveLocked(); err != nil {
			t.Fatal(err)
		}
	}
	if got := readSaveSeq(t, dir); got != 4 {
		t.Fatalf("sesudah 3 simpan lagi, save-seq = %d, mau 4", got)
	}
	if info, err := os.Stat(filepath.Join(dir, saveSeqFileName)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("izin %s = %v (err %v), mau 0600", saveSeqFileName, info.Mode().Perm(), err)
	}
}

func TestSaveSeqStaleWriteDetected(t *testing.T) {
	logs := captureSlog(t)
	a, dir := newSaveSeqApp(t)
	for i := 0; i < 2; i++ {
		if err := a.saveLocked(); err != nil {
			t.Fatal(err)
		}
	}
	if got := readSaveSeq(t, dir); got != 3 {
		t.Fatalf("awal save-seq = %d, mau 3", got)
	}
	// Simulasi DATA_DIR dipulihkan dari cadangan lama: berkas nomor
	// mundur ke 1. Simpan berikut harus tetap naik dari 3, bukan dari 1.
	if err := os.WriteFile(filepath.Join(dir, saveSeqFileName), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	if got := readSaveSeq(t, dir); got != 4 {
		t.Fatalf("sesudah tulis tertinggal, save-seq = %d, mau 4", got)
	}
	if !strings.Contains(logs.String(), "mundur") {
		t.Fatalf("peringatan tulis tertinggal tidak tercatat; log:\n%s", logs.String())
	}
}

func TestSaveSeqOtherWriterAdopted(t *testing.T) {
	logs := captureSlog(t)
	a, dir := newSaveSeqApp(t)
	// Simulasi penulis lain maju lebih dulu (instans kedua / kunci dilewati).
	if err := os.WriteFile(filepath.Join(dir, saveSeqFileName), []byte("50\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	if got := readSaveSeq(t, dir); got != 51 {
		t.Fatalf("sesudah penulis lain, save-seq = %d, mau 51", got)
	}
	if !strings.Contains(logs.String(), "penulis lain") {
		t.Fatalf("peringatan penulis lain tidak tercatat; log:\n%s", logs.String())
	}
}

func TestSaveSeqCorruptFileDoesNotFailSave(t *testing.T) {
	logs := captureSlog(t)
	a, dir := newSaveSeqApp(t)
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	if got := readSaveSeq(t, dir); got != 2 {
		t.Fatalf("awal save-seq = %d, mau 2", got)
	}
	if err := os.WriteFile(filepath.Join(dir, saveSeqFileName), []byte("bukan-angka\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Berkas rusak tidak boleh menggagalkan simpan data.
	if err := a.saveLocked(); err != nil {
		t.Fatalf("simpan dengan save-seq rusak gagal: %v", err)
	}
	if got := readSaveSeq(t, dir); got != 3 {
		t.Fatalf("sesudah berkas rusak, save-seq = %d, mau 3", got)
	}
	if !strings.Contains(logs.String(), "rusak") {
		t.Fatalf("peringatan berkas rusak tidak tercatat; log:\n%s", logs.String())
	}
}

func TestSaveSeqRestartContinues(t *testing.T) {
	a, dir := newSaveSeqApp(t)
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	a.Close()
	// Proses baru (New lagi, direktori sama): nomor lanjut dari disk.
	b, err := New(Options{DataDir: dir, PollInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	if got := readSaveSeq(t, dir); got != 3 {
		t.Fatalf("sesudah restart, save-seq = %d, mau 3", got)
	}
}

func TestShouldLogSave(t *testing.T) {
	if !shouldLogSave(100, 100, time.Millisecond) {
		t.Error("simpan ke-100 harus dicatat")
	}
	if !shouldLogSave(200, 100, time.Millisecond) {
		t.Error("simpan ke-200 harus dicatat")
	}
	if shouldLogSave(1, 100, time.Millisecond) {
		t.Error("simpan ke-1 tidak boleh dicatat (bukan kelipatan, di bawah ambang)")
	}
	if !shouldLogSave(3, saveSizeWarnBytes, time.Millisecond) {
		t.Error("blob di ambang ukuran harus dicatat")
	}
	if !shouldLogSave(3, 100, saveDurationWarn) {
		t.Error("simpan selama ambang durasi harus dicatat")
	}
}

func TestSavePeriodicLog(t *testing.T) {
	logs := captureSlog(t)
	a, _ := newSaveSeqApp(t)
	// New() menghitung 1 simpan; 119 lagi mencapai kelipatan ke-100.
	for i := 0; i < 119; i++ {
		if err := a.saveLocked(); err != nil {
			t.Fatal(err)
		}
	}
	out := logs.String()
	if !strings.Contains(out, "simpan data") {
		t.Fatalf("log berkala tidak muncul sesudah 120 simpan; log:\n%s", out)
	}
	for _, want := range []string{"seq=", "bytes=", "duration="} {
		if !strings.Contains(out, want) {
			t.Fatalf("log berkala kehilangan kolom %s; log:\n%s", want, out)
		}
	}
}
