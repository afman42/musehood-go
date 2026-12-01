package musehood

import (
	"regexp"
	"strings"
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
func (a *App) notifyTelegramText(cfg settings, text string) {
	if !telegramNotifyOn(cfg) {
		return
	}
	token, chatID := cfg.TelegramBotToken, cfg.TelegramChatID
	a.wg.Go(func() { a.telegramSend(token, chatID, text) })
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

func formatTelegramCompleted(seatName, roomName, text string) string {
	head := seatName + " selesai menjawab"
	if roomName != "" {
		head += " di ruang " + roomName
	}
	return head + ":\n\n" + truncateRunes(text, 3500)
}

func formatTelegramError(seatName, roomName, errText string) string {
	head := seatName + " gagal menjawab"
	if roomName != "" {
		head += " di ruang " + roomName
	}
	return head + ":\n\n" + truncateRunes(errText, 1000)
}

func formatTelegramApproval(seatName, kind, detail string) string {
	head := "Persetujuan menunggu: " + seatName
	if kind != "" {
		head += " (" + kind + ")"
	}
	return head + "\n\n" + truncateRunes(redactSecretPatterns(detail), 800) +
		"\n\nBuka Musehood Go untuk menyetujui atau menolak."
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
