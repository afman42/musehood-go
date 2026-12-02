package musehood

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Log proses (event log) adalah catatan menyeluruh proses yang terjadi
// di aplikasi — pemakaian tool, jalan kursi, panggilan provider dan
// reconnect-nya, jadwal terkirim, pesan Telegram, panel Git,
// persetujuan, backup, dan peristiwa sistem — yang ditulis sebagai
// file JSONL di folder logs/ dalam direktori data (-data-dir).
//
// Berbeda dari log audit tool (a.data.ToolLog di data.json, maks 5.000
// entri, hanya tool), log proses hidup sebagai file append-only yang
// bisa dibaca langsung dari disk (grep/jq), bertahan melewati restart,
// dan mencakup semua jenis proses. Satu file per hari
// (events-YYYY-MM-DD.jsonl); bila file melewati batas ukuran, tulisan
// lanjut ke bagian berikutnya (events-YYYY-MM-DD.1.jsonl, dst.).
// File yang lebih tua dari masa simpan dihapus saat hari berganti dan
// saat server mulai.
//
// Ringkasan dan detail disensor dari pola rahasia (redactSecretPatterns)
// dan dipotong sebelum ditulis, sama seperti log audit tool. Kegagalan
// menulis log tidak pernah menggagalkan proses yang dicatat.

const (
	// eventLogDirName adalah folder log proses di dalam direktori data.
	eventLogDirName = "logs"
	// eventLogKeepDays adalah masa simpan file log proses (hari).
	eventLogKeepDays = 14
	// eventLogMaxLimit adalah batas entri terbanyak per permintaan baca.
	eventLogMaxLimit = 1000
)

// eventLogMaxBytes adalah batas ukuran satu file log sebelum lanjut ke
// bagian berikutnya. Variabel paket agar tes bisa memperkecilnya.
var eventLogMaxBytes int64 = 10 << 20

// eventLogEntry adalah satu catatan proses. OK kosong (nil) berarti
// peristiwa tidak punya status berhasil/gagal.
type eventLogEntry struct {
	Time       string         `json:"time"`
	Kind       string         `json:"kind"`
	SeatCode   string         `json:"seatCode,omitempty"`
	SeatName   string         `json:"seatName,omitempty"`
	Room       string         `json:"room,omitempty"`
	Summary    string         `json:"summary"`
	OK         *bool          `json:"ok,omitempty"`
	DurationMs int64          `json:"durationMs,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

// eventLogState adalah keadaan penulis log proses (satu-satunya field
// log proses di App, agar file inti tidak membesar).
type eventLogState struct {
	mu       sync.Mutex
	file     *os.File
	day      string
	part     int
	size     int64
	sweptDay string
	enabled  atomic.Bool
}

// initEventLog menyalakan saklar dari pengaturan, menyapu file lama,
// dan mencatat peristiwa mulai server.
func (a *App) initEventLog(version string) {
	a.events.enabled.Store(a.data.Settings.eventLogOn())
	sweepEventLogs(a.eventLogDir(), time.Now())
	a.logEvent(eventLogEntry{Kind: "system", Summary: "server mulai (versi " + version + ")"})
}

// shutdownEventLog mencatat peristiwa berhenti lalu menutup file log.
func (a *App) shutdownEventLog() {
	a.logEvent(eventLogEntry{Kind: "system", Summary: "server berhenti"})
	a.closeEventLog()
}

// logToolEvent mencatat satu pemakaian tool ke log proses.
func (a *App) logToolEvent(s seat, room, name, arg, result string, duration time.Duration) {
	a.logEvent(eventLogEntry{
		Kind: "tool", SeatCode: s.Code, SeatName: s.Name, Room: room,
		Summary: "tool " + name + ": " + truncateRunes(redactToolArg(name, arg), 200),
		OK:      boolPtr(toolResultOK(result)), DurationMs: duration.Milliseconds(),
		Detail: map[string]any{"tool": name},
	})
}

// logApprovalEvent mencatat satu keputusan persetujuan ke log proses.
func (a *App) logApprovalEvent(req *approval, approved bool) {
	verdict := "ditolak"
	if approved {
		verdict = "disetujui"
	}
	a.logEvent(eventLogEntry{
		Kind: "approval", SeatCode: req.SeatCode, SeatName: req.SeatName, OK: boolPtr(approved),
		Summary: "persetujuan " + req.Kind + " untuk " + req.SeatName + ": " + verdict,
		Detail:  map[string]any{"approvalKind": req.Kind, "detail": truncateRunes(req.Detail, 300)},
	})
}

// applyEventLogEnabled menerapkan patch saklar log proses ke data
// berikutnya (dipanggil updateSettingsLocked).
func applyEventLogEnabled(next *data, patch *bool) {
	if patch != nil {
		enabled := *patch
		next.Settings.EventLogEnabled = &enabled
	}
}

// eventLogOn melaporkan apakah log proses boleh ditulis menurut
// pengaturan (nil = aktif).
func (s settings) eventLogOn() bool {
	return s.EventLogEnabled == nil || *s.EventLogEnabled
}

// eventLogDir mengembalikan folder log proses di direktori data.
func (a *App) eventLogDir() string {
	return filepath.Join(a.dir, eventLogDirName)
}

// logEvent menulis satu entri log proses. Aman dipanggil sambil
// memegang a.mu (mutex sendiri) dan dari goroutine mana pun. Entri
// disensor dan dipotong sebelum ditulis; error tulis ditelan.
func (a *App) logEvent(entry eventLogEntry) {
	if !a.events.enabled.Load() {
		return
	}
	nowTime := time.Now()
	if entry.Time == "" {
		entry.Time = nowTime.Format(time.RFC3339)
	}
	entry.Summary = truncateRunes(redactSecretPatterns(entry.Summary), 300)
	for key, value := range entry.Detail {
		if text, ok := value.(string); ok {
			entry.Detail[key] = truncateRunes(redactSecretPatterns(text), 500)
		}
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	raw = append(raw, '\n')

	a.events.mu.Lock()
	defer a.events.mu.Unlock()
	day := nowTime.Format("2006-01-02")
	if a.events.file == nil || a.events.day != day || a.events.size >= eventLogMaxBytes {
		if err := a.openEventFileLocked(day); err != nil {
			return
		}
	}
	n, err := a.events.file.Write(raw)
	if err != nil {
		return
	}
	a.events.size += int64(n)
}

// openEventFileLocked membuka file log untuk hari itu pada bagian yang
// tepat: lanjutkan bagian terakhir bila masih di bawah batas ukuran,
// mulai bagian baru bila sudah penuh. Pemanggil memegang eventMu.
func (a *App) openEventFileLocked(day string) error {
	if a.events.file != nil {
		_ = a.events.file.Close()
		a.events.file = nil
	}
	dir := a.eventLogDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	part := 0
	for {
		path := eventLogPath(dir, day, part)
		info, err := os.Stat(path)
		if err != nil || info.Size() < eventLogMaxBytes {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
			if err != nil {
				return err
			}
			a.events.file = f
			a.events.day = day
			a.events.part = part
			if err == nil && info != nil {
				a.events.size = info.Size()
			} else {
				a.events.size = 0
			}
			if a.events.sweptDay != day {
				a.events.sweptDay = day
				sweepEventLogs(dir, time.Now())
			}
			return nil
		}
		part++
	}
}

// eventLogPath membangun nama file log untuk satu hari dan bagian.
func eventLogPath(dir, day string, part int) string {
	if part == 0 {
		return filepath.Join(dir, "events-"+day+".jsonl")
	}
	return filepath.Join(dir, fmt.Sprintf("events-%s.%d.jsonl", day, part))
}

// sweepEventLogs menghapus file log yang tanggalnya lebih tua dari
// masa simpan. File dengan nama tak dikenal dibiarkan.
func sweepEventLogs(dir string, nowTime time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := nowTime.AddDate(0, 0, -eventLogKeepDays).Format("2006-01-02")
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "events-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(strings.TrimPrefix(name, "events-"), ".jsonl")
		if i := strings.LastIndex(day, "."); i >= 0 {
			day = day[:i]
		}
		if len(day) == 10 && day < cutoff {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// closeEventLog menutup file log yang terbuka (dipanggil saat Close).
func (a *App) closeEventLog() {
	a.events.mu.Lock()
	defer a.events.mu.Unlock()
	if a.events.file != nil {
		_ = a.events.file.Close()
		a.events.file = nil
	}
}

// readEventLog membaca entri log proses terbaru dulu dari file-file di
// folder logs/, dengan filter opsional jenis dan kursi. Membaca dari
// file terbaru ke belakang sampai limit tercapai.
func (a *App) readEventLog(limit int, kindFilter, seatFilter string) []eventLogEntry {
	dir := a.eventLogDir()
	names, err := filepath.Glob(filepath.Join(dir, "events-*.jsonl"))
	if err != nil || len(names) == 0 {
		return []eventLogEntry{}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	entries := []eventLogEntry{}
	for _, path := range names {
		if len(entries) >= limit {
			break
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
		for i := len(lines) - 1; i >= 0 && len(entries) < limit; i-- {
			if strings.TrimSpace(lines[i]) == "" {
				continue
			}
			var entry eventLogEntry
			if err := json.Unmarshal([]byte(lines[i]), &entry); err != nil {
				continue
			}
			if kindFilter != "" && !strings.EqualFold(entry.Kind, kindFilter) {
				continue
			}
			if seatFilter != "" && !strings.EqualFold(entry.SeatCode, seatFilter) && !strings.EqualFold(entry.SeatName, seatFilter) {
				continue
			}
			entries = append(entries, entry)
		}
	}
	return entries
}

// eventLogEndpoint menyajikan log proses: entri terbaru dulu, dengan
// filter opsional ?kind=<jenis> dan ?seat=<kode|nama> (tidak peka huruf
// besar/kecil), serta ?limit= (bawaan 100, maks eventLogMaxLimit).
func (a *App) eventLogEndpoint(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > eventLogMaxLimit {
		limit = eventLogMaxLimit
	}
	kindFilter := strings.TrimSpace(r.URL.Query().Get("kind"))
	seatFilter := strings.TrimSpace(r.URL.Query().Get("seat"))
	entries := a.readEventLog(limit, kindFilter, seatFilter)
	return 200, mustJSON(map[string]any{"entries": entries}), nil
}
