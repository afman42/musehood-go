package musehood

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

var messageActionRE = regexp.MustCompile(`^/api/message/([a-f0-9-]{36})/(edit|delete|react|pin|regenerate|rerun|fork|branch|tags|rate)$`)

var reactionEmojis = []string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🔥", "👏"}

// reactionsStatsLocked menghitung total reaksi per emoji dan per kursi
// penerima (fitur 13).
func (a *App) reactionsStatsLocked() map[string]any {
	total := map[string]int{}
	bySeat := map[string]map[string]int{}
	for _, m := range a.data.Messages {
		for _, r := range m.Reactions {
			total[r.Emoji] += r.Count
			if m.AuthorType == "seat" && m.Seat != "" {
				if bySeat[m.Seat] == nil {
					bySeat[m.Seat] = map[string]int{}
				}
				bySeat[m.Seat][r.Emoji] += r.Count
			}
		}
	}
	return map[string]any{"total": total, "bySeat": bySeat}
}

// ratingsStatsLocked menghitung penilaian kualitas balasan (fitur 30)
// per kursi dan per model: jumlah jempol naik (up) dan turun (down).
func (a *App) ratingsStatsLocked() map[string]any {
	bySeat := map[string]map[string]int{}
	byModel := map[string]map[string]int{}
	add := func(target map[string]map[string]int, key string, rating int) {
		if key == "" {
			return
		}
		if target[key] == nil {
			target[key] = map[string]int{"up": 0, "down": 0}
		}
		if rating > 0 {
			target[key]["up"]++
		} else {
			target[key]["down"]++
		}
	}
	for _, m := range a.data.Messages {
		if m.AuthorType != "seat" || m.Rating == 0 {
			continue
		}
		add(bySeat, m.Seat, m.Rating)
		add(byModel, m.Model, m.Rating)
	}
	return map[string]any{"bySeat": bySeat, "byModel": byModel}
}

// rateMessageLocked menyimpan penilaian pemilik atas satu balasan kursi
// (fitur 30): -1, 0, atau 1. Pemanggil wajib memegang a.mu.
func (a *App) rateMessageLocked(id string, rating int) (*message, error) {
	if rating < -1 || rating > 1 {
		return nil, problem(400, "Rating harus -1, 0, atau 1.")
	}
	m := a.findMessageLocked(id)
	if m == nil {
		return nil, problem(404, "Pesan tidak ditemukan.")
	}
	if m.AuthorType != "seat" {
		return nil, problem(400, "Hanya balasan kursi yang dapat dinilai.")
	}
	previous := m.Rating
	m.Rating = rating
	if err := a.saveLocked(); err != nil {
		m.Rating = previous
		return nil, err
	}
	return m, nil
}

func messageAction(path string) (string, string, bool) {
	m := messageActionRE.FindStringSubmatch(path)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func (a *App) messageAction(w http.ResponseWriter, r *http.Request, id, action string) (int, json.RawMessage, error) {
	if err := method(w, r, http.MethodPost); err != nil {
		return 0, nil, err
	}
	switch action {
	case "edit":
		var body struct {
			Text string `json:"text"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		// Edit pesan pemilik (fitur 13): teks diganti, balasan sesudahnya
		// di ruang+branch yang sama dihapus, pekerjaan baru dibuat.
		return a.respondLocked(202, func() (any, error) {
			j, err := a.editMessageLocked(id, body.Text)
			if err != nil {
				return nil, err
			}
			return map[string]any{"jobId": j.ID}, nil
		})
	case "branch":
		return a.respondLocked(200, func() (any, error) { return a.branchMessageLocked(id) })
	case "tags":
		var body struct {
			Tags []string `json:"tags"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			msg, err := a.tagsMessageLocked(id, body.Tags)
			if err != nil {
				return nil, err
			}
			return msg, nil
		})
	case "delete":
		return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.deleteMessageLocked(id) })
	case "react":
		var body struct {
			Emoji string `json:"emoji"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			msg, err := a.reactMessageLocked(id, body.Emoji)
			if err != nil {
				return nil, err
			}
			return msg, nil
		})
	case "pin":
		return a.respondLocked(200, func() (any, error) {
			msg, err := a.pinMessageLocked(id)
			if err != nil {
				return nil, err
			}
			return msg, nil
		})
	case "regenerate":
		return a.respondLocked(202, func() (any, error) {
			j, err := a.regenerateMessageLocked(id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"jobId": j.ID}, nil
		})
	case "rerun":
		return a.respondLocked(202, func() (any, error) {
			j, err := a.rerunMessageLocked(id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"jobId": j.ID}, nil
		})
	case "fork":
		return a.respondLocked(200, func() (any, error) { return a.forkMessageLocked(id) })
	case "rate":
		var body struct {
			Rating int `json:"rating"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			msg, err := a.rateMessageLocked(id, body.Rating)
			if err != nil {
				return nil, err
			}
			return msg, nil
		})
	}
	return 0, nil, problem(404, "Rute tidak ditemukan.")
}

// rerunMessageLocked menjalankan ulang diskusi dari satu pesan pemilik
// (fitur 11): semua pesan sesudahnya di ruang yang sama dihapus, pekerjaan
// terkait dibatalkan, lalu pekerjaan baru dibuat dari teks pesan itu.
func (a *App) rerunMessageLocked(id string) (*job, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	if msg.AuthorType != "owner" {
		return nil, problem(403, "Hanya pesan pemilik yang bisa dijalankan ulang dari sini.")
	}
	return a.truncateAndRerunLocked(msg)
}

// truncateAndRerunLocked menghapus pesan sesudah msg pada ruang+branch
// yang sama (fitur 13 & 14), membatalkan pekerjaan terkait, lalu membuat
// pekerjaan baru dari teks msg. Pemanggil wajib memegang a.mu; bila
// penyimpanan gagal, keadaan dipulihkan penuh.
func (a *App) truncateAndRerunLocked(msg *message) (*job, error) {
	idx := -1
	for i, m := range a.data.Messages {
		if m.ID == msg.ID {
			idx = i
			break
		}
	}
	roomID := msg.RoomID
	branch := msg.branchID()
	removedJobs := map[string]bool{}
	if msg.JobID != "" {
		removedJobs[msg.JobID] = true
	}
	for _, m := range a.data.Messages[idx+1:] {
		if m.RoomID == roomID && m.branchID() == branch && m.JobID != "" {
			removedJobs[m.JobID] = true
		}
	}
	previous := a.data
	keptMessages := make([]*message, 0, len(a.data.Messages))
	for i, m := range a.data.Messages {
		if i > idx && m.RoomID == roomID && m.branchID() == branch {
			continue
		}
		keptMessages = append(keptMessages, m)
	}
	keptJobs := make([]*job, 0, len(a.data.Jobs))
	removed := []*job{}
	for _, j := range a.data.Jobs {
		if removedJobs[j.ID] {
			removed = append(removed, j)
		} else {
			keptJobs = append(keptJobs, j)
		}
	}
	a.data.Messages = keptMessages
	a.data.Jobs = keptJobs
	if a.data.Task != nil && removedJobs[a.data.Task.JobID] {
		a.data.Task = nil
	}
	r := a.data.findRoom(roomID)
	if r == nil {
		a.data = previous
		return nil, problem(404, "Ruang pesan tidak ditemukan.")
	}
	kind, steps := a.routeLocked(msg.Text, r)
	for i := range steps {
		steps[i].Status = "pending"
	}
	j := &job{ID: uuid(), Prompt: msg.Text, Kind: kind, CreatedAt: now(), Status: "processing", Steps: steps, RoomID: roomID, BranchID: branch}
	a.data.Jobs = append(a.data.Jobs, j)
	oldJobID := msg.JobID
	msg.JobID = j.ID
	if kind == "task" {
		a.data.Task = &activeTask{JobID: j.ID, Title: taskPrefix.ReplaceAllString(msg.Text, ""), CurrentStep: ptr(steps[0].Seat), Status: "processing", CreatedAt: now(), RoomID: roomID}
	}
	if err := a.saveLocked(); err != nil {
		a.data = previous
		msg.JobID = oldJobID
		return nil, err
	}
	queueIDs := map[string]bool{}
	for _, old := range removed {
		if cancel, ok := a.running[old]; ok {
			cancel()
			delete(a.running, old)
		}
		// Propagasi abort (Book 1 opsi 3): subagent pekerjaan lama ikut batal.
		a.cancelSubagentsOfLocked(old.RoomID)
		for _, s := range old.Steps {
			if s.QueueID != "" {
				queueIDs[s.QueueID] = true
			}
		}
	}
	_ = a.cancelQueueIDsLocked(queueIDs)
	a.advanceLocked(j)
	return j, nil
}

// forkMessageLocked membuat ruang baru berisi salinan pesan sampai pesan
// yang dipilih (fitur 12), lalu menjadikannya ruang aktif.
func (a *App) forkMessageLocked(id string) (any, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	src := a.data.findRoom(msg.RoomID)
	if src == nil {
		return nil, problem(404, "Ruang pesan tidak ditemukan.")
	}
	snippet := strings.TrimSpace(msg.Text)
	if runes := []rune(snippet); len(runes) > 40 {
		snippet = string(runes[:40]) + "…"
	}
	if snippet == "" {
		snippet = src.Name
	}
	forked := room{ID: newRoomID(), Name: "Fork: " + snippet, CreatedAt: now(),
		SeatCodes: slices.Clone(src.SeatCodes), SeatOrder: slices.Clone(src.SeatOrder), ActiveBranch: msg.branchID()}
	idMap := map[string]string{}
	copied := []*message{}
	for _, m := range a.data.Messages {
		if m.RoomID != src.ID || m.branchID() != msg.branchID() {
			continue
		}
		cp := *m
		cp.ID = uuid()
		cp.RoomID = forked.ID
		cp.JobID = ""
		cp.QueueID = ""
		cp.Reactions = slices.Clone(m.Reactions)
		cp.ToolCalls = slices.Clone(m.ToolCalls)
		cp.ToolsUsed = slices.Clone(m.ToolsUsed)
		if m.ReplyTo != "" {
			cp.ReplyTo = idMap[m.ReplyTo]
		}
		idMap[m.ID] = cp.ID
		copied = append(copied, &cp)
		if m.ID == id {
			break
		}
	}
	previous := a.data
	a.data.Rooms = append(a.data.Rooms, forked)
	a.data.Messages = append(a.data.Messages, copied...)
	a.data.ActiveRoomID = forked.ID
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return map[string]any{"roomId": forked.ID}, nil
}

// regenerateMessageLocked menghapus balasan kursi dan menjalankannya ulang
// untuk prompt pemilik yang sama (pekerjaan baru satu langkah).
func (a *App) regenerateMessageLocked(id string) (*job, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	if msg.AuthorType != "seat" {
		return nil, problem(403, "Hanya balasan kursi yang bisa dibuat ulang.")
	}
	if msg.Status == "typing" || msg.Status == "waiting" {
		return nil, problem(409, "Pesan sedang diproses dan belum bisa dibuat ulang.")
	}
	prompt := ""
	stepKind := "chat"
	for _, j := range a.data.Jobs {
		if j.ID != msg.JobID {
			continue
		}
		prompt = j.Prompt
		for _, s := range j.Steps {
			if s.MessageID == id {
				stepKind = s.Kind
			}
		}
		break
	}
	if prompt == "" {
		return nil, problem(404, "Pekerjaan asal pesan tidak ditemukan.")
	}
	previousMessages, previousJobs := a.data.Messages, a.data.Jobs
	kept := make([]*message, 0, len(a.data.Messages))
	for _, m := range a.data.Messages {
		if m.ID != id {
			kept = append(kept, m)
		}
	}
	a.data.Messages = kept
	j := &job{ID: uuid(), Prompt: prompt, Kind: "chat", CreatedAt: now(), Status: "processing",
		Steps: []step{{Seat: msg.Seat, Kind: stepKind, Status: "pending"}}, RoomID: msg.RoomID, BranchID: msg.branchID()}
	a.data.Jobs = append(a.data.Jobs, j)
	if err := a.saveLocked(); err != nil {
		a.data.Messages, a.data.Jobs = previousMessages, previousJobs
		return nil, err
	}
	a.advanceLocked(j)
	return j, nil
}

// pinMessageLocked menyematkan atau melepas sematan satu pesan.
func (a *App) pinMessageLocked(id string) (*message, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	previous := msg.Pinned
	msg.Pinned = !msg.Pinned
	if err := a.saveLocked(); err != nil {
		msg.Pinned = previous
		return nil, err
	}
	return msg, nil
}

func (a *App) findMessageLocked(id string) *message {
	for _, m := range a.data.Messages {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// editMessageLocked mengedit pesan pemilik lalu menjalankan ulang diskusi
// dari titik itu (fitur 13): teks diganti, pesan sesudahnya di
// ruang+branch yang sama dihapus, pekerjaan terkait dibatalkan, dan
// pekerjaan baru dibuat dari teks baru.
func (a *App) editMessageLocked(id, text string) (*job, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	if msg.AuthorType != "owner" {
		return nil, problem(403, "Hanya pesan pemilik yang bisa diedit.")
	}
	if msg.Status == "typing" || msg.Status == "waiting" {
		return nil, problem(409, "Pesan sedang diproses dan belum bisa diedit.")
	}
	text = strings.TrimSpace(text)
	if text == "" || jsLength(text) > 20000 {
		return nil, problem(400, "Pesan wajib berisi teks, maksimal 20.000 karakter.")
	}
	previousText, previousEditedAt := msg.Text, msg.EditedAt
	msg.Text = a.redactLocked(text)
	msg.EditedAt = now()
	j, err := a.truncateAndRerunLocked(msg)
	if err != nil {
		msg.Text, msg.EditedAt = previousText, previousEditedAt
		return nil, err
	}
	return j, nil
}

// branchMessageLocked membuat branch percakapan baru (fitur 14) berisi
// salinan pesan sampai titik yang dipilih pada branch yang sama, lalu
// mengaktifkannya. Branch lama tetap utuh.
func (a *App) branchMessageLocked(id string) (any, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	src := a.data.findRoom(msg.RoomID)
	if src == nil {
		return nil, problem(404, "Ruang pesan tidak ditemukan.")
	}
	branch := uuid()
	idMap := map[string]string{}
	copied := []*message{}
	for _, m := range a.data.Messages {
		if m.RoomID != src.ID || m.branchID() != msg.branchID() {
			continue
		}
		cp := *m
		cp.ID = uuid()
		cp.BranchID = branch
		cp.JobID = ""
		cp.QueueID = ""
		cp.Reactions = slices.Clone(m.Reactions)
		cp.ToolCalls = slices.Clone(m.ToolCalls)
		cp.ToolsUsed = slices.Clone(m.ToolsUsed)
		cp.Tags = slices.Clone(m.Tags)
		if m.ReplyTo != "" {
			cp.ReplyTo = idMap[m.ReplyTo]
		}
		idMap[m.ID] = cp.ID
		copied = append(copied, &cp)
		if m.ID == id {
			break
		}
	}
	previous := a.data
	previousBranch := src.ActiveBranch
	a.data.Messages = append(a.data.Messages, copied...)
	src.ActiveBranch = branch
	if err := a.saveLocked(); err != nil {
		a.data = previous
		src.ActiveBranch = previousBranch
		return nil, err
	}
	return map[string]any{"branchId": branch, "roomId": src.ID}, nil
}

// switchBranchLocked mengganti branch aktif satu ruang (fitur 14).
func (a *App) switchBranchLocked(roomID, branchID string) (any, error) {
	r := a.data.findRoom(roomID)
	if r == nil {
		return nil, problem(404, "Ruang tidak ditemukan.")
	}
	branchID = strings.TrimSpace(branchID)
	if branchID == "" {
		branchID = "main"
	}
	if branchID != "main" {
		found := false
		for _, m := range a.data.Messages {
			if m.RoomID == r.ID && m.branchID() == branchID {
				found = true
				break
			}
		}
		if !found {
			return nil, problem(404, "Branch tidak ditemukan.")
		}
	}
	previous := r.ActiveBranch
	r.ActiveBranch = branchID
	if err := a.saveLocked(); err != nil {
		r.ActiveBranch = previous
		return nil, err
	}
	return map[string]any{"roomId": r.ID, "branchId": branchID}, nil
}

// tagsMessageLocked memasang tag pada pesan (fitur 17): maks 5 tag,
// tiap tag maks 30 karakter, tanpa duplikat.
func (a *App) tagsMessageLocked(id string, tags []string) (*message, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	if len(tags) > 5 {
		return nil, problem(400, "Maksimal 5 tag per pesan.")
	}
	cleaned := []string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if jsLength(tag) > 30 || strings.ContainsAny(tag, "\x00\r\n") {
			return nil, problem(400, "Tag maksimal 30 karakter tanpa baris baru.")
		}
		if seen[strings.ToLower(tag)] {
			continue
		}
		seen[strings.ToLower(tag)] = true
		cleaned = append(cleaned, a.redactLocked(tag))
	}
	previous := msg.Tags
	msg.Tags = cleaned
	if err := a.saveLocked(); err != nil {
		msg.Tags = previous
		return nil, err
	}
	return msg, nil
}

func (a *App) deleteMessageLocked(id string) error {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	if msg.Status == "typing" || msg.Status == "waiting" {
		return problem(409, "Pesan sedang diproses dan belum bisa dihapus.")
	}
	previousMessages, previousTask := a.data.Messages, a.data.Task
	kept := make([]*message, 0, len(a.data.Messages))
	for _, m := range a.data.Messages {
		if m.ID != id {
			kept = append(kept, m)
		}
	}
	a.data.Messages = kept
	// Bersihkan status tugas aktif bila tidak ada pesan tugas tersisa.
	if a.data.Task != nil {
		remaining := false
		for _, m := range a.data.Messages {
			if m.JobID == a.data.Task.JobID {
				remaining = true
				break
			}
		}
		if !remaining {
			a.data.Task = nil
		}
	}
	if err := a.saveLocked(); err != nil {
		a.data.Messages, a.data.Task = previousMessages, previousTask
		return err
	}
	return nil
}

func (a *App) reactMessageLocked(id, emoji string) (*message, error) {
	msg := a.findMessageLocked(id)
	if msg == nil {
		return nil, problem(404, "Pesan tidak ditemukan atau sudah dihapus.")
	}
	allowed := false
	for _, candidate := range reactionEmojis {
		if candidate == emoji {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, problem(400, "Reaksi harus salah satu dari 👍 ❤️ 😂 😮 😢 🔥.")
	}
	found := -1
	for i, r := range msg.Reactions {
		if r.Emoji == emoji && r.ByOwner {
			found = i
			break
		}
	}
	previousReactions := msg.Reactions
	msg.Reactions = slices.Clone(msg.Reactions)
	if found >= 0 {
		msg.Reactions = append(msg.Reactions[:found], msg.Reactions[found+1:]...)
	} else {
		msg.Reactions = append(msg.Reactions, reaction{Emoji: emoji, Count: 1, ByOwner: true})
	}
	if err := a.saveLocked(); err != nil {
		msg.Reactions = previousReactions
		return nil, err
	}
	return msg, nil
}

// uploadImage stores an owner-supplied picture for inline chat display.
func (a *App) uploadImage(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	r.Body = http.MaxBytesReader(w, r.Body, avatarLimit+64*1024)
	if err := r.ParseMultipartForm(avatarLimit + 64*1024); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return 0, nil, problem(413, "Ukuran gambar maksimal 2 MB.")
		}
		return 0, nil, problem(400, "Unggahan gambar harus berupa multipart yang valid.")
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File["image"]) != 1 {
		return 0, nil, problem(400, "Pilih satu file gambar untuk diunggah.")
	}
	file, err := r.MultipartForm.File["image"][0].Open()
	if err != nil {
		return 0, nil, problem(400, "Pilih file gambar untuk diunggah.")
	}
	defer file.Close()
	raw, large, err := limitedRead(file, avatarLimit)
	if large {
		return 0, nil, problem(413, "Ukuran gambar maksimal 2 MB.")
	}
	if err != nil {
		return 0, nil, err
	}
	path, err := a.saveImage(raw, "images")
	if err != nil {
		return 0, nil, err
	}
	return 200, mustJSON(map[string]string{"imageUrl": path}), nil
}
