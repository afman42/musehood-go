package musehood

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
)

// Lanjutan Book 1 (docs/harness-book1.md, opsi 1-5 yang disetujui
// pemilik 30 Nov 2026):
//
// 1. Reactive compact penuh: saat konteks overflow, riwayat lama
//    diringkas (bukan hanya dipotong); pemotongan tetap jadi fallback.
// 2. Budget token per lapisan konteks: tiap lapisan prompt punya
//    anggaran sendiri; lapisan yang lewat dipangkas menurut prioritas.
// 3. Propagasi abort induk -> subagent: membatalkan pekerjaan induk
//    ikut membatalkan pekerjaan anak di ruang subagent-nya.
// 4. Fase verifikasi terpisah yang wajib untuk tugas kode: sesudah
//    loop utama, runtime menjalankan fase verifikasi eksplisit
//    (maksimal 2 putaran) sebelum balasan ditutup; bila tetap tidak
//    terverifikasi, balasan diberi catatan jujur.
// 5. Objek state lintas-putaran (turnState): satu struct membawa
//    tugas, putaran, tool dipakai, file diubah, dan status verifikasi
//    antar-putaran di loop teks maupun native.

// --- Item 5: state lintas-putaran ---

// turnState adalah state terstruktur satu balasan kursi yang dibawa
// antar-putaran tool. Loop teks (tools.go) dan loop native
// (depth2_gateway.go) memakai struct yang sama agar penghitung
// pemulihan, daftar tool, file yang diubah, dan status verifikasi
// tidak tersebar sebagai variabel lepas.
type turnState struct {
	Task                string
	Round               int
	ToolsUsed           []string
	FilesChanged        []string
	WroteCode           bool
	Verified            bool
	VerifyOK            bool
	Recoveries          int
	Nudges              int
	LengthContinuations int
	EmptyRetries        int
	VerifyNudges        int
	ContextCompactTried bool
}

// recordTool mencatat satu panggilan tool ke state: nama tool, file
// kode yang diubah (bila tool tulis menyasar file kode), dan status
// verifikasi (bila tool verifikasi dijalankan).
func (ts *turnState) recordTool(name, arg, result string) {
	ts.ToolsUsed = append(ts.ToolsUsed, name)
	if looksLikeCodeWrite(name, arg) {
		ts.WroteCode = true
		if p := codeWritePath(name, arg); p != "" {
			seen := false
			for _, f := range ts.FilesChanged {
				if f == p {
					seen = true
					break
				}
			}
			if !seen {
				ts.FilesChanged = append(ts.FilesChanged, p)
			}
		}
	}
	if verifyTools[name] {
		ts.Verified = true
		ts.VerifyOK = toolResultOK(result)
	}
}

// statusLine merangkum state dalam satu baris untuk disisipkan ke
// pesan lanjutan antar-putaran, agar model melihat kemajuan tugasnya
// sendiri (file yang sudah diubah, verifikasi yang belum jalan).
func (ts *turnState) statusLine() string {
	files := "tidak ada"
	if len(ts.FilesChanged) > 0 {
		files = strings.Join(ts.FilesChanged, ", ")
	}
	verify := "belum dijalankan"
	if ts.Verified && ts.VerifyOK {
		verify = "sudah dijalankan, hasil OK"
	} else if ts.Verified {
		verify = "sudah dijalankan, hasil belum OK"
	}
	return fmt.Sprintf("Status tugas sejauh ini: putaran %d; tool dipakai: %s; file kode diubah: %s; verifikasi: %s.",
		ts.Round, strings.Join(ts.ToolsUsed, ", "), files, verify)
}

// codeWritePath mengekstrak path file dari argumen tool tulis (JSON
// "path"/"file"/"filename"/"name", baris pertama protokol teks, atau
// baris "+++ " pada apply_patch). Kosong bila tidak terbaca.
func codeWritePath(name, arg string) string {
	if name == "apply_patch" {
		for _, line := range strings.Split(arg, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "+++ ") {
				p := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
				return strings.TrimPrefix(p, "b/")
			}
		}
		return ""
	}
	var obj map[string]any
	if json.Unmarshal([]byte(arg), &obj) == nil {
		for _, k := range []string{"path", "file", "filename", "name"} {
			if v, ok := obj[k].(string); ok && v != "" {
				return v
			}
		}
	}
	first, _, _ := strings.Cut(arg, "\n")
	return strings.TrimSpace(first)
}

// toolContinuationPromptWithState adalah toolContinuationPrompt yang
// menyertakan baris status turnState, agar state lintas-putaran benar
// dipakai model, bukan hanya dicatat runtime.
func toolContinuationPromptWithState(name, result string, lastRound bool, ts *turnState) string {
	prompt := toolContinuationPrompt(name, result, lastRound)
	if ts != nil {
		prompt += "\n\n" + ts.statusLine()
	}
	return prompt
}

// --- Item 2: budget token per lapisan konteks ---

// contextLayerBudgets adalah anggaran token (estimasi) per lapisan
// konteks. Lapisan yang melebihi anggarannya dipangkas dari ekor
// dengan penanda jujur; lapisan riwayat tetap diatur budget karakter
// total (applyContextBudget). Prioritas pemangkasan: dokumen dan
// katalog skill dipangkas lebih dulu (anggaran kecil), instruksi tool
// dan sistem dipertahankan paling lama (anggaran besar) karena
// keduanya menentukan perilaku dan keamanan.
type contextLayerBudgets struct {
	System       int
	Memory       int
	Skills       int
	Documents    int
	Tools        int
	SkillCatalog int
	RoomMode     int
	Humans       int
}

var layerBudgets = contextLayerBudgets{
	System:       6000,
	Memory:       1500,
	Skills:       3000,
	Documents:    2000,
	Tools:        8000,
	SkillCatalog: 2000,
	RoomMode:     1000,
	Humans:       500,
}

// estimateTokens memperkirakan jumlah token teks: kira-kira 4 rune
// per token untuk teks campuran Indonesia/Inggris/kode. Cukup untuk
// anggaran lapisan; bukan hitungan token persis per tokenizer.
func estimateTokens(s string) int {
	return (len([]rune(s)) + 3) / 4
}

// trimToTokenBudget memangkas s agar estimasi tokennya tidak melebihi
// maxTokens. Pemangkasan aman UTF-8 (per rune) dan diberi penanda
// jujur di ekor. Setiap pemangkasan dicatat ke log agar terlihat
// lapisan mana yang lewat anggaran.
func trimToTokenBudget(s string, maxTokens int, layer string) string {
	if maxTokens <= 0 || estimateTokens(s) <= maxTokens {
		return s
	}
	runes := []rune(s)
	keep := maxTokens * 4
	if keep > len(runes) {
		keep = len(runes)
	}
	slog.Warn("lapisan konteks dipangkas", "layer", layer, "estimatedTokens", estimateTokens(s), "budgetTokens", maxTokens)
	return string(runes[:keep]) + "\n[...lapisan " + layer + " dipangkas karena melebihi budget token...]"
}

// --- Item 1: reactive compact penuh saat overflow ---

// reactiveCompactKeepLast adalah jumlah pesan terakhir yang selalu
// dipertahankan utuh saat reactive compact; sisanya diringkas.
const reactiveCompactKeepLast = 10

// reactiveCompactInputCap membatasi karakter riwayat lama yang dikirim
// ke panggilan ringkasan, agar panggilan ringkasan itu sendiri tidak
// ikut overflow.
const reactiveCompactInputCap = 48000

const reactiveCompactPrompt = "Ringkas percakapan berikut menjadi ringkasan padat berbahasa Indonesia: keputusan yang sudah diambil, fakta penting, file yang sudah dibuat/diubah, hasil verifikasi, dan sisa tugas. Maksimal 1500 karakter. Jangan menambah hal yang tidak ada di percakapan."

// splitHistoryForCompact memisahkan riwayat menjadi pesan sistem
// (bila ada di awal), pesan lama yang akan diringkas, dan pesan
// terakhir yang dipertahankan utuh.
func splitHistoryForCompact(history []gatewayMessage) (system *gatewayMessage, old, recent []gatewayMessage) {
	start := 0
	if len(history) > 0 && history[0].Role == "system" {
		sys := history[0]
		system = &sys
		start = 1
	}
	rest := history[start:]
	if len(rest) <= reactiveCompactKeepLast {
		return system, nil, rest
	}
	return system, rest[:len(rest)-reactiveCompactKeepLast], rest[len(rest)-reactiveCompactKeepLast:]
}

// reactiveCompactSummaryPrefix adalah awalan pesan ringkasan hasil
// reactive compact; dipakai untuk mengenali pesan itu saat riwayat
// native dipadatkan kembali (Fix 5).
const reactiveCompactSummaryPrefix = "Ringkasan percakapan sebelumnya (hasil reactive compact karena konteks overflow):"

// buildReactiveCompactHistory menyusun riwayat hasil reactive compact:
// sistem + satu pesan ringkasan + pesan terakhir utuh.
func buildReactiveCompactHistory(history []gatewayMessage, summary string) []gatewayMessage {
	system, _, recent := splitHistoryForCompact(history)
	out := make([]gatewayMessage, 0, len(recent)+2)
	if system != nil {
		out = append(out, *system)
	}
	out = append(out, gatewayMessage{"user", reactiveCompactSummaryPrefix + "\n" + strings.TrimSpace(summary)})
	out = append(out, recent...)
	return out
}

// reactiveCompactHistory meringkas riwayat lama lewat satu panggilan
// model (summarize) dan mengembalikan riwayat yang lebih pendek.
// Bila ringkasan gagal atau kosong, fallback ke pemotongan
// trimHistoryForRetry — pemulihan tidak pernah lebih buruk dari
// perilaku lama. summarize menerima riwayat masukan ringkasan.
func reactiveCompactHistory(ctx context.Context, history []gatewayMessage, summarize func(ctx context.Context, input []gatewayMessage) (string, error)) []gatewayMessage {
	_, old, _ := splitHistoryForCompact(history)
	if len(old) == 0 || summarize == nil {
		return trimHistoryForRetry(history)
	}
	var b strings.Builder
	for _, m := range old {
		b.WriteString(m.Role)
		b.WriteString(": ")
		b.WriteString(m.Content)
		b.WriteString("\n")
		if b.Len() > reactiveCompactInputCap {
			break
		}
	}
	input := []gatewayMessage{
		{"system", reactiveCompactPrompt},
		{"user", truncateRunes(b.String(), reactiveCompactInputCap)},
	}
	summary, err := summarize(ctx, input)
	if err != nil || strings.TrimSpace(summary) == "" {
		if err != nil {
			slog.Warn("reactive compact gagal; fallback ke pemotongan riwayat", "error", err)
		}
		return trimHistoryForRetry(history)
	}
	slog.Info("reactive compact berhasil", "messages", len(old), "summaryChars", len([]rune(summary)))
	return buildReactiveCompactHistory(history, summary)
}

// --- Item 4: fase verifikasi terpisah yang wajib ---

// verificationPhaseMaxRounds membatasi putaran fase verifikasi
// terpisah sesudah loop utama (Book 1 bab 7): verifikasi adalah fase
// tersendiri, bukan harapan di prompt, tetapi tetap berbatas.
const verificationPhaseMaxRounds = 2

// verificationPhasePrompt adalah instruksi fase verifikasi terpisah:
// berbeda dari dorongan satu kali lama karena fase ini eksplisit,
// menyebut file yang diubah, dan mewajibkan hasil yang terlihat.
func verificationPhasePrompt(ts *turnState) string {
	files := "file yang kamu ubah"
	if ts != nil && len(ts.FilesChanged) > 0 {
		files = strings.Join(ts.FilesChanged, ", ")
	}
	return "FASE VERIFIKASI (wajib untuk tugas kode): kamu sudah menulis/mengubah " + files + " tetapi belum menjalankannya. Jalankan atau tes hasilnya SEKARANG dengan tool yang sesuai (run_code/run_tests/run_shell), perbaiki error yang muncul, dan laporkan keluaran nyatanya. Tugas kode tidak dianggap selesai sebelum hasil verifikasi terlihat."
}

// verificationFixPrompt dipakai bila verifikasi sudah jalan tetapi
// hasilnya belum OK: satu putaran perbaikan + verifikasi ulang.
const verificationFixPrompt = "Hasil verifikasi terakhir belum OK. Perbaiki errornya sekarang, jalankan verifikasi ulang sampai hasilnya OK, lalu laporkan keluaran nyatanya. Bila memang tidak bisa diperbaiki dalam balasan ini, nyatakan dengan jujur bagian yang gagal."

// verificationMissingNote adalah catatan jujur yang ditempel runtime
// bila fase verifikasi berakhir tanpa verifikasi yang jalan — balasan
// tidak boleh mengklaim selesai untuk kode yang belum terbukti.
const verificationMissingNote = "(Catatan verifikasi: kode di atas ditulis dalam balasan ini tetapi tidak dijalankan/dites, jadi belum terbukti jalan. Balas lagi untuk menjalankannya.)"

// appendVerificationNote menempelkan catatan jujur bila state
// menunjukkan kode ditulis tetapi tidak pernah diverifikasi.
func appendVerificationNote(text string, ts *turnState) string {
	if ts == nil || !ts.WroteCode || ts.Verified {
		return text
	}
	if strings.Contains(text, verificationMissingNote) {
		return text
	}
	return strings.TrimSpace(text + "\n\n" + verificationMissingNote)
}

// --- Item 3: propagasi abort induk -> subagent ---

// subagentCancelledNote adalah pesan error jujur untuk pekerjaan anak
// yang dibatalkan karena pekerjaan induknya dihentikan.
const subagentCancelledNote = "Dibatalkan karena pekerjaan induk dihentikan."

// cancelSubagentsOfLocked membatalkan semua pekerjaan subagent yang
// ruangnya adalah anak dari parentRoomID dan masih berjalan:
// konteksnya dibatalkan (context cancellation), pekerjaannya ditandai
// error dengan catatan jujur, dan pesan yang masih typing/waiting
// ditutup sebagai error. Mengembalikan jumlah pekerjaan yang
// dibatalkan. Harus dipanggil dengan a.mu terkunci.
func (a *App) cancelSubagentsOfLocked(parentRoomID string) int {
	if parentRoomID == "" {
		return 0
	}
	childRooms := map[string]bool{}
	for _, r := range a.data.Rooms {
		if r.SubagentOf == parentRoomID {
			childRooms[r.ID] = true
		}
	}
	if len(childRooms) == 0 {
		return 0
	}
	cancelled := 0
	for _, j := range a.data.Jobs {
		if !childRooms[j.RoomID] {
			continue
		}
		if j.Status == "completed" || j.Status == "error" {
			continue
		}
		if cancel, ok := a.running[j]; ok {
			cancel()
			delete(a.running, j)
		}
		j.Status = "error"
		if j.CompletedAt == "" {
			j.CompletedAt = now()
		}
		for i := range j.Steps {
			if j.Steps[i].Status != "completed" {
				j.Steps[i].Status = "error"
			}
		}
		for _, m := range a.data.Messages {
			if m.JobID == j.ID && (m.Status == "typing" || m.Status == "waiting") {
				m.Status = "error"
				m.StatusText = ""
				m.Error = appendError(m.Error, subagentCancelledNote)
			}
		}
		cancelled++
	}
	if cancelled > 0 {
		slog.Info("propagasi abort: pekerjaan subagent dibatalkan", "cancelled", cancelled, "room", parentRoomID)
	}
	return cancelled
}
