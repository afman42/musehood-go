package musehood

import (
	"regexp"
	"strings"

	tgbot "github.com/go-telegram/bot"
)

// Notifikasi Telegram (daftar fitur 1 Des 2026 nomor 5): pesan keluar ke
// chat pemilik saat kursi selesai menjawab, kursi error, dan permintaan
// persetujuan menunggu. Memakai token + chat yang sama dengan jembatan
// Telegram (fitur 43, depth2_integrations.go). Token tidak pernah tampil
// di state/cadangan: safeLocked dan backupJSONLocked mengosongkannya.

// telegramNotifyOn melaporkan apakah notifikasi Telegram boleh dikirim.
func telegramNotifyOn(cfg settings) bool {
	return cfg.TelegramEnabled != nil && *cfg.TelegramEnabled &&
		cfg.TelegramBotToken != "" && cfg.TelegramChatID != ""
}

// notifyTelegramText mengirim satu pesan Telegram bila notifikasi aktif
// (fire-and-forget lewat wg App agar Close menunggu kiriman selesai).
// Teksnya MarkdownV2 (lihat formatter di bawah); telegramSendFormatted
// mengirim ulang sebagai teks polos bila Telegram menolak formatnya.
func (a *App) notifyTelegramText(cfg settings, text string) {
	if !telegramNotifyOn(cfg) {
		return
	}
	token, chatID := cfg.TelegramBotToken, cfg.TelegramChatID
	a.wg.Go(func() { a.telegramSendFormatted(token, chatID, text) })
}

// notifyApprovalTelegram memberi tahu pemilik bahwa ada permintaan
// persetujuan yang menunggu keputusan. Dipanggil requestApproval sesudah
// permintaan terdaftar; membaca pengaturan di bawah a.mu.
func (a *App) notifyApprovalTelegram(s seat, kind, detail string) {
	a.mu.Lock()
	cfg := a.data.Settings
	a.mu.Unlock()
	a.notifyTelegramText(cfg, formatTelegramApproval(s.Name, kind, detail))
}

// seatDisplayName mengembalikan nama kursi untuk kode tertentu, atau
// kodenya sendiri bila kursi tidak ditemukan.
func seatDisplayName(d *data, code string) string {
	if s := d.findSeat(code); s != nil && s.Name != "" {
		return s.Name
	}
	return code
}

// escapeMarkdownV2 meng-escape semua karakter khusus MarkdownV2
// Telegram agar teks dinamis (nama kursi, ruang, isi pesan, detail
// error) tampil apa adanya, bukan ditafsirkan sebagai format.
// Memakai helper resmi library (18 karakter khusus + backslash).
func escapeMarkdownV2(s string) string {
	return tgbot.EscapeMarkdown(s)
}

// unescapeMarkdownV2 membuang backslash escape; dipakai kiriman
// cadangan teks polos bila Telegram menolak format MarkdownV2.
func unescapeMarkdownV2(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\\' && i+1 < len(runes) {
			i++
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

// truncateEscaped memotong teks yang sudah di-escape ke batas rune
// tanpa menyisakan backslash menggantung di ujung (Telegram menolak
// escape yang tidak lengkap).
func truncateEscaped(s string, max int) string {
	s = truncateRunes(s, max)
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	if n%2 == 1 {
		s = s[:len(s)-1]
	}
	return s
}

func formatTelegramCompleted(seatName, roomName, text string) string {
	head := "*" + escapeMarkdownV2(seatName) + " selesai menjawab"
	if roomName != "" {
		head += " di ruang " + escapeMarkdownV2(roomName)
	}
	head += "*"
	// Balasan kursi ditulis model dalam Markdown biasa: konversi ke
	// MarkdownV2 (tebal/miring/coret/kode/tautan/kutipan; judul jadi
	// baris tebal, daftar jadi • / nomor polos).
	return head + "\n\n" + truncateEscaped(markdownToTelegramV2(truncateRunes(text, 3000)), 3500)
}

func formatTelegramError(seatName, roomName, errText string) string {
	head := "*" + escapeMarkdownV2(seatName) + " gagal menjawab"
	if roomName != "" {
		head += " di ruang " + escapeMarkdownV2(roomName)
	}
	head += "*"
	return head + "\n\n" + truncateEscaped(escapeMarkdownV2(errText), 1000)
}

func formatTelegramApproval(seatName, kind, detail string) string {
	head := "*Persetujuan menunggu: " + escapeMarkdownV2(seatName)
	if kind != "" {
		head += " (" + escapeMarkdownV2(kind) + ")"
	}
	head += "*"
	return head + "\n\n" + truncateEscaped(escapeMarkdownV2(redactSecretPatterns(detail)), 800) +
		"\n\nBuka Musehood Go untuk menyetujui atau menolak\\."
}

// Pola nilai rahasia yang disensor dari teks keluar (notifikasi + log
// audit). Sengaja sempit: hanya bentuk yang jelas-jelas kredensial,
// agar argumen biasa tidak ikut terpotong.
var notifySecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(api[_-]?key|access[_-]?token|auth[_-]?token|password|passwd|secret|token)\s*[:=]\s*\S+`),
	regexp.MustCompile(`(?i)\bBearer\s+\S+`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{8,}`),
	regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{8,}`),
	regexp.MustCompile(`\bxox[bap]-[A-Za-z0-9-]{8,}`),
	regexp.MustCompile(`\bAKIA[A-Z0-9]{12,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}`),
	regexp.MustCompile(`\b\d{6,}:[A-Za-z0-9_-]{30,}\b`), // token bot Telegram
}

// redactSecretPatterns mengganti nilai yang cocok pola rahasia dengan ***.
func redactSecretPatterns(text string) string {
	for _, pattern := range notifySecretPatterns {
		text = pattern.ReplaceAllStringFunc(text, func(match string) string {
			if i := strings.IndexAny(match, ":="); i >= 0 && !strings.Contains(match[:i], " ") {
				return match[:i+1] + "***"
			}
			return "***"
		})
	}
	return text
}
