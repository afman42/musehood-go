package musehood

// Integrasi keluar (grup F): webhook pesan selesai (41), API eksternal
// ber-token (42), jembatan Telegram (43), dan auto-update dari rilis
// GitHub (45).

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// notifyCompletedLocked dipanggil saat pesan kursi selesai dengan teks
// (fitur 41 & 43). Pemanggil wajib memegang a.mu.
func (a *App) notifyCompletedLocked(m *message) {
	if m.Status != "completed" || m.Text == "" || m.AuthorType != "seat" {
		return
	}
	cfg := a.data.Settings
	roomName := ""
	if r := a.data.findRoom(m.RoomID); r != nil {
		roomName = r.Name
	}
	if cfg.WebhookEnabled != nil && *cfg.WebhookEnabled && cfg.WebhookURL != "" {
		payload := map[string]any{
			"event": "message.completed",
			"room":  roomName,
			"seat":  m.Seat,
			"text":  m.Text,
			"time":  now(),
		}
		url := cfg.WebhookURL
		a.wg.Go(func() { a.fireWebhook(url, payload) })
	}
	if !a.telegramMutedLocked("done") {
		a.notifyTelegramText(cfg, formatTelegramCompleted(seatDisplayName(&a.data, m.Seat), roomName, m.Text))
	}
}

// fireWebhook mengirim payload webhook (fire-and-forget, timeout 10 dtk);
// kegagalan hanya dicatat ke log server (fitur 41).
func (a *App) fireWebhook(url string, payload map[string]any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		slog.Error("webhook gagal dibuat", "error", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		slog.Error("webhook gagal", "url", url, "error", err)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("webhook dijawab status non-2xx", "url", url, "status", resp.StatusCode)
	}
}

// --- API eksternal ber-token (fitur 42) ---

// regenerateExternalTokenLocked membuat token API eksternal baru.
// Pemanggil wajib memegang a.mu.
func (a *App) regenerateExternalTokenLocked() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	previous := a.data.Settings.APIToken
	a.data.Settings.APIToken = token
	if err := a.saveLocked(); err != nil {
		a.data.Settings.APIToken = previous
		return "", err
	}
	return token, nil
}

// externalMessage menerima pesan dari API eksternal dengan header
// Authorization: Bearer <token> (fitur 42). Endpoint ini bebas gerbang
// PIN cookie; token adalah kredensialnya.
func (a *App) externalMessage(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	var body struct {
		Text string `json:"text"`
	}
	if err := readObject(w, r, &body); err != nil {
		return 0, nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	stored := a.data.Settings.APIToken
	given := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if stored == "" || given == "" || subtle.ConstantTimeCompare([]byte(given), []byte(stored)) != 1 {
		return 0, nil, problem(401, "Token API eksternal tidak valid.")
	}
	j, err := a.submitLocked(body.Text, "", "", nil, a.data.ActiveRoomID, false)
	if err != nil {
		return 0, nil, err
	}
	return 202, mustJSON(map[string]any{"jobId": j.ID}), nil
}

// --- Jembatan Telegram (fitur 43) ---
//
// Memakai library github.com/go-telegram/bot (zero-dependencies,
// mengikuti dokumentasi resmi Telegram Bot API): SendMessage dengan
// parse_mode MarkdownV2 untuk jalur kirim, dan long-polling getUpdates
// (bot.Start) untuk jalur terima. Offset update tetap disimpan di
// data.json sebagai penjaga dedup karena pengiriman library bersifat
// at-least-once.

// telegramBaseURL dan telegramPollTimeout adalah atomics karena tes
// mengarahkannya ke server lokal sementara goroutine jembatan masih
// membacanya; var biasa menimbulkan data race pada -race.
var (
	telegramBaseURL     atomic.Value // string
	telegramPollTimeout atomic.Int64 // detik
)

func init() {
	telegramBaseURL.Store("https://api.telegram.org")
	telegramPollTimeout.Store(30)
}

// telegramBase mengembalikan base URL Bot API yang berlaku.
func telegramBase() string {
	if v := telegramBaseURL.Load(); v != nil {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return "https://api.telegram.org"
}

// telegramBot membuat klien library dengan server URL + HTTP client
// App (transport proxy yang sama) dan handler update jembatan.
func (a *App) telegramBot(token string) (*tgbot.Bot, error) {
	return tgbot.New(token,
		tgbot.WithServerURL(telegramBase()),
		tgbot.WithSkipGetMe(),
		tgbot.WithHTTPClient(time.Duration(telegramPollTimeout.Load())*time.Second, a.client),
		tgbot.WithErrorsHandler(func(err error) {
			slog.Error("telegram gagal", "error", telegramErrText(err))
		}),
		tgbot.WithDefaultHandler(a.telegramUpdateHandler),
		// Handler sinkron agar update diproses berurutan: penjaga dedup
		// offset di telegramUpdateHandler mengandalkan urutan itu.
		tgbot.WithNotAsyncHandlers(),
		// Jembatan meneruskan pesan teks dan ketukan tombol inline.
		tgbot.WithAllowedUpdates(tgbot.AllowedUpdates{"message", "callback_query"}),
	)
}

// telegramErrText merangkum error library tanpa membocorkan token:
// error transport membawa URL lengkap (termasuk token) di url.Error,
// jadi hanya error dalamnya yang dicatat.
func telegramErrText(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// telegramLoop menjalankan long-polling library selama jembatan aktif.
// Bot dibuat ulang bila token/chat/enabled berubah; berhenti saat
// konteks App dibatalkan (Close).
func (a *App) telegramLoop() {
	var cancel context.CancelFunc
	running := ""
	for {
		select {
		case <-a.ctx.Done():
			if cancel != nil {
				cancel()
			}
			return
		default:
		}
		a.mu.Lock()
		cfg := a.data.Settings
		a.mu.Unlock()
		key := ""
		if cfg.TelegramEnabled != nil && *cfg.TelegramEnabled && cfg.TelegramBotToken != "" && cfg.TelegramChatID != "" {
			key = cfg.TelegramBotToken + "|" + cfg.TelegramChatID
		}
		if key != running {
			if cancel != nil {
				cancel()
				cancel = nil
			}
			running = key
			if key != "" {
				if b, err := a.telegramBot(cfg.TelegramBotToken); err == nil {
					var ctx context.Context
					ctx, cancel = context.WithCancel(a.ctx)
					go b.Start(ctx)
				} else {
					slog.Error("telegram: bot gagal dibuat", "error", telegramErrText(err))
					running = "" // coba lagi pada putaran berikut
				}
			}
		}
		select {
		case <-a.ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// telegramUpdateHandler meneruskan update dari chat terdaftar:
// pesan teks menjadi pekerjaan kursi (atau perintah menu), ketukan
// tombol inline menjadi navigasi menu. Update yang sudah pernah
// diproses (ID di bawah offset tersimpan) diabaikan; chat lain selalu
// diabaikan. Kiriman menu dijalankan sesudah a.mu dilepas agar
// panggilan jaringan tidak menahan kunci.
func (a *App) telegramUpdateHandler(ctx context.Context, b *tgbot.Bot, update *models.Update) {
	a.mu.Lock()
	if update.ID < a.data.TelegramOffset {
		a.mu.Unlock()
		return
	}
	a.data.TelegramOffset = update.ID + 1
	var send func()
	switch {
	case update.CallbackQuery != nil:
		send = a.telegramCallbackLocked(update.CallbackQuery)
	case update.Message != nil && (len(update.Message.Photo) > 0 || update.Message.Document != nil ||
		update.Message.Voice != nil || update.Message.Audio != nil || update.Message.Video != nil ||
		update.Message.Animation != nil || update.Message.Sticker != nil):
		if plan, reject := a.telegramAttachmentPlanLocked(update.Message); plan != nil {
			send = func() { a.telegramRunAttachment(plan) }
		} else {
			send = reject
		}
	case update.Message != nil && update.Message.Text != "":
		send = a.telegramMessageLocked(update.Message)
	}
	if err := a.saveLocked(); err != nil {
		slog.Error("telegram: gagal menyimpan offset; periksa penyimpanan lokal")
	}
	a.mu.Unlock()
	if send != nil {
		send()
	}
}

func (a *App) telegramSend(token, chatID, text string) {
	a.telegramPost(token, chatID, text, "")
}

// telegramSendFormatted mengirim pesan dengan parse_mode MarkdownV2.
// Bila Telegram menolak formatnya (entitas tidak valid), pesan dikirim
// ulang sebagai teks polos agar notifikasi tetap sampai.
func (a *App) telegramSendFormatted(token, chatID, text string) {
	if a.telegramPost(token, chatID, text, "MarkdownV2") {
		return
	}
	a.telegramPost(token, chatID, unescapeMarkdownV2(text), "")
}

// telegramPost mengirim satu sendMessage lewat library; true bila
// Telegram menjawab ok. Penolakan dicatat dengan deskripsinya (tanpa
// token) agar kegagalan kirim terlihat di log, bukan hilang diam-diam.
func (a *App) telegramPost(token, chatID, text, parseMode string) bool {
	return a.telegramPostMarkup(token, chatID, text, parseMode, nil)
}

// telegramPostMarkup adalah telegramPost dengan reply markup opsional
// (keyboard inline / reply untuk menu Telegram).
func (a *App) telegramPostMarkup(token, chatID, text, parseMode string, markup models.ReplyMarkup) bool {
	b, err := a.telegramBot(token)
	if err != nil {
		slog.Error("telegram: bot gagal dibuat", "error", telegramErrText(err))
		return false
	}
	params := &tgbot.SendMessageParams{ChatID: chatID, Text: text, ReplyMarkup: markup}
	if parseMode != "" {
		params.ParseMode = models.ParseMode(parseMode)
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	if _, err := b.SendMessage(ctx, params); err != nil {
		slog.Error("telegram sendMessage ditolak", "error", telegramErrText(err))
		return false
	}
	return true
}

// --- Auto-update (fitur 45) ---

var (
	githubAPIBase  = "https://api.github.com"
	executablePath = os.Executable
	restartProcess = defaultRestartProcess
)

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func updateAssetName() string {
	name := "musehood-go-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func (a *App) fetchLatestRelease(ctx context.Context) (*githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+"/repos/afman42/musehood-go/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "musehood-go")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub API mengembalikan status %d", resp.StatusCode)
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return nil, err
	}
	return &release, nil
}

// versionNewer melaporkan apakah latest lebih baru dari current.
// Perbandingan numerik per bagian ("v10.0.0" > "v9.9.9"); versi yang
// tidak bisa diuraikan dianggap bukan update agar tidak menawarkan
// penurunan versi. Build "dev" selalu boleh update.
func versionNewer(latest, current string) bool {
	if current == "dev" || current == "" {
		return true
	}
	parse := func(v string) ([]int, bool) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		parts := strings.Split(v, ".")
		nums := make([]int, len(parts))
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return nil, false
			}
			nums[i] = n
		}
		return nums, len(nums) > 0
	}
	l, okL := parse(latest)
	c, okC := parse(current)
	if !okL || !okC {
		return false
	}
	for i := 0; i < len(l) || i < len(c); i++ {
		var lv, cv int
		if i < len(l) {
			lv = l[i]
		}
		if i < len(c) {
			cv = c[i]
		}
		if lv != cv {
			return lv > cv
		}
	}
	return false
}

// updateCheck membandingkan versi saat ini dengan rilis terbaru.
func (a *App) updateCheck(ctx context.Context) (map[string]any, error) {
	release, err := a.fetchLatestRelease(ctx)
	if err != nil {
		return nil, err
	}
	current := a.version
	if current == "" {
		current = "dev"
	}
	available := versionNewer(release.TagName, current)
	assetName := updateAssetName()
	downloadURL := ""
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}
	return map[string]any{
		"current":         current,
		"latest":          release.TagName,
		"updateAvailable": available,
		"assetName":       assetName,
		"downloadUrl":     downloadURL,
	}, nil
}

// updateApply mengunduh aset rilis terbaru, mengganti binary (rename
// atomik dengan cadangan .bak), lalu me-restart proses.
func (a *App) updateApply(ctx context.Context) (map[string]any, error) {
	release, err := a.fetchLatestRelease(ctx)
	if err != nil {
		return nil, err
	}
	assetName := updateAssetName()
	downloadURL := ""
	var assetSize int64
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			downloadURL = asset.BrowserDownloadURL
			assetSize = asset.Size
			break
		}
	}
	if downloadURL == "" {
		return nil, problem(404, "Aset "+assetName+" tidak ditemukan pada rilis terbaru.")
	}
	exe, err := executablePath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, "musehood-go-update-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		tmp.Close()
		return nil, err
	}
	req.Header.Set("User-Agent", "musehood-go")
	// Unduhan binary belasan MB: pakai klien tanpa Timeout total
	// agar koneksi lambat tidak gagal di 60 detik.
	resp, err := a.gwClient().Do(req)
	if err != nil {
		tmp.Close()
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		tmp.Close()
		return nil, fmt.Errorf("unduhan update mengembalikan status %d", resp.StatusCode)
	}
	const maxUpdateBytes = 512 << 20
	written, err := io.Copy(tmp, io.LimitReader(resp.Body, maxUpdateBytes+1))
	if err != nil {
		tmp.Close()
		return nil, err
	}
	if written > maxUpdateBytes {
		tmp.Close()
		return nil, problem(502, "Unduhan update terlalu besar.")
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if written == 0 {
		return nil, problem(502, "Unduhan update kosong.")
	}
	// Ukuran aset dari API GitHub adalah janji integritas unduhan:
	// berkas terpotong atau tertukar tidak boleh mengganti binary.
	if assetSize > 0 && written != assetSize {
		return nil, problem(502, "Ukuran unduhan update tidak sama dengan ukuran aset rilis; binary lama dipertahankan.")
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return nil, err
	}
	backup := exe + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(exe, backup); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpName, exe); err != nil {
		_ = os.Rename(backup, exe)
		return nil, err
	}
	if err := restartProcess(exe); err != nil {
		// Kembalikan binary lama: aplikasi tidak boleh tertinggal
		// dengan binary baru yang belum terbukti bisa jalan.
		if rerr := os.Rename(backup, exe); rerr != nil {
			return nil, fmt.Errorf("restart update gagal (%v) dan binary lama gagal dikembalikan: %w", err, rerr)
		}
		return nil, err
	}
	return map[string]any{"ok": true, "version": release.TagName}, nil
}
