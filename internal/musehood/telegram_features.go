package musehood

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Fitur menu Telegram lanjutan (perintah Arman 1 Des 2026, "semuanya"):
// percakapan baru, riwayat, hentikan pekerjaan, persetujuan dengan
// tombol, lampiran foto/file, mode senyap per jenis notifikasi, biaya
// harian per kursi, jadwal tugas, daftar skill, dan status Git
// (baca-saja). Semua hanya untuk chat terdaftar, sama seperti menu
// dasar di telegram_menu.go.

const (
	tgNew       = "tg:new"
	tgHist      = "tg:hist"
	tgHistPfx   = "tg:hist:"
	tgStopPfx   = "tg:stop:"
	tgApvPfx    = "tg:apv:"
	tgRejPfx    = "tg:rej:"
	tgMute      = "tg:mute"
	tgMutePfx   = "tg:mute:"
	tgCost      = "tg:cost"
	tgSched     = "tg:sched"
	tgSchedRun  = "tg:sched:run:"
	tgSkill     = "tg:skill"
	tgGit       = "tg:git"
	tgGitPfx    = "tg:git:"
	tgAttachMax = uploadLimit
)

// telegramMutedLocked melaporkan apakah jenis notifikasi ("done",
// "error", "approval") disenyapkan untuk chat terdaftar. Pemanggil
// memegang a.mu.
func (a *App) telegramMutedLocked(kind string) bool {
	prefs := a.data.TelegramPrefsByChat[a.data.Settings.TelegramChatID]
	switch kind {
	case "done":
		return prefs.MuteDone
	case "error":
		return prefs.MuteError
	case "approval":
		return prefs.MuteApproval
	}
	return false
}

func (a *App) setTelegramMuteLocked(chatID, kind string, muted bool) {
	prefs := a.data.TelegramPrefsByChat[chatID]
	switch kind {
	case "done":
		prefs.MuteDone = muted
	case "error":
		prefs.MuteError = muted
	case "approval":
		prefs.MuteApproval = muted
	}
	a.setTelegramPrefsLocked(chatID, prefs)
}

// --- 1. Percakapan baru ---

// telegramNewConversationLocked membuat ruang baru sebagai percakapan
// bersih untuk chat ini dan menjadikannya ruang pilihan chat. Ruang
// aktif web tidak diubah. Pemanggil memegang a.mu.
func (a *App) telegramNewConversationLocked(chatID string) (string, models.ReplyMarkup) {
	name := "Telegram " + time.Now().Format("2 Jan 15:04")
	if validated, err := validateRoomName(name); err == nil {
		name = validated
	}
	r := room{ID: newRoomID(), Name: name, CreatedAt: now()}
	a.data.Rooms = append(a.data.Rooms, r)
	a.setTelegramRoomLocked(chatID, r.ID)
	a.saveJobLocked()
	text := "*Percakapan baru*\n" + escapeMarkdownV2("Ruang \""+name+"\" dibuat dan aktif untuk chat ini. Kirim pesan untuk mulai.")
	return text, telegramBackMenu()
}

// --- 2. Riwayat ---

// telegramHistoryLocked mendaftar ruang menurut pesan terakhir
// (terbaru dulu, maks 8) dengan cuplikan pesan terakhir. Ketuk satu
// ruang untuk melanjutkan percakapan di sana. Pemanggil memegang a.mu.
func (a *App) telegramHistoryLocked(chatID string) (string, models.ReplyMarkup) {
	type entry struct {
		room    room
		lastAt  string
		snippet string
		count   int
	}
	byRoom := map[string]*entry{}
	for _, r := range a.data.Rooms {
		byRoom[r.ID] = &entry{room: r}
	}
	for _, m := range a.data.Messages {
		e := byRoom[m.RoomID]
		if e == nil {
			continue
		}
		e.count++
		if m.CreatedAt >= e.lastAt {
			e.lastAt = m.CreatedAt
			e.snippet = truncateRunes(strings.TrimSpace(m.Text), 60)
		}
	}
	entries := make([]*entry, 0, len(byRoom))
	for _, e := range byRoom {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].lastAt > entries[j].lastAt })
	current := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		current = r.ID
	}
	var b strings.Builder
	b.WriteString("*Riwayat percakapan*\n" + escapeMarkdownV2("Ketuk untuk melanjutkan di ruang itu.") + "\n")
	var rows [][]models.InlineKeyboardButton
	shown := 0
	for _, e := range entries {
		if shown >= 8 {
			break
		}
		shown++
		label := e.room.Name
		if e.room.ID == current {
			label += " ✓"
		}
		rows = append(rows, []models.InlineKeyboardButton{
			{Text: label, CallbackData: tgHistPfx + e.room.ID},
		})
		line := "• " + escapeMarkdownV2(e.room.Name) + " — " + strconv.Itoa(e.count) + " pesan"
		if e.snippet != "" {
			line += ": " + escapeMarkdownV2(e.snippet)
		}
		b.WriteString(line + "\n")
	}
	if shown == 0 {
		b.WriteString(escapeMarkdownV2("Belum ada percakapan.") + "\n")
	}
	rows = append(rows, []models.InlineKeyboardButton{{Text: "⬅ Menu", CallbackData: tgMenu}})
	return strings.TrimRight(b.String(), "\n"), &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// --- 3. Hentikan pekerjaan ---

// telegramStopJobLocked membatalkan pekerjaan yang sedang berjalan.
// Mengembalikan toast untuk pemilik. Pemanggil memegang a.mu.
func (a *App) telegramStopJobLocked(jobID string) string {
	for _, j := range a.data.Jobs {
		if j.ID != jobID {
			continue
		}
		if j.Status != "processing" && j.Status != "waiting" {
			return "Pekerjaan sudah selesai"
		}
		a.cancelJobLocked(j, "Dihentikan pemilik dari Telegram.")
		a.saveJobLocked()
		return "Pekerjaan dihentikan"
	}
	return "Pekerjaan tidak ditemukan"
}

// telegramStopLatestLocked menghentikan pekerjaan berjalan terbaru di
// ruang pilihan chat (perintah /stop). Pemanggil memegang a.mu.
func (a *App) telegramStopLatestLocked(chatID string) string {
	roomID := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		roomID = r.ID
	}
	for i := len(a.data.Jobs) - 1; i >= 0; i-- {
		j := a.data.Jobs[i]
		if j.RoomID != roomID {
			continue
		}
		if j.Status == "processing" || j.Status == "waiting" {
			return a.telegramStopJobLocked(j.ID)
		}
	}
	return "Tidak ada pekerjaan berjalan"
}

// --- 4. Persetujuan dengan tombol ---

// telegramApprovalMarkup adalah tombol Setujui/Tolak untuk satu
// permintaan persetujuan.
func telegramApprovalMarkup(approvalID string) models.ReplyMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{
			{Text: "✅ Setujui", CallbackData: tgApvPfx + approvalID},
			{Text: "❌ Tolak", CallbackData: tgRejPfx + approvalID},
		},
	}}
}

// --- 6. Mode senyap ---

func (a *App) telegramMuteMenuLocked(chatID string) (string, models.ReplyMarkup) {
	prefs := a.data.TelegramPrefsByChat[chatID]
	state := func(muted bool) string {
		if muted {
			return "senyap 🔕"
		}
		return "aktif 🔔"
	}
	text := "*Mode senyap*\n" + escapeMarkdownV2("Ketuk untuk menyalakan/mematikan notifikasi per jenis.") +
		"\n• Selesai: " + state(prefs.MuteDone) +
		"\n• Error: " + state(prefs.MuteError) +
		"\n• Persetujuan: " + state(prefs.MuteApproval)
	markup := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{{Text: "Selesai: " + state(prefs.MuteDone), CallbackData: tgMutePfx + "done"}},
		{{Text: "Error: " + state(prefs.MuteError), CallbackData: tgMutePfx + "error"}},
		{{Text: "Persetujuan: " + state(prefs.MuteApproval), CallbackData: tgMutePfx + "approval"}},
		{{Text: "⬅ Menu", CallbackData: tgMenu}},
	}}
	return text, markup
}

// --- 7. Biaya ---

func (a *App) telegramCostMenuLocked() (string, models.ReplyMarkup) {
	var b strings.Builder
	b.WriteString("*Biaya hari ini* (" + escapeMarkdownV2(dailyUsageKey()) + ")\n")
	day := a.data.DailyUsage[dailyUsageKey()]
	total := 0.0
	any := false
	for _, s := range a.data.Seats {
		u := day[s.Code]
		if u == nil || (u.TokensIn == 0 && u.TokensOut == 0 && u.CostUSD == 0) {
			continue
		}
		any = true
		total += u.CostUSD
		b.WriteString("• " + escapeMarkdownV2(s.Name) + ": " +
			strconv.FormatInt(u.TokensIn, 10) + " masuk / " + strconv.FormatInt(u.TokensOut, 10) +
			" keluar · $" + strconv.FormatFloat(u.CostUSD, 'f', 4, 64) + "\n")
	}
	health := day[healthUsageSeatCode]
	hasHealth := health != nil && (health.TokensIn > 0 || health.TokensOut > 0 || health.CostUSD > 0)
	if !any && !hasHealth {
		b.WriteString(escapeMarkdownV2("Belum ada pemakaian tercatat hari ini.") + "\n")
	} else if any {
		b.WriteString("*Total balasan: $" + strconv.FormatFloat(total, 'f', 4, 64) + "*\n")
	}
	// Biaya tes kesehatan model (cek berkala) dicatat terpisah dari
	// biaya balasan dan ditampilkan sebagai baris sendiri, bukan
	// dicampur ke total balasan.
	if hasHealth {
		b.WriteString("• " + escapeMarkdownV2("Tes kesehatan model") + ": " +
			strconv.FormatInt(health.TokensIn, 10) + " masuk / " + strconv.FormatInt(health.TokensOut, 10) +
			" keluar · $" + strconv.FormatFloat(health.CostUSD, 'f', 4, 64) + "\n")
	}
	b.WriteString(escapeMarkdownV2("Catatan: token streaming hanya tercatat bila provider mengirim jumlah token; bila tidak, angka balasan di atas batas bawah."))
	markup := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{{Text: "↻ Perbarui", CallbackData: tgCost}, {Text: "⬅ Menu", CallbackData: tgMenu}},
	}}
	return b.String(), markup
}

// --- 8. Jadwal ---

func (a *App) telegramScheduleMenuLocked() (string, models.ReplyMarkup) {
	var b strings.Builder
	b.WriteString("*Jadwal tugas*\n")
	var rows [][]models.InlineKeyboardButton
	shown := 0
	for _, s := range a.data.Scheduled {
		if shown >= 8 {
			break
		}
		shown++
		state := "aktif"
		if !s.Enabled {
			state = "mati"
		}
		line := "• " + escapeMarkdownV2(truncateRunes(s.Text, 50)) + " (" + state
		if s.NextAt != "" {
			line += ", berikut " + escapeMarkdownV2(s.NextAt)
		}
		line += ")"
		b.WriteString(line + "\n")
		rows = append(rows, []models.InlineKeyboardButton{
			{Text: "▶ " + truncateRunes(s.Text, 30), CallbackData: tgSchedRun + s.ID},
		})
	}
	if shown == 0 {
		b.WriteString(escapeMarkdownV2("Tidak ada tugas terjadwal.") + "\n")
	}
	rows = append(rows, []models.InlineKeyboardButton{{Text: "⬅ Menu", CallbackData: tgMenu}})
	return strings.TrimRight(b.String(), "\n"), &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// telegramRunScheduleLocked menjalankan satu tugas terjadwal sekarang
// (jadwal berikutnya tidak diubah). Pemanggil memegang a.mu.
func (a *App) telegramRunScheduleLocked(id string) string {
	for i := range a.data.Scheduled {
		s := &a.data.Scheduled[i]
		if s.ID != id {
			continue
		}
		j, err := a.submitLocked(s.Text, "", "", nil, s.RoomID, false)
		if err != nil {
			return "Gagal menjalankan: " + err.Error()
		}
		s.LastSentAt = now()
		a.saveJobLocked()
		if j != nil {
			a.startTelegramTyping(j.ID)
		}
		return "Tugas dijalankan"
	}
	return "Tugas tidak ditemukan"
}

// --- 9. Skill ---

// telegramSkillText menyusun daftar skill terpasang (nama + ringkasan),
// dibatasi 25 baris agar muat satu pesan. Dipanggil di luar a.mu
// (memindai direktori skill).
func (a *App) telegramSkillText() string {
	skills := a.loadSkills()
	usage := map[string]int{}
	a.mu.Lock()
	for name, n := range a.data.SkillUsage {
		usage[name] = n
	}
	a.mu.Unlock()
	sort.Slice(skills, func(i, j int) bool {
		if usage[skills[i].Name] != usage[skills[j].Name] {
			return usage[skills[i].Name] > usage[skills[j].Name]
		}
		return skills[i].Name < skills[j].Name
	})
	var b strings.Builder
	b.WriteString("*Skill terpasang* (" + strconv.Itoa(len(skills)) + ")\n")
	shown := 0
	for _, s := range skills {
		if shown >= 25 {
			break
		}
		shown++
		line := "• " + escapeMarkdownV2(s.Name)
		if s.Description != "" {
			line += " — " + escapeMarkdownV2(truncateRunes(s.Description, 70))
		}
		b.WriteString(line + "\n")
	}
	if len(skills) > shown {
		b.WriteString(escapeMarkdownV2("…dan " + strconv.Itoa(len(skills)-shown) + " skill lain (lihat Pengaturan)."))
	}
	return strings.TrimRight(b.String(), "\n")
}

// --- 10. Git (baca-saja) ---

// telegramGitProjectsText mendaftar proyek Git + branch + jumlah
// perubahan, dengan tombol per proyek. Dipanggil di luar a.mu.
func (a *App) telegramGitProjectsText(ctx context.Context) (string, models.ReplyMarkup) {
	names := []string{defaultProjectName}
	entries, _ := os.ReadDir(a.projectsDir())
	for _, entry := range entries {
		if entry.IsDir() && projectNamePattern.MatchString(entry.Name()) && entry.Name() != defaultProjectName {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("*Git — proyek*\n")
	var rows [][]models.InlineKeyboardButton
	for _, name := range names {
		dir := a.projectDir(name)
		line := "• " + escapeMarkdownV2(name)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			if branch := a.gitBranch(ctx, dir); branch != "" {
				line += " · " + escapeMarkdownV2(branch)
			}
			if files, err := a.gitStatusFiles(ctx, dir); err == nil {
				line += " · " + strconv.Itoa(len(files)) + " perubahan"
			}
		} else {
			line += " · " + escapeMarkdownV2("bukan repo git")
		}
		b.WriteString(line + "\n")
		rows = append(rows, []models.InlineKeyboardButton{
			{Text: name, CallbackData: tgGitPfx + name},
		})
	}
	rows = append(rows, []models.InlineKeyboardButton{{Text: "⬅ Menu", CallbackData: tgMenu}})
	return strings.TrimRight(b.String(), "\n"), &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// telegramGitProjectText menampilkan status file + commit terakhir
// satu proyek (baca-saja). Dipanggil di luar a.mu.
func (a *App) telegramGitProjectText(ctx context.Context, project string) (string, models.ReplyMarkup) {
	back := &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
		{{Text: "⬅ Proyek", CallbackData: tgGit}, {Text: "Menu", CallbackData: tgMenu}},
	}}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return "*Git*\n" + escapeMarkdownV2(err.Error()), back
	}
	var b strings.Builder
	b.WriteString("*Git — " + escapeMarkdownV2(project) + "*")
	if branch := a.gitBranch(ctx, dir); branch != "" {
		b.WriteString(" · " + escapeMarkdownV2(branch))
	}
	b.WriteString("\n\n*Perubahan*\n")
	files, ferr := a.gitStatusFiles(ctx, dir)
	if ferr != nil {
		b.WriteString(escapeMarkdownV2(ferr.Error()) + "\n")
	} else if len(files) == 0 {
		b.WriteString(escapeMarkdownV2("Bersih, tidak ada perubahan.") + "\n")
	} else {
		for i, f := range files {
			if i >= 15 {
				b.WriteString(escapeMarkdownV2("…dan "+strconv.Itoa(len(files)-15)+" file lain.") + "\n")
				break
			}
			b.WriteString("• " + escapeMarkdownV2(f.Code+" "+f.Path) + "\n")
		}
	}
	b.WriteString("\n*Commit terakhir*\n")
	out, gerr := a.runProjectGit(ctx, dir, "log", "--pretty=format:%h %s", "-n", "5")
	if gerr != nil || strings.TrimSpace(out) == "" {
		b.WriteString(escapeMarkdownV2("Belum ada commit.") + "\n")
	} else {
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			b.WriteString("• " + escapeMarkdownV2(truncateRunes(line, 80)) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n"), back
}

// --- 5. Lampiran ---

// telegramBlockedExt adalah ekstensi file yang ditolak dari Telegram:
// biner/program yang bisa dijalankan. Lampiran hanya untuk dibaca
// kursi, bukan untuk dieksekusi server.
var telegramBlockedExt = map[string]bool{
	".exe": true, ".bat": true, ".cmd": true, ".com": true, ".scr": true,
	".msi": true, ".ps1": true, ".vbs": true, ".jse": true, ".wsf": true,
	".jar": true, ".apk": true, ".dll": true, ".so": true, ".dylib": true,
	".bin": true, ".dmg": true, ".iso": true, ".deb": true, ".rpm": true,
	".appimage": true, ".sh": true,
}

// telegramAttachmentPlan adalah rencana unduh lampiran yang disusun
// di bawah a.mu lalu dijalankan sesudah unlock (jaringan tidak boleh
// menahan kunci).
type telegramAttachmentPlan struct {
	token    string
	chatID   string
	fileID   string
	fileName string
	caption  string
	roomID   string
	seatCode string
}

// telegramAttachmentPlanLocked memeriksa pesan lampiran dari chat
// terdaftar dan menyusun rencana unduh, atau mengembalikan kiriman
// penolakan (jenis tidak didukung / tipe berbahaya). Pemanggil
// memegang a.mu.
func (a *App) telegramAttachmentPlanLocked(msg *models.Message) (*telegramAttachmentPlan, func()) {
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	if chatID != a.data.Settings.TelegramChatID {
		return nil, nil
	}
	token := a.data.Settings.TelegramBotToken
	reject := func(text string) func() {
		return func() { a.telegramSendMenu(token, chatID, escapeMarkdownV2(text), telegramBackMenu()) }
	}
	var fileID, fileName string
	var fileSize int64
	switch {
	case len(msg.Photo) > 0:
		largest := msg.Photo[len(msg.Photo)-1]
		fileID, fileSize = largest.FileID, int64(largest.FileSize)
		fileName = "foto-telegram.jpg"
	case msg.Document != nil:
		fileID, fileSize = msg.Document.FileID, msg.Document.FileSize
		fileName = msg.Document.FileName
		if fileName == "" {
			fileName = "dokumen-telegram"
		}
	case msg.Voice != nil || msg.Audio != nil || msg.Video != nil || msg.Animation != nil || msg.Sticker != nil:
		return nil, reject("Jenis lampiran ini belum didukung. Kirim foto atau file dokumen.")
	default:
		return nil, nil
	}
	if telegramBlockedExt[strings.ToLower(filepath.Ext(fileName))] {
		return nil, reject("File jenis ini ditolak demi keamanan (" + filepath.Ext(fileName) + ").")
	}
	if fileSize > tgAttachMax {
		return nil, reject("File terlalu besar (maksimal 10 MB).")
	}
	roomID := ""
	if r := a.telegramChatRoomLocked(chatID); r != nil {
		roomID = r.ID
	}
	return &telegramAttachmentPlan{
		token: token, chatID: chatID, fileID: fileID, fileName: fileName,
		caption: strings.TrimSpace(msg.Caption), roomID: roomID,
		seatCode: a.data.TelegramPrefsByChat[chatID].Seat,
	}, nil
}

// telegramRunAttachment mengunduh file lewat Bot API getFile, menyimpannya
// sebagai unggahan biasa, lalu mengirimnya sebagai pekerjaan kursi.
// Dijalankan di luar a.mu; kunci diambil hanya untuk submit.
func (a *App) telegramRunAttachment(plan *telegramAttachmentPlan) {
	fail := func(text string) {
		a.telegramSendMenu(plan.token, plan.chatID, escapeMarkdownV2(text), telegramBackMenu())
	}
	b, err := a.telegramBot(plan.token)
	if err != nil {
		slog.Error("telegram lampiran: bot gagal dibuat", "error", telegramErrText(err))
		fail("Lampiran gagal diproses.")
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	file, err := b.GetFile(ctx, &tgbot.GetFileParams{FileID: plan.fileID})
	if err != nil || file.FilePath == "" {
		slog.Error("telegram lampiran: getFile gagal", "error", err)
		fail("Lampiran gagal diunduh dari Telegram.")
		return
	}
	url := telegramBase() + "/file/bot" + plan.token + "/" + file.FilePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fail("Lampiran gagal diunduh.")
		return
	}
	resp, err := a.client.Do(req)
	if err != nil {
		slog.Error("telegram lampiran: unduh gagal", "error", telegramErrText(err))
		fail("Lampiran gagal diunduh.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail("Lampiran gagal diunduh (status " + strconv.Itoa(resp.StatusCode) + ").")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, tgAttachMax+1))
	if err != nil {
		fail("Lampiran gagal dibaca.")
		return
	}
	if len(raw) > tgAttachMax {
		fail("File terlalu besar (maksimal 10 MB).")
		return
	}
	att, err := a.saveUpload(raw, plan.fileName)
	if err != nil {
		fail("Lampiran ditolak: " + err.Error())
		return
	}
	text := plan.caption
	if text == "" {
		text = "Lampiran dari Telegram: " + att.Name
	}
	a.mu.Lock()
	submitText := text
	if plan.seatCode != "" && !strings.Contains(submitText, "@") &&
		a.data.findSeat(plan.seatCode) != nil {
		submitText = "@" + plan.seatCode + " " + submitText
	}
	j, err := a.submitLocked(submitText, "", "", att, plan.roomID, false)
	if err != nil {
		a.mu.Unlock()
		fail("Lampiran gagal dikirim ke kursi: " + err.Error())
		return
	}
	if j != nil {
		a.startTelegramTyping(j.ID)
	}
	a.mu.Unlock()
	a.telegramSendMenu(plan.token, plan.chatID,
		escapeMarkdownV2(fmt.Sprintf("Lampiran %q diterima dan diteruskan ke kursi.", att.Name)), telegramBackMenu())
}
