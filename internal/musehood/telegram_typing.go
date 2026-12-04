package musehood

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Indikator progress Telegram: saat pesan masuk dari Telegram memulai
// pekerjaan kursi, bot mengirim sendChatAction "typing" agar pemilik
// melihat bot sedang bekerja, sama seperti animasi "sedang bekerja"
// di chat web. Indikator Telegram kedaluwarsa ±5 detik, jadi kiriman
// diulang tiap telegramTypingInterval selama pekerjaan belum selesai.

// telegramTypingInterval adalah atomic (nanodetik) karena tes
// memperkecilnya sementara goroutine typing masih membacanya.
var telegramTypingInterval atomic.Int64

func init() {
	telegramTypingInterval.Store(int64(4 * time.Second))
}

func typingInterval() time.Duration {
	return time.Duration(telegramTypingInterval.Load())
}

// telegramSendTyping mengirim satu sendChatAction typing lewat library.
// Kegagalan hanya dicatat ke log (tanpa token) dan tidak menghentikan
// loop: indikator berikutnya dicoba lagi pada putaran berikut.
func (a *App) telegramSendTyping(token, chatID string) {
	b, err := a.telegramBot(token)
	if err != nil {
		slog.Error("telegram typing: bot gagal dibuat", "error", telegramErrText(err))
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	if _, err := b.SendChatAction(ctx, &tgbot.SendChatActionParams{
		ChatID: chatID,
		Action: models.ChatActionTyping,
	}); err != nil {
		slog.Error("telegram typing ditolak", "error", telegramErrText(err))
	}
}

// startTelegramTyping menjalankan loop indikator typing untuk satu
// pekerjaan yang berasal dari Telegram. Loop berhenti bila pekerjaan
// selesai/error, pekerjaan tidak ditemukan lagi, notifikasi Telegram
// dimatikan, atau App ditutup. Dipanggil telegramUpdateHandler sesudah
// submitLocked berhasil; aman dipanggil sambil memegang a.mu karena
// loop berjalan di goroutine sendiri.
func (a *App) startTelegramTyping(jobID string) {
	a.wg.Go(func() {
		for {
			a.mu.Lock()
			cfg := a.data.Settings
			status := ""
			for _, j := range a.data.Jobs {
				if j.ID == jobID {
					status = j.Status
					break
				}
			}
			a.mu.Unlock()
			if status == "" || status == "completed" || status == "error" || !telegramNotifyOn(cfg) {
				return
			}
			a.telegramSendTyping(cfg.TelegramBotToken, cfg.TelegramChatID)
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(typingInterval()):
			}
		}
	})
}
