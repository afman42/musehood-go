package musehood

import (
	"encoding/json"
	"strings"
)

// Mekanisme dari "Harness Engineering: A Design Guide to Claude Code"
// (wquguru/harness-books, Book 1) yang diterjemahkan ke Musehood Go.
// Peta lengkap prinsip -> implementasi ada di docs/harness-book1.md.
//
// Bab 6 (error & recovery): prompt-too-long adalah cuaca biasa, bukan
// pengecualian. Bila provider menolak karena konteks terlalu panjang,
// potong riwayat (sistem + pesan terakhir) dan coba sekali lagi —
// pemulihan reaktif dengan penjaga anti-loop (maksimal satu percobaan).
// Bab 5 (tata kelola konteks): budget konteks dipasang SEBELUM kirim,
// bukan sesudah overflow; pesan tertua dibuang lebih dulu, sistem dan
// pesan terakhir selalu dipertahankan.
// Bab 7 (verifikasi independen): runtime, bukan prompt, yang menegakkan
// verifikasi — bila kursi menulis file tetapi tidak menjalankan apa pun,
// satu dorongan verifikasi diberikan sebelum balasan ditutup.

// contextBudgetChars adalah batas total karakter riwayat yang dikirim ke
// provider dalam satu panggilan (kira-kira 25 ribu token; konservatif
// agar muat di jendela konteks model kecil sekalipun).
const contextBudgetChars = 100_000

// contextTooLongPatterns adalah frasa error provider yang menandakan
// konteks/prompt terlalu panjang (OpenAI, Anthropic, dan gateway umum).
var contextTooLongPatterns = []string{
	"context length",
	"context_length_exceeded",
	"maximum context",
	"max context",
	"prompt is too long",
	"prompt too long",
	"input length",
	"too many tokens",
	"reduce the length",
	"exceeds the maximum",
	"request too large",
	"payload too large",
}

// isContextTooLongError melaporkan apakah error gateway adalah penolakan
// karena konteks terlalu panjang (bisa dipulihkan dengan memotong
// riwayat), bukan kegagalan lain.
func isContextTooLongError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, p := range contextTooLongPatterns {
		if strings.Contains(msg, p) {
			return true
		}
	}
	return false
}

// trimHistoryForRetry memotong riwayat untuk percobaan ulang sesudah
// error konteks-terlalu-panjang: pesan sistem (bila ada di awal) dan
// 8 pesan terakhir dipertahankan, sisanya dibuang.
func trimHistoryForRetry(history []gatewayMessage) []gatewayMessage {
	const keepLast = 8
	if len(history) <= keepLast+1 {
		return history
	}
	out := make([]gatewayMessage, 0, keepLast+1)
	start := 0
	if history[0].Role == "system" {
		out = append(out, history[0])
		start = 1
	}
	if len(history)-start > keepLast {
		start = len(history) - keepLast
	}
	out = append(out, history[start:]...)
	return out
}

// applyContextBudget menegakkan budget karakter pada riwayat sebelum
// dikirim: pesan non-sistem tertua dibuang satu per satu sampai total
// di bawah batas. Pesan sistem dan 10 pesan terakhir tidak pernah
// dibuang, jadi makna kerja terbaru selalu utuh.
func applyContextBudget(history []gatewayMessage, maxChars int) []gatewayMessage {
	if maxChars <= 0 {
		maxChars = contextBudgetChars
	}
	total := 0
	for _, m := range history {
		total += len(m.Content)
	}
	if total <= maxChars {
		return history
	}
	const keepLast = 10
	out := make([]gatewayMessage, 0, len(history))
	for i, m := range history {
		// Pesan sistem di awal dan keepLast pesan terakhir selalu lolos.
		if (i == 0 && m.Role == "system") || i >= len(history)-keepLast {
			out = append(out, m)
			continue
		}
		if total <= maxChars {
			out = append(out, m)
			continue
		}
		total -= len(m.Content)
	}
	return out
}

// writeTools adalah tool yang mengubah file/kode; verifyTools adalah
// tool yang menjalankan atau menguji hasil. Dipakai gerbang verifikasi.
var writeTools = map[string]bool{
	"write_file": true, "edit_file": true, "append_file": true,
	"apply_patch": true, "edit_many": true,
}

var verifyTools = map[string]bool{
	"run_code": true, "execute": true, "eval": true,
	"run_tests": true, "run_build": true, "run_shell": true,
	"run_lint": true,
}

// codeExtensions adalah ekstensi file yang dianggap kode untuk gerbang
// verifikasi. Menulis catatan teks (.txt/.md) tidak butuh verifikasi
// eksekusi; menulis kode butuh.
var codeExtensions = []string{
	".py", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".go",
	".sh", ".bash", ".rb", ".php", ".java", ".c", ".h", ".cpp",
	".cc", ".rs", ".sql", ".html", ".css", ".svelte", ".vue",
}

// looksLikeCodeWrite melaporkan apakah panggilan tool tulis menyasar
// file kode (dari argumen JSON "path" atau baris pertama protokol teks;
// untuk apply_patch, dari baris "+++ " pada patch).
func looksLikeCodeWrite(name, arg string) bool {
	if !writeTools[name] {
		return false
	}
	if name == "apply_patch" {
		for _, line := range strings.Split(arg, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "+++ ") {
				p := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
				p = strings.TrimPrefix(p, "b/")
				for _, ext := range codeExtensions {
					if strings.HasSuffix(strings.ToLower(p), ext) {
						return true
					}
				}
			}
		}
		return false
	}
	path := ""
	var obj map[string]any
	if json.Unmarshal([]byte(arg), &obj) == nil {
		for _, k := range []string{"path", "file", "filename", "name"} {
			if v, ok := obj[k].(string); ok && v != "" {
				path = v
				break
			}
		}
	}
	if path == "" {
		first, _, _ := strings.Cut(arg, "\n")
		path = strings.TrimSpace(first)
	}
	lower := strings.ToLower(path)
	for _, ext := range codeExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// needsVerificationNudge melaporkan apakah balasan menulis file kode
// (wroteCode) tetapi tidak pernah menjalankan atau menguji hasilnya —
// keadaan yang menurut Book 1 bab 7 tidak boleh ditutup sebagai
// "selesai" hanya karena model merasa selesai.
func needsVerificationNudge(used []string, wroteCode bool) bool {
	if !wroteCode {
		return false
	}
	for _, name := range used {
		if verifyTools[name] {
			return false
		}
	}
	return true
}

// verificationNudgePrompt adalah dorongan verifikasi satu kali dari
// runtime (bukan dari prompt sistem) sesudah kursi menulis file tanpa
// menjalankannya.
const verificationNudgePrompt = "Kamu sudah menulis/mengubah file dalam balasan ini, tetapi belum menjalankan atau menguji hasilnya. Verifikasi SEKARANG: jalankan kode atau tesnya dengan tool yang sesuai (run_code/run_tests/run_shell), perbaiki error yang muncul, lalu laporkan hasil verifikasinya. Jangan menutup tugas sebelum hasilnya terbukti jalan."
