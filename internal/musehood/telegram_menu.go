package musehood

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Menu tombol inline Telegram: /start dan tombol Menu membuka menu
// utama (Pilih Kursi, Status, Ganti Ruang, Bantuan). Pilihan kursi dan
// ruang tersimpan per chat (data.json) dan dipakai pesan berikutnya:
// pesan biasa diarahkan ke kursi pilihan lewat mention @Kode, sama
// seperti penargetan kursi dari chat web. Hanya chat terdaftar yang
// diproses; tiap ketukan dijawab answerCallbackQuery.

const (
	tgMenu       = "tg:menu"
	tgSeatList   = "tg:seat"
	tgSeatDef    = "tg:seat:default"
	tgSeatPrefix = "tg:seat:"
	tgStatus     = "tg:status"
	tgRoomList   = "tg:room"
	tgRoomPrefix = "tg:room:"
	tgHelp       = "tg:help"
)

// telegramChatPrefs adalah pilihan menu per chat Telegram: kode kursi
// (kosong = routing bawaan), ID ruang (kosong = ruang aktif), dan
// mode senyap per jenis notifikasi.
type telegramChatPrefs struct {
	Seat         string `json:"seat,omitempty"`
	RoomID       string `json:"roomId,omitempty"`
	MuteDone     bool   `json:"muteDone,omitempty"`
	MuteError    bool   `json:"muteError,omitempty"`
	MuteApproval bool   `json:"muteApproval,omitempty"`
}

// telegramChatRoomLocked mengembalikan ruang pilihan chat, atau ruang
// aktif bila belum dipilih / ruang pilihan sudah dihapus.
func (a *App) telegramChatRoomLocked(chatID string) *room {
	if id := a.data.TelegramPrefsByChat[chatID].RoomID; id != "" {
		if r := a.data.findRoom(id); r != nil {
			return r
		}
	}
	return a.data.activeRoom()
}

func (a *App) setTelegramSeatLocked(chatID, code string) {
	prefs := a.data.TelegramPrefsByChat[chatID]
	prefs.Seat = code
	a.setTelegramPrefsLocked(chatID, prefs)
}

func (a *App) setTelegramRoomLocked(chatID, roomID string) {
	prefs := a.data.TelegramPrefsByChat[chatID]
	prefs.RoomID = roomID
	a.setTelegramPrefsLocked(chatID, prefs)
}

func (a *App) setTelegramPrefsLocked(chatID string, prefs telegramChatPrefs) {
	if a.data.TelegramPrefsByChat == nil {
		a.data.TelegramPrefsByChat = map[string]telegramChatPrefs{}
	}
	if prefs.Seat == "" && prefs.RoomID == "" && !prefs.MuteDone && !prefs.MuteError && !prefs.MuteApproval {
		delete(a.data.TelegramPrefsByChat, chatID)
		return
	}
	a.data.TelegramPrefsByChat[chatID] = prefs
}

// telegramChosenSeatNameLocked adalah nama kursi pilihan chat untuk
// ditampilkan, atau "bawaan" bila belum dipilih.
func (a *App) telegramChosenSeatNameLocked(chatID string) string {
	if code := a.data.TelegramPrefsByChat[chatID].Seat; code != "" {
		return seatDisplayName(&a.data, code)
	}
	return "bawaan"
}

func telegramBackMenu() models.ReplyMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{{Text: "⬅ Menu", CallbackData: tgMenu}},
	}}
}

// telegramMenuReplyKeyboard adalah tombol Menu persisten di bawah
// kolom ketik chat Telegram.
func telegramMenuReplyKeyboard() models.ReplyMarkup {
	return &models.ReplyKeyboardMarkup{
		Keyboard:       [][]models.KeyboardButton{{{Text: "Menu"}}},
		ResizeKeyboard: true,
		IsPersistent:   true,
	}
}

func (a *App) telegramMainMenuLocked(chatID string) (string, models.ReplyMarkup) {
	roomName := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		roomName = r.Name
	}
	text := "*Menu Musehood Go*\nKursi: " + escapeMarkdownV2(a.telegramChosenSeatNameLocked(chatID)) +
		"\nRuang: " + escapeMarkdownV2(roomName)
	markup := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{{Text: "Pilih Kursi", CallbackData: tgSeatList}, {Text: "Status", CallbackData: tgStatus}},
		{{Text: "Percakapan Baru", CallbackData: tgNew}, {Text: "Riwayat", CallbackData: tgHist}},
		{{Text: "Ganti Ruang", CallbackData: tgRoomList}, {Text: "Jadwal", CallbackData: tgSched}},
		{{Text: "Biaya", CallbackData: tgCost}, {Text: "Skill", CallbackData: tgSkill}},
		{{Text: "Git", CallbackData: tgGit}, {Text: "Mode Senyap", CallbackData: tgMute}},
		{{Text: "Bantuan", CallbackData: tgHelp}},
	}}
	return text, markup
}

func (a *App) telegramSeatMenuLocked(chatID string) (string, models.ReplyMarkup) {
	chosen := a.data.TelegramPrefsByChat[chatID].Seat
	room := a.telegramChatRoomLocked(chatID)
	var rows [][]models.InlineKeyboardButton
	var row []models.InlineKeyboardButton
	for _, code := range a.data.roomSeatCodes(room) {
		s := a.data.findSeat(code)
		if s == nil {
			continue
		}
		label := s.Name
		if code == chosen {
			label += " ✓"
		}
		row = append(row, models.InlineKeyboardButton{Text: label, CallbackData: tgSeatPrefix + code})
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	rows = append(rows, []models.InlineKeyboardButton{
		{Text: "Bawaan", CallbackData: tgSeatDef},
		{Text: "⬅ Menu", CallbackData: tgMenu},
	})
	text := "*Pilih Kursi*\n" + escapeMarkdownV2("Kursi untuk pesan berikutnya. Ketuk untuk memilih.")
	return text, &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (a *App) telegramRoomMenuLocked(chatID string) (string, models.ReplyMarkup) {
	current := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		current = r.ID
	}
	var rows [][]models.InlineKeyboardButton
	for _, r := range a.data.Rooms {
		label := r.Name
		if r.ID == current {
			label += " ✓"
		}
		rows = append(rows, []models.InlineKeyboardButton{
			{Text: label, CallbackData: tgRoomPrefix + r.ID},
		})
	}
	rows = append(rows, []models.InlineKeyboardButton{
		{Text: "⬅ Menu", CallbackData: tgMenu},
	})
	text := "*Ganti Ruang*\n" + escapeMarkdownV2("Ruang untuk pesan berikutnya. Ketuk untuk memilih.")
	return text, &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func telegramProviderLabel(provider string) string {
	switch provider {
	case "muse":
		return "antrean Muse"
	case "gateway":
		return "gateway"
	}
	return provider
}

func (a *App) telegramStatusMenuLocked(chatID string) (string, models.ReplyMarkup) {
	var b strings.Builder
	b.WriteString("*Status Musehood Go*\n")
	b.WriteString("Kursi terpilih: " + escapeMarkdownV2(a.telegramChosenSeatNameLocked(chatID)) + "\n")
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		b.WriteString("Ruang: " + escapeMarkdownV2(r.Name) + "\n")
	}
	b.WriteString("\n*Kursi*\n")
	chosen := a.data.TelegramPrefsByChat[chatID].Seat
	for _, s := range a.data.Seats {
		line := "• " + escapeMarkdownV2(s.Name) + " — " + escapeMarkdownV2(telegramProviderLabel(s.Provider))
		if s.Model != nil && *s.Model != "" {
			line += " · " + escapeMarkdownV2(*s.Model)
		}
		if s.Code == chosen {
			line += " ✓"
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n*Pekerjaan berjalan*\n")
	running := 0
	var stopRows [][]models.InlineKeyboardButton
	for _, j := range a.data.Jobs {
		if j.Status != "processing" && j.Status != "waiting" {
			continue
		}
		running++
		if running > 5 {
			continue
		}
		who := ""
		if j.Index >= 0 && j.Index < len(j.Steps) {
			who = seatDisplayName(&a.data, j.Steps[j.Index].Seat)
		}
		b.WriteString("• " + escapeMarkdownV2(truncateRunes(j.Prompt, 50)) + " — " + escapeMarkdownV2(who) + "\n")
		if len(stopRows) < 3 {
			stopRows = append(stopRows, []models.InlineKeyboardButton{
				{Text: "⏹ Hentikan: " + truncateRunes(j.Prompt, 25), CallbackData: tgStopPfx + j.ID},
			})
		}
	}
	if running == 0 {
		b.WriteString(escapeMarkdownV2("Tidak ada.") + "\n")
	}
	if pending := a.pendingApprovals(); len(pending) > 0 {
		b.WriteString("\n*Persetujuan menunggu*\n")
		for i, p := range pending {
			if i >= 2 {
				break
			}
			b.WriteString("• " + escapeMarkdownV2(p.SeatName+" ("+p.Kind+")") + "\n")
			stopRows = append(stopRows, []models.InlineKeyboardButton{
				{Text: "✅ Setujui", CallbackData: tgApvPfx + p.ID},
				{Text: "❌ Tolak", CallbackData: tgRejPfx + p.ID},
			})
		}
	}
	stopRows = append(stopRows, []models.InlineKeyboardButton{
		{Text: "↻ Perbarui", CallbackData: tgStatus}, {Text: "⬅ Menu", CallbackData: tgMenu},
	})
	markup := &models.InlineKeyboardMarkup{InlineKeyboard: stopRows}
	return strings.TrimRight(b.String(), "\n"), markup
}

func telegramHelpText() string {
	lines := []string{
		"*Bantuan*",
		escapeMarkdownV2("Kirim pesan biasa untuk bertanya ke kursi. Indikator mengetik tampil selama kursi bekerja, lalu balasan masuk sebagai pesan baru."),
		"",
		escapeMarkdownV2("• /start atau tombol Menu — buka menu"),
		escapeMarkdownV2("• Pilih Kursi — tentukan kursi untuk pesan berikutnya"),
		escapeMarkdownV2("• Status — lihat kursi dan pekerjaan yang berjalan"),
		escapeMarkdownV2("• Ganti Ruang — pindah ruang percakapan"),
		escapeMarkdownV2("• Percakapan Baru (/baru) — mulai ruang bersih"),
		escapeMarkdownV2("• Riwayat (/riwayat) — lanjutkan percakapan lama"),
		escapeMarkdownV2("• /stop — hentikan pekerjaan yang berjalan"),
		escapeMarkdownV2("• Persetujuan — tombol Setujui/Tolak muncul saat kursi minta izin"),
		escapeMarkdownV2("• Kirim foto/file — diteruskan sebagai lampiran ke kursi"),
		escapeMarkdownV2("• Biaya (/biaya), Jadwal (/jadwal), Skill (/skill), Git (/git), Mode Senyap (/senyap)"),
		escapeMarkdownV2("• Sebut @NamaKursi di pesan untuk menargetkan kursi tertentu"),
		escapeMarkdownV2("• Awali \"Tugas:\" untuk pipeline tugas, \"Gambar:\" untuk gambar"),
	}
	return strings.Join(lines, "\n")
}

// telegramSendMenu mengirim pesan menu (MarkdownV2 + keyboard); bila
// Telegram menolak formatnya, kirim ulang sebagai teks polos.
func (a *App) telegramSendMenu(token, chatID, text string, markup models.ReplyMarkup) {
	a.logEvent(eventLogEntry{
		Kind: "telegram", OK: boolPtr(true),
		Summary: "balasan menu Telegram: " + truncateRunes(unescapeMarkdownV2(text), 200),
	})
	if a.telegramPostMarkup(token, chatID, text, "MarkdownV2", markup) {
		return
	}
	a.telegramPostMarkup(token, chatID, unescapeMarkdownV2(text), "", markup)
}

// telegramEditMenu mengubah pesan menu yang sudah terkirim (navigasi
// submenu tanpa pesan baru); false bila edit gagal agar pemanggil
// mengirim pesan baru.
func (a *App) telegramEditMenu(token, chatID string, messageID int, text string, markup models.ReplyMarkup) bool {
	b, err := a.telegramBot(token)
	if err != nil {
		slog.Error("telegram edit: bot gagal dibuat", "error", telegramErrText(err))
		return false
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	_, err = b.EditMessageText(ctx, &tgbot.EditMessageTextParams{
		ChatID: chatID, MessageID: messageID, Text: text,
		ParseMode: models.ParseModeMarkdown, ReplyMarkup: markup,
	})
	if err == nil {
		return true
	}
	_, err = b.EditMessageText(ctx, &tgbot.EditMessageTextParams{
		ChatID: chatID, MessageID: messageID, Text: unescapeMarkdownV2(text),
		ReplyMarkup: markup,
	})
	if err != nil {
		slog.Error("telegram editMessageText ditolak", "error", telegramErrText(err))
		return false
	}
	return true
}

// telegramAnswerCallback menjawab ketukan tombol inline agar spinner
// di klien berhenti; text tampil sebagai toast singkat.
func (a *App) telegramAnswerCallback(token, callbackID, text string) {
	b, err := a.telegramBot(token)
	if err != nil {
		slog.Error("telegram answer: bot gagal dibuat", "error", telegramErrText(err))
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	if _, err := b.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{
		CallbackQueryID: callbackID, Text: text,
	}); err != nil {
		slog.Error("telegram answerCallbackQuery ditolak", "error", telegramErrText(err))
	}
}

// telegramCommand mengembalikan perintah bot dari teks ("/start"
// dari "/start@bot argumen"), atau "" bila bukan perintah.
func telegramCommand(text string) string {
	if !strings.HasPrefix(text, "/") {
		return ""
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	cmd := fields[0]
	if i := strings.Index(cmd, "@"); i >= 0 {
		cmd = cmd[:i]
	}
	return strings.ToLower(cmd)
}

// telegramMessageLocked menangani satu pesan teks masuk dari Telegram.
// Pemanggil memegang a.mu; nilai balik adalah kiriman yang dijalankan
// sesudah unlock (nil bila tidak ada). Chat selain yang terdaftar
// selalu diabaikan.
func (a *App) telegramMessageLocked(msg *models.Message) func() {
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	if chatID != a.data.Settings.TelegramChatID {
		return nil
	}
	token := a.data.Settings.TelegramBotToken
	text := strings.TrimSpace(msg.Text)
	switch telegramCommand(text) {
	case "/start":
		menuText, markup := a.telegramMainMenuLocked(chatID)
		return func() {
			a.telegramSendMenu(token, chatID, escapeMarkdownV2("Halo! Kirim pesan untuk bertanya ke kursi, atau ketuk tombol Menu di bawah."), telegramMenuReplyKeyboard())
			a.telegramSendMenu(token, chatID, menuText, markup)
		}
	case "/menu":
		menuText, markup := a.telegramMainMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, menuText, markup) }
	case "/kursi":
		t, m := a.telegramSeatMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/status":
		t, m := a.telegramStatusMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/ruang":
		t, m := a.telegramRoomMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/baru":
		t, m := a.telegramNewConversationLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/riwayat":
		t, m := a.telegramHistoryLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/stop":
		toast := a.telegramStopLatestLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, escapeMarkdownV2(toast), telegramBackMenu()) }
	case "/biaya":
		t, m := a.telegramCostMenuLocked()
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/jadwal":
		t, m := a.telegramScheduleMenuLocked()
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/senyap":
		t, m := a.telegramMuteMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, t, m) }
	case "/skill":
		return func() { a.telegramSendMenu(token, chatID, a.telegramSkillText(), telegramBackMenu()) }
	case "/git":
		return func() {
			ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
			defer cancel()
			t, m := a.telegramGitProjectsText(ctx)
			a.telegramSendMenu(token, chatID, t, m)
		}
	case "/bantuan", "/help":
		return func() { a.telegramSendMenu(token, chatID, telegramHelpText(), telegramBackMenu()) }
	}
	if strings.EqualFold(text, "Menu") {
		menuText, markup := a.telegramMainMenuLocked(chatID)
		return func() { a.telegramSendMenu(token, chatID, menuText, markup) }
	}
	// Pesan biasa menjadi pekerjaan kursi di ruang pilihan chat.
	roomID := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		roomID = r.ID
	}
	submitText := text
	if code := a.data.TelegramPrefsByChat[chatID].Seat; code != "" &&
		!strings.Contains(submitText, "@") && !taskPrefix.MatchString(submitText) && !imagePrefix.MatchString(submitText) &&
		a.data.findSeat(code) != nil {
		submitText = "@" + code + " " + submitText
	}
	if j, err := a.submitLocked(submitText, "", "", nil, roomID, "", false); err != nil {
		slog.Error("telegram: pesan masuk gagal diproses", "error", err)
	} else if j != nil {
		// Tampilkan indikator "mengetik…" selama kursi bekerja.
		a.startTelegramTyping(j.ID)
	}
	return nil
}

// telegramCallbackLocked menangani ketukan tombol inline. Pemanggil
// memegang a.mu; nilai balik adalah kiriman sesudah unlock. Chat
// selain yang terdaftar selalu diabaikan.
func (a *App) telegramCallbackLocked(cq *models.CallbackQuery) func() {
	chatID := strconv.FormatInt(cq.From.ID, 10)
	messageID := 0
	if cq.Message.Message != nil {
		chatID = strconv.FormatInt(cq.Message.Message.Chat.ID, 10)
		messageID = cq.Message.Message.ID
	}
	if chatID != a.data.Settings.TelegramChatID {
		return nil
	}
	token := a.data.Settings.TelegramBotToken
	answer := ""
	var text string
	var markup models.ReplyMarkup
	switch data := cq.Data; {
	case data == tgMenu:
		text, markup = a.telegramMainMenuLocked(chatID)
	case data == tgSeatList:
		text, markup = a.telegramSeatMenuLocked(chatID)
	case data == tgSeatDef:
		a.setTelegramSeatLocked(chatID, "")
		answer = "Kursi: bawaan"
		text, markup = a.telegramSeatMenuLocked(chatID)
	case strings.HasPrefix(data, tgSeatPrefix):
		code := strings.TrimPrefix(data, tgSeatPrefix)
		if s := a.data.findSeat(code); s != nil {
			a.setTelegramSeatLocked(chatID, code)
			answer = "Kursi: " + s.Name
		}
		text, markup = a.telegramSeatMenuLocked(chatID)
	case data == tgStatus:
		text, markup = a.telegramStatusMenuLocked(chatID)
	case data == tgRoomList:
		text, markup = a.telegramRoomMenuLocked(chatID)
	case strings.HasPrefix(data, tgRoomPrefix):
		id := strings.TrimPrefix(data, tgRoomPrefix)
		if r := a.data.findRoom(id); r != nil {
			a.setTelegramRoomLocked(chatID, id)
			answer = "Ruang: " + r.Name
		}
		text, markup = a.telegramRoomMenuLocked(chatID)
	case data == tgHelp:
		text, markup = telegramHelpText(), telegramBackMenu()
	case data == tgNew:
		text, markup = a.telegramNewConversationLocked(chatID)
		answer = "Percakapan baru dibuat"
	case data == tgHist:
		text, markup = a.telegramHistoryLocked(chatID)
	case strings.HasPrefix(data, tgHistPfx):
		id := strings.TrimPrefix(data, tgHistPfx)
		if r := a.data.findRoom(id); r != nil {
			a.setTelegramRoomLocked(chatID, id)
			answer = "Melanjutkan: " + r.Name
		}
		text, markup = a.telegramHistoryLocked(chatID)
	case strings.HasPrefix(data, tgStopPfx):
		answer = a.telegramStopJobLocked(strings.TrimPrefix(data, tgStopPfx))
		text, markup = a.telegramStatusMenuLocked(chatID)
	case strings.HasPrefix(data, tgApvPfx):
		if a.decideApproval(strings.TrimPrefix(data, tgApvPfx), true) {
			answer = "Disetujui"
		} else {
			answer = "Persetujuan sudah tidak menunggu"
		}
		text, markup = a.telegramStatusMenuLocked(chatID)
	case strings.HasPrefix(data, tgRejPfx):
		if a.decideApproval(strings.TrimPrefix(data, tgRejPfx), false) {
			answer = "Ditolak"
		} else {
			answer = "Persetujuan sudah tidak menunggu"
		}
		text, markup = a.telegramStatusMenuLocked(chatID)
	case data == tgMute:
		text, markup = a.telegramMuteMenuLocked(chatID)
	case strings.HasPrefix(data, tgMutePfx):
		kind := strings.TrimPrefix(data, tgMutePfx)
		prefs := a.data.TelegramPrefsByChat[chatID]
		current := map[string]bool{"done": prefs.MuteDone, "error": prefs.MuteError, "approval": prefs.MuteApproval}[kind]
		a.setTelegramMuteLocked(chatID, kind, !current)
		if !current {
			answer = "Disenyapkan"
		} else {
			answer = "Diaktifkan"
		}
		text, markup = a.telegramMuteMenuLocked(chatID)
	case data == tgCost:
		text, markup = a.telegramCostMenuLocked()
	case data == tgSched:
		text, markup = a.telegramScheduleMenuLocked()
	case strings.HasPrefix(data, tgSchedRun):
		answer = a.telegramRunScheduleLocked(strings.TrimPrefix(data, tgSchedRun))
		text, markup = a.telegramScheduleMenuLocked()
	case data == tgSkill:
		return func() {
			a.telegramAnswerCallback(token, cq.ID, "")
			t := a.telegramSkillText()
			if messageID > 0 && a.telegramEditMenu(token, chatID, messageID, t, telegramBackMenu()) {
				return
			}
			a.telegramSendMenu(token, chatID, t, telegramBackMenu())
		}
	case data == tgGit:
		return func() {
			a.telegramAnswerCallback(token, cq.ID, "")
			ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
			defer cancel()
			t, m := a.telegramGitProjectsText(ctx)
			if messageID > 0 && a.telegramEditMenu(token, chatID, messageID, t, m) {
				return
			}
			a.telegramSendMenu(token, chatID, t, m)
		}
	case strings.HasPrefix(data, tgGitPfx):
		project := strings.TrimPrefix(data, tgGitPfx)
		return func() {
			a.telegramAnswerCallback(token, cq.ID, "")
			ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
			defer cancel()
			t, m := a.telegramGitProjectText(ctx, project)
			if messageID > 0 && a.telegramEditMenu(token, chatID, messageID, t, m) {
				return
			}
			a.telegramSendMenu(token, chatID, t, m)
		}
	default:
		return func() { a.telegramAnswerCallback(token, cq.ID, "") }
	}
	return func() {
		a.telegramAnswerCallback(token, cq.ID, answer)
		if messageID > 0 && a.telegramEditMenu(token, chatID, messageID, text, markup) {
			return
		}
		a.telegramSendMenu(token, chatID, text, markup)
	}
}
