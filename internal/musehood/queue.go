package musehood

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var queueID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

// Kontrak antrean (docs/queue-sse-contract.md): at-least-once dengan
// kunci idempotensi per langkah, batas baca JSON belum valid, dan
// dead-letter untuk request yang tak pernah dibalas.
var (
	// errQueueReplyConsumed: balasan untuk kunci ini sudah dipakai sekali;
	// balasan ganda ditolak agar tidak dieksekusi dua kali.
	errQueueReplyConsumed = errors.New("balasan antrean sudah dipakai; balasan ganda ditolak")
	// errQueueTimeout: request menunggu balasan melewati batas tunggu.
	errQueueTimeout = errors.New("antrean Muse kedaluwarsa: balasan tidak tiba sebelum batas tunggu")
	// errQueueInvalidReply: balasan tidak pernah menjadi JSON valid.
	errQueueInvalidReply = errors.New("balasan antrean tidak pernah menjadi JSON valid")
)

// maxQueueInvalidReads: batas baca JSON belum valid yang isinya tidak
// berubah (kira-kira 30 detik pada tick 750 ms). Selama pekerja masih
// menulis (ukuran/waktu ubah berubah), penghitung diulang dari awal.
const maxQueueInvalidReads = 40

// queueTimeoutMultiple: pengali museWait untuk batas tunggu balasan
// (bawaan 6 x 10 menit = 60 menit).
const queueTimeoutMultiple = 6

// queueInvalidRead mencatat percobaan baca JSON belum valid per request.
// attempts naik hanya bila isi berkas tidak berubah sejak baca sebelumnya.
type queueInvalidRead struct {
	attempts int
	size     int64
	modTime  time.Time
}

var (
	queueInvalidMu    sync.Mutex
	queueInvalidReads = map[string]queueInvalidRead{}
)

// queueNoteInvalidRead mencatat satu baca JSON belum valid dan
// mengembalikan jumlah percobaan berurutan untuk berkas yang tidak berubah.
func queueNoteInvalidRead(id string, size int64, modTime time.Time) int {
	queueInvalidMu.Lock()
	defer queueInvalidMu.Unlock()
	prev, ok := queueInvalidReads[id]
	if !ok || prev.size != size || !prev.modTime.Equal(modTime) {
		prev = queueInvalidRead{size: size, modTime: modTime}
	}
	prev.attempts++
	queueInvalidReads[id] = prev
	return prev.attempts
}

func queueForgetInvalidRead(id string) {
	queueInvalidMu.Lock()
	defer queueInvalidMu.Unlock()
	delete(queueInvalidReads, id)
}

type queueRequest struct {
	ID        string      `json:"id"`
	Seat      string      `json:"seat"`
	Kind      string      `json:"kind"`
	Prompt    string      `json:"prompt"`
	Context   chatContext `json:"context"`
	CreatedAt string      `json:"createdAt"`
}
type workerReply struct {
	Text      string           `json:"text"`
	ImageURL  string           `json:"imageUrl,omitempty"`
	Error     string           `json:"error,omitempty"`
	ToolsUsed []string         `json:"toolsUsed,omitempty"`
	ToolCalls []toolCallRecord `json:"toolCalls,omitempty"`
	Rollout   *rolloutRecord   `json:"rollout,omitempty"`
}

func (a *App) queuePath(folder, id string) string {
	return filepath.Join(a.dir, "queue", folder, id+".json")
}
func (a *App) activeQueueLocked(id string) *step {
	if !queueID.MatchString(id) {
		return nil
	}
	for _, j := range a.data.Jobs {
		if j.Status != "completed" && j.Index < len(j.Steps) {
			s := &j.Steps[j.Index]
			if s.QueueID == id {
				return s
			}
		}
	}
	return nil
}
func (a *App) readQueueRequest(id string) (queueRequest, error) {
	var q queueRequest
	raw, err := os.ReadFile(a.queuePath("requests", id))
	if err == nil {
		err = json.Unmarshal(raw, &q)
	}
	return q, err
}
func (a *App) pendingLocked() []queueRequest {
	pending := []queueRequest{}
	for _, j := range a.data.Jobs {
		if jobTerminal(j) || j.Index >= len(j.Steps) {
			continue
		}
		id := j.Steps[j.Index].QueueID
		if !queueID.MatchString(id) {
			continue
		}
		if _, err := os.Stat(a.queuePath("responses", id)); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		// Balasan sudah dipakai (arsip consumed/): jangan tawarkan
		// request ini lagi ke pekerja — langkahnya sudah selesai atau
		// sedang dalam jendela restart sebelum disimpan.
		if a.queueConsumed(id) {
			continue
		}
		if q, err := a.readQueueRequest(id); err == nil {
			pending = append(pending, q)
		}
	}
	return pending
}

// queueConsumed melaporkan apakah balasan untuk id sudah dipakai sekali
// (arsip queue/consumed/<id>.json ada).
func (a *App) queueConsumed(id string) bool {
	_, err := os.Stat(a.queuePath("consumed", id))
	return err == nil
}

// archiveConsumedReply memindahkan berkas respons ke arsip consumed/
// sebelum balasan dipakai. Rename satu filesystem ini adalah bukti
// pengiriman pertama yang tahan restart.
func (a *App) archiveConsumedReply(id string) error {
	dir := filepath.Join(a.dir, "queue", "consumed")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.Rename(a.queuePath("responses", id), a.queuePath("consumed", id))
}

// queueQueuedAtLocked mengembalikan waktu request diantrekan: QueuedAt
// langkah dulu, lalu waktu ubah berkas request bila langkah tak ada.
func (a *App) queueQueuedAtLocked(id string) (time.Time, bool) {
	if s := a.activeQueueLocked(id); s != nil {
		if t, err := time.Parse(time.RFC3339Nano, s.QueuedAt); err == nil {
			return t, true
		}
	}
	if info, err := os.Stat(a.queuePath("requests", id)); err == nil {
		return info.ModTime(), true
	}
	return time.Time{}, false
}

// queueTimeout adalah batas tunggu balasan untuk satu request.
func (a *App) queueTimeout() time.Duration {
	wait := a.museWait
	if wait <= 0 {
		wait = 10 * time.Minute
	}
	return queueTimeoutMultiple * wait
}

// queueExpiredLocked melaporkan apakah request sudah menunggu balasan
// melewati batas tunggu.
func (a *App) queueExpiredLocked(id string) bool {
	queuedAt, ok := a.queueQueuedAtLocked(id)
	return ok && time.Since(queuedAt) > a.queueTimeout()
}

// deadLetterQueueLocked memindahkan request + respons (bila ada) ke
// queue/dead/requests|responses/ sebagai arsip diagnosis. Berkas
// dead-letter tidak dibaca ulang dan tidak dihapus saat ruang dibersihkan.
func (a *App) deadLetterQueueLocked(id, reason string) error {
	queueForgetInvalidRead(id)
	moved := false
	for _, folder := range []string{"requests", "responses"} {
		src := a.queuePath(folder, id)
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		dstDir := filepath.Join(a.dir, "queue", "dead", folder)
		if err := os.MkdirAll(dstDir, 0700); err != nil {
			return err
		}
		if err := os.Rename(src, a.queuePath(filepath.Join("dead", folder), id)); err != nil {
			return err
		}
		moved = true
	}
	if moved {
		slog.Warn("antrean Muse masuk dead-letter", "queueId", id, "reason", reason)
	}
	return nil
}

func (a *App) readWorkerReply(id string) ([]byte, error) {
	if !queueID.MatchString(id) {
		return nil, problem(400, "ID antrean tidak valid.")
	}
	// Balasan yang sudah dipakai sekali tidak boleh dipakai lagi.
	// Arsip consumed/ adalah bukti pengiriman pertama; balasan ganda
	// (pekerja menulis ulang, atau server dimulai ulang sesudah memakai
	// balasan tapi sebelum menyimpan) ditolak dengan error agar langkah
	// gagal terlihat, bukan dieksekusi dua kali.
	if a.queueConsumed(id) {
		slog.Warn("balasan antrean ganda ditolak", "queueId", id)
		return nil, errQueueReplyConsumed
	}
	info, err := os.Stat(a.queuePath("responses", id))
	if errors.Is(err, os.ErrNotExist) {
		// Belum ada balasan: putus penantian bila batas tunggu habis.
		if a.queueExpiredLocked(id) {
			if derr := a.deadLetterQueueLocked(id, "batas tunggu balasan habis"); derr != nil {
				return nil, derr
			}
			return nil, errQueueTimeout
		}
		queueForgetInvalidRead(id)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := os.Open(a.queuePath("responses", id))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, large, err := limitedRead(f, 16*1024*1024)
	if large {
		return nil, problem(413, "Respons pekerja Muse terlalu besar.")
	}
	if err == nil && !json.Valid(raw) {
		// Pekerja mungkin masih menulis: baca ulang di tick berikut,
		// tapi tidak tanpa batas. Bila batas tunggu habis lebih dulu,
		// dead-letter menang atas hitungan baca.
		if a.queueExpiredLocked(id) {
			if derr := a.deadLetterQueueLocked(id, "batas tunggu balasan habis"); derr != nil {
				return nil, derr
			}
			return nil, errQueueTimeout
		}
		if attempts := queueNoteInvalidRead(id, info.Size(), info.ModTime()); attempts > maxQueueInvalidReads {
			if derr := a.deadLetterQueueLocked(id, "JSON balasan tidak valid sesudah batas baca"); derr != nil {
				return nil, derr
			}
			return nil, errQueueInvalidReply
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// JSON utuh: pindahkan ke arsip consumed/ sebelum dikembalikan,
	// agar balasan yang sama tidak bisa dibaca kedua kali.
	queueForgetInvalidRead(id)
	if err := a.archiveConsumedReply(id); err != nil {
		return nil, err
	}
	return raw, err
}
func (a *App) validateWorker(ctx context.Context, kind string, reply workerReply) (workerReply, error) {
	if reply.Error != "" {
		text := []rune(reply.Error)
		if len(text) > 30000 {
			text = text[:30000]
		}
		return workerReply{Error: string(text)}, nil
	}
	if jsLength(reply.Text) > 100000 {
		return workerReply{}, problem(400, "Teks pekerja Muse tidak valid (maksimal 100.000 karakter).")
	}
	if kind == "image" && reply.ImageURL == "" {
		return workerReply{}, problem(400, "Respons pembuatan gambar wajib memuat imageUrl gambar asli.")
	}
	if reply.ImageURL != "" {
		path, err := a.resolveImage(ctx, reply.ImageURL)
		if err != nil {
			return workerReply{}, err
		}
		reply.ImageURL = path
	}
	reply.Text = strings.TrimSpace(reply.Text)
	if reply.Text == "" && reply.ImageURL == "" {
		return workerReply{}, problem(400, "Respons Muse wajib memuat text atau imageUrl.")
	}
	return reply, nil
}

// cancelQueueIDsLocked menghapus file antrean untuk ID tertentu saja,
// dipakai saat membersihkan satu ruang agar antrean ruang lain tetap jalan.
// Arsip consumed/ ikut dihapus (balasan sudah tersimpan di state);
// berkas dead/ dibiarkan sebagai arsip diagnosis.
func (a *App) cancelQueueIDsLocked(ids map[string]bool) error {
	for _, folder := range []string{"requests", "responses", "consumed"} {
		for id := range ids {
			if !queueID.MatchString(id) {
				continue
			}
			if err := os.Remove(a.queuePath(folder, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func (a *App) cancelQueueLocked() error {
	for _, folder := range []string{"requests", "responses", "consumed"} {
		dir := filepath.Join(a.dir, "queue", folder)
		entries, err := os.ReadDir(dir)
		if err != nil {
			// consumed/ dibuat malas (baru ada sesudah balasan pertama
			// dipakai); folder itu belum ada bukan error. requests/
			// dan responses/ dibuat saat server mulai, jadi hilangnya
			// mereka tetap error seperti dulu.
			if folder == "consumed" && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		for _, entry := range entries {
			name := strings.TrimSuffix(strings.TrimSuffix(entry.Name(), ".tmp"), ".json")
			if !entry.IsDir() && queueID.MatchString(name) {
				if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
	}
	return nil
}
