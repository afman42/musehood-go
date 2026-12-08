package musehood

// Nomor urut simpan (save-seq) + pengukuran ukuran blob dan durasi simpan.
//
// Tiap simpan menulis ulang seluruh blob (data.json atau data.db) tanpa
// pengukuran ambang. Helper di sini melakukan dua hal, keduanya ringan:
//
// (a) Ukur: sesudah tiap simpan yang berhasil, catat ukuran blob dan
// durasi simpan ke log berkala (slog) — tiap simpan ke-100, atau bila
// ukuran/durasi melewati ambang — agar log tidak banjir tiap simpan.
//
// (b) Nomor urut: beri tiap simpan nomor urut monotonik yang menetap di
// berkas pendamping "save-seq" di DATA_DIR, agar tulis yang tertinggal
// (mis. direktori dipulihkan dari cadangan lama) atau tabrakan dua
// penulis terdeteksi dan nomor tidak pernah mundur. Ini BUKAN event
// sourcing: nomor ini hanya penanda urutan simpan, isi blob tetap
// sumber kebenaran. Bila berkas nomor rusak atau gagal ditulis, simpan
// data tetap jalan — hanya peringatan yang dicatat.
//
// Kunci direktori (storage_lock.go) sudah mencegah dua proses menulis
// direktori yang sama; nomor ini menangkap sisanya: pulih dari
// cadangan, berkas dihapus/diutak-atik, dan dua App satu direktori
// dalam satu proses (yang diizinkan kunci karena dihitung bersama).

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// saveSeqFileName adalah nama berkas pendamping nomor urut di DATA_DIR.
const saveSeqFileName = "save-seq"

// saveLogEvery: catat pengukuran tiap simpan ke-N.
const saveLogEvery = 100

// saveSizeWarnBytes: blob sebesar ini (10 MiB) dicatat walau bukan
// simpan ke-N — tanda blob mulai membengkak dan layak dipisah.
const saveSizeWarnBytes = 10 << 20

// saveDurationWarn: simpan selama ini (1 detik) dicatat walau bukan
// simpan ke-N — tanda tulis mulai mahal.
const saveDurationWarn = time.Second

// saveSeqState mengingat nomor terakhir dan jumlah simpan yang diamati
// proses ini untuk satu direktori. Dijaga saveSeqMu.
type saveSeqState struct {
	last  uint64
	seen  bool
	count uint64
}

var (
	saveSeqMu    sync.Mutex
	saveSeqByDir = map[string]*saveSeqState{}
)

// readSaveSeqFile membaca nomor dari berkas pendamping. Berkas yang
// belum ada berarti nomor 0 (belum pernah ada simpan yang dicatat).
func readSaveSeqFile(dir string) (uint64, error) {
	raw, err := os.ReadFile(filepath.Join(dir, saveSeqFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("isi %s tidak bisa dibaca sebagai angka: %w", saveSeqFileName, err)
	}
	return n, nil
}

// writeSaveSeqFile menulis nomor secara atomik (berkas sementara +
// rename, seperti writeJSONFile) dengan izin 0600.
//
// Sengaja TANPA fsync: nomor ini hanya penanda diagnostik, bukan data.
// Satu fsync ekstra per simpan — di bawah kunci global a.mu — menambah
// latensi tiap simpan dan terbukti memperburuk tes yang sensitif waktu
// (TestCircuitBreakerOpensAndCloses: jendela breaker 80 ms terlewati,
// lolos 6/10; tanpa fsync lolos 10/10). Bila daya padam, nomor di disk
// bisa tertinggal; pembaca sudah menangani itu (lanjut dari yang
// diingat + peringatan "save-seq mundur"). data.json sendiri tetap
// difsync seperti biasa.
func writeSaveSeqFile(dir string, seq uint64) error {
	temp, err := os.CreateTemp(dir, ".save-seq-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.WriteString(strconv.FormatUint(seq, 10) + "\n"); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(dir, saveSeqFileName))
}

// backendName menamai backend aktif untuk log: "json" bila store
// jsonStore atau App tanpa store (jatuh ke JSON), selain itu "sqlite".
func backendName(store dataStore) string {
	if store == nil {
		return "json"
	}
	if _, ok := store.(jsonStore); ok {
		return "json"
	}
	return "sqlite"
}

// blobSize mengukur berkas blob aktif: data.json untuk JSON, data.db
// untuk SQLite. Bila berkas tidak bisa diukur, kembalikan -1.
func blobSize(dir string, store dataStore) int64 {
	name := "data.json"
	if backendName(store) == "sqlite" {
		name = "data.db"
	}
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		return -1
	}
	return info.Size()
}

// shouldLogSave menentukan apakah pengukuran satu simpan dicatat:
// tiap simpan ke-N, atau ukuran blob / durasi simpan melewati ambang.
func shouldLogSave(count uint64, size int64, dur time.Duration) bool {
	return count%saveLogEvery == 0 || size >= saveSizeWarnBytes || dur >= saveDurationWarn
}

// recordSave mencatat satu simpan yang sudah berhasil: majukan nomor
// urut di berkas pendamping dan catat ukuran blob + durasi bila
// waktunya. Dipanggil dari persistLocked sesudah store.save berhasil.
// Kegagalan di sini tidak pernah menggagalkan simpan yang sudah
// berhasil — hanya peringatan yang dicatat.
func recordSave(dir string, store dataStore, dur time.Duration) {
	key := canonicalDataDir(dir)
	saveSeqMu.Lock()
	defer saveSeqMu.Unlock()

	st := saveSeqByDir[key]
	if st == nil {
		st = &saveSeqState{}
		saveSeqByDir[key] = st
	}
	st.count++

	disk, rerr := readSaveSeqFile(dir)
	var next uint64
	switch {
	case rerr != nil:
		// Berkas rusak atau tidak terbaca: lanjut dari nomor
		// terakhir yang diingat proses ini, jangan mundur.
		slog.Warn("save-seq rusak; lanjut dari nomor terakhir", "dir", dir, "error", rerr, "last", st.last)
		next = st.last + 1
	case !st.seen:
		// Simpan pertama yang diamati proses ini (termasuk restart
		// normal): terima nomor di disk apa adanya dan lanjutkan.
		next = disk + 1
	case disk < st.last:
		// Berkas mundur: tulis tertinggal, mis. DATA_DIR dipulihkan
		// dari cadangan lama. Nomor tetap naik dari yang diingat.
		slog.Warn("save-seq mundur; tulis tertinggal terdeteksi", "dir", dir, "disk", disk, "last", st.last)
		next = st.last + 1
	case disk > st.last:
		// Penulis lain maju lebih dulu (instans kedua satu
		// direktori, atau kunci dilewati). Ikuti nomornya.
		slog.Warn("save-seq maju oleh penulis lain", "dir", dir, "disk", disk, "last", st.last)
		next = disk + 1
	default:
		next = disk + 1
	}
	if werr := writeSaveSeqFile(dir, next); werr != nil {
		slog.Warn("save-seq gagal ditulis", "dir", dir, "seq", next, "error", werr)
	}
	st.last = next
	st.seen = true

	size := blobSize(dir, store)
	if shouldLogSave(st.count, size, dur) {
		attrs := []any{"seq", next, "duration", dur, "backend", backendName(store)}
		if size >= 0 {
			attrs = append(attrs, "bytes", size)
		}
		slog.Info("simpan data", attrs...)
	}
}
