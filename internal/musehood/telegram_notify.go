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
// Teks melebihi batas 4096 karakter Telegram dipotong jadi beberapa
// pesan berurutan (judul hanya di pesan pertama).
func (a *App) notifyTelegramText(cfg settings, text string) {
	if !telegramNotifyOn(cfg) {
		return
	}
	a.logEvent(eventLogEntry{
		Kind: "telegram", OK: boolPtr(true),
		Summary: "notifikasi Telegram: " + truncateRunes(unescapeMarkdownV2(text), 200),
	})
	token, chatID := cfg.TelegramBotToken, cfg.TelegramChatID
	a.wg.Go(func() {
		for _, chunk := range splitTelegramText(text, 4000) {
			a.telegramSendFormatted(token, chatID, chunk)
		}
	})
}

// splitTelegramText memotong teks terformat menjadi potongan maksimal
// max rune di batas baris (baris tunggal yang lebih panjang dipotong
// paksa tanpa menyisakan backslash menggantung).
func splitTelegramText(text string, max int) []string {
	if len([]rune(text)) <= max {
		return []string{text}
	}
	var chunks []string
	var cur []string
	curLen := 0
	flush := func() {
		if len(cur) > 0 {
			chunks = append(chunks, strings.Join(cur, "\n"))
			cur = nil
			curLen = 0
		}
	}
	for _, line := range strings.Split(text, "\n") {
		lineLen := len([]rune(line))
		if lineLen > max {
			flush()
			runes := []rune(line)
			for len(runes) > max {
				part := string(runes[:max])
				// Jangan sisakan backslash menggantung di ujung potongan.
				n := 0
				for i := len(part) - 1; i >= 0 && part[i] == '\\'; i-- {
					n++
				}
				if n%2 == 1 {
					part = part[:len(part)-1]
				}
				chunks = append(chunks, part)
				runes = runes[max:]
			}
			if len(runes) > 0 {
				cur = []string{string(runes)}
				curLen = len(runes)
			}
			continue
		}
		add := lineLen
		if curLen > 0 {
			add++ // newline pemisah
		}
		if curLen+add > max {
			flush()
			add = lineLen
		}
		cur = append(cur, line)
		curLen += add
	}
	flush()
	return chunks
}

// notifyApprovalTelegram memberi tahu pemilik bahwa ada permintaan
// persetujuan yang menunggu keputusan, lengkap dengan tombol
// Setujui/Tolak. Dipanggil requestApproval sesudah permintaan
// terdaftar; membaca pengaturan di bawah a.mu.
func (a *App) notifyApprovalTelegram(s seat, approvalID, kind, detail string) {
	a.mu.Lock()
	cfg := a.data.Settings
	muted := a.telegramMutedLocked("approval")
	a.mu.Unlock()
	if !telegramNotifyOn(cfg) || muted {
		return
	}
	text := formatTelegramApproval(s.Name, kind, detail)
	token, chatID := cfg.TelegramBotToken, cfg.TelegramChatID
	a.wg.Go(func() {
		if a.telegramPostMarkup(token, chatID, text, "MarkdownV2", telegramApprovalMarkup(approvalID)) {
			return
		}
		a.telegramPostMarkup(token, chatID, unescapeMarkdownV2(text), "", telegramApprovalMarkup(approvalID))
	})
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
	// baris tebal, daftar jadi • / nomor polos). Panjang berlebih
	// dipotong jadi beberapa pesan oleh notifyTelegramText.
	return head + "\n\n" + markdownToTelegramV2(text)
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
		"\n\nKetuk Setujui atau Tolak di bawah, atau buka Musehood Go\\."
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
