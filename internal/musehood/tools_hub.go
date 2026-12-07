package musehood

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
)

// --- Tool hub (fitur omp 8): pesan antar-kursi + proses latar ---
//
// hub_message menyisipkan pesan ke ruang saat ini yang ditujukan ke
// kursi lain (menjadi bagian konteks ruang, terlihat oleh kursi tujuan
// pada giliran berikutnya). hub_processes mendaftar proses latar yang
// hidup dari registri terpusat: dev server run_server, sesi eval, sesi
// debug, dan browser CDP. hub_stop menghentikan proses berdasarkan id
// ("server:<proyek>", "eval:<kunci>", "debug:<kunci>", "browser");
// semua panggilan tercatat di audit log tool seperti tool lain.

func (a *App) toolHubMessage(ctx context.Context, s seat, arg string) string {
	target, body, found := strings.Cut(arg, "\n")
	target = strings.TrimSpace(target)
	body = strings.TrimSpace(body)
	if !found || target == "" || body == "" {
		return "Error: format hub_message — baris pertama kode kursi tujuan, baris berikutnya isi pesan."
	}
	body = truncateRunes(body, 4000)
	info := toolRunInfoFrom(ctx)
	if info.RoomID == "" {
		return "Error: hub_message hanya bisa dipakai di dalam ruang."
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	room := a.data.findRoom(info.RoomID)
	if room == nil {
		return "Error: ruang tidak ditemukan."
	}
	targetSeat := a.data.findSeat(target)
	if targetSeat == nil {
		return fmt.Sprintf("Error: kursi %q tidak ditemukan.", target)
	}
	if targetSeat.Code == s.Code {
		return "Error: tidak bisa mengirim pesan hub ke kursi sendiri."
	}
	text := fmt.Sprintf("[hub → %s (%s)] %s", targetSeat.Name, targetSeat.Code, body)
	a.data.Messages = append(a.data.Messages, &message{
		ID: uuid(), CreatedAt: now(), AuthorType: "seat", Seat: s.Code,
		JobID: info.JobID, Text: text, Status: "completed",
		RoomID: room.ID, BranchID: room.activeBranch(),
	})
	// Antrean persisten: pesan juga dicatat di data.HubMessages agar
	// tahan restart dan bisa dibaca kursi tujuan lewat hub_inbox.
	a.data.HubMessages = append(a.data.HubMessages, hubMessageRecord{
		ID: uuid(), FromSeat: s.Code, ToSeat: targetSeat.Code,
		RoomID: room.ID, Text: body, CreatedAt: now(),
	})
	if len(a.data.HubMessages) > maxHubMessages {
		a.data.HubMessages = a.data.HubMessages[len(a.data.HubMessages)-maxHubMessages:]
	}
	if err := a.saveLocked(); err != nil {
		return "Error: gagal menyimpan pesan hub."
	}
	return fmt.Sprintf("Pesan terkirim ke %s (%s) di ruang ini; kursi tujuan akan membacanya pada giliran berikutnya.", targetSeat.Name, targetSeat.Code)
}

const maxHubMessages = 200
const maxHubDelegations = 100

// toolHubInbox membaca pesan antrean hub yang belum terkirim untuk
// kursi pemanggil dan menandainya terkirim.
func (a *App) toolHubInbox(s seat) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var lines []string
	changed := false
	for i := range a.data.HubMessages {
		m := &a.data.HubMessages[i]
		if m.ToSeat != s.Code || m.Delivered {
			continue
		}
		m.Delivered = true
		changed = true
		from := m.FromSeat
		if seat := a.data.findSeat(m.FromSeat); seat != nil {
			from = seat.Name + " (" + seat.Code + ")"
		}
		lines = append(lines, fmt.Sprintf("- [%s] dari %s: %s", m.CreatedAt, from, m.Text))
	}
	if changed {
		if err := a.saveLocked(); err != nil {
			return "Error: gagal menyimpan status antrean hub."
		}
	}
	if len(lines) == 0 {
		return "Tidak ada pesan hub baru untuk kursimu."
	}
	return truncateToolResult("Pesan hub untukmu:\n" + strings.Join(lines, "\n"))
}

// toolHubDelegate mendelegasikan sub-tugas ke kursi lain: delegasi
// dicatat persisten, dijalankan di latar lewat gateway kursi tujuan,
// hasilnya bisa dicek dengan hub_delegation dan juga diposting
// sebagai pesan ruang dari kursi tujuan.
func (a *App) toolHubDelegate(ctx context.Context, s seat, arg string) string {
	target, task, found := strings.Cut(arg, "\n")
	target = strings.TrimSpace(target)
	task = strings.TrimSpace(task)
	if !found || target == "" || task == "" {
		return "Error: format hub_delegate — baris pertama kode kursi tujuan, baris berikutnya sub-tugas."
	}
	task = truncateRunes(task, 4000)
	info := toolRunInfoFrom(ctx)
	if info.RoomID == "" {
		return "Error: hub_delegate hanya bisa dipakai di dalam ruang."
	}
	a.mu.Lock()
	room := a.data.findRoom(info.RoomID)
	if room == nil {
		a.mu.Unlock()
		return "Error: ruang tidak ditemukan."
	}
	targetSeat := a.data.findSeat(target)
	if targetSeat == nil {
		a.mu.Unlock()
		return fmt.Sprintf("Error: kursi %q tidak ditemukan.", target)
	}
	if targetSeat.Code == s.Code {
		a.mu.Unlock()
		return "Error: tidak bisa mendelegasikan ke kursi sendiri."
	}
	delegation := hubDelegation{
		ID: uuid(), FromSeat: s.Code, ToSeat: targetSeat.Code,
		RoomID: room.ID, Task: task, Status: "pending", CreatedAt: now(),
	}
	a.data.Delegations = append(a.data.Delegations, delegation)
	if len(a.data.Delegations) > maxHubDelegations {
		a.data.Delegations = a.data.Delegations[len(a.data.Delegations)-maxHubDelegations:]
	}
	if err := a.saveLocked(); err != nil {
		a.mu.Unlock()
		return "Error: gagal menyimpan delegasi."
	}
	a.mu.Unlock()
	a.wg.Go(func() { a.runHubDelegation(delegation.ID) })
	return fmt.Sprintf("Delegasi %s dibuat untuk %s (%s). Cek hasilnya dengan hub_delegation %s.", delegation.ID, targetSeat.Name, targetSeat.Code, delegation.ID)
}

// runHubDelegation menjalankan satu delegasi: memanggil gateway kursi
// tujuan dengan sub-tugas, lalu menyimpan hasil/error dan memposting
// pesan ruang dari kursi tujuan.
func (a *App) runHubDelegation(id string) {
	a.mu.Lock()
	var delegation *hubDelegation
	for i := range a.data.Delegations {
		if a.data.Delegations[i].ID == id {
			delegation = &a.data.Delegations[i]
			break
		}
	}
	if delegation == nil {
		a.mu.Unlock()
		return
	}
	delegation.Status = "running"
	member := a.data.findSeat(delegation.ToSeat)
	var memberCopy seat
	cfg := a.data.Settings
	var resolveErr error
	if member != nil {
		memberCopy = *member
		if model := memberCopy.modelForTask("chat"); model != "" {
			var resolved string
			cfg, resolved, resolveErr = a.data.resolveModelProviderLocked(cfg, model)
			if resolveErr == nil {
				memberCopy.Model = &resolved
			}
		}
	}
	task := delegation.Task
	fromSeat := delegation.FromSeat
	roomID := delegation.RoomID
	dataCopy := a.data
	if err := a.saveLocked(); err != nil {
		slog.Error("delegasi hub: gagal menyimpan status running", "id", id, "error", err)
	}
	a.mu.Unlock()

	finish := func(result, errText string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.closed {
			return
		}
		for i := range a.data.Delegations {
			if a.data.Delegations[i].ID != id {
				continue
			}
			d := &a.data.Delegations[i]
			d.FinishedAt = now()
			if errText != "" {
				d.Status = "failed"
				d.Error = a.redactLocked(errText)
			} else {
				d.Status = "done"
				d.Result = a.redactLocked(result)
			}
			break
		}
		if room := a.data.findRoom(roomID); room != nil {
			text := result
			status := "completed"
			if errText != "" {
				text = "Delegasi gagal: " + errText
				status = "error"
			}
			a.data.Messages = append(a.data.Messages, &message{
				ID: uuid(), CreatedAt: now(), AuthorType: "seat", Seat: memberCopy.Code,
				Text:   a.redactLocked(fmt.Sprintf("[delegasi untuk %s] %s", fromSeat, text)),
				Status: status, RoomID: room.ID, BranchID: room.activeBranch(),
			})
		}
		if err := a.saveLocked(); err != nil {
			slog.Error("delegasi hub: gagal menyimpan hasil", "id", id, "error", err)
		}
	}

	if member == nil {
		finish("", "Kursi tujuan delegasi tidak ditemukan.")
		return
	}
	if resolveErr != nil {
		finish("", resolveErr.Error())
		return
	}
	if memberCopy.Provider != "gateway" {
		finish("", "Kursi antrean Muse tidak dapat menjalankan delegasi.")
		return
	}
	history := []gatewayMessage{
		{"system", a.systemPrompt(memberCopy, dataCopy)},
		{"user", "Sub-tugas delegasi dari kursi " + fromSeat + ":\n\n" + task},
	}
	for k := range history {
		a.mu.Lock()
		history[k].Content = a.redactLocked(history[k].Content)
		a.mu.Unlock()
	}
	reply, err := a.chat(a.ctx, cfg, memberCopy, history)
	if err != nil {
		a.mu.Lock()
		errText := a.redactLocked(publicError(err))
		a.mu.Unlock()
		finish("", errText)
		return
	}
	finish(strings.TrimSpace(reply), "")
}

// toolHubDelegation membaca status/hasil satu delegasi (atau daftar
// delegasi terakhir bila argumen kosong).
func (a *App) toolHubDelegation(arg string) string {
	id := strings.TrimSpace(arg)
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == "" {
		if len(a.data.Delegations) == 0 {
			return "Belum ada delegasi."
		}
		var lines []string
		start := len(a.data.Delegations) - 10
		if start < 0 {
			start = 0
		}
		for _, d := range a.data.Delegations[start:] {
			lines = append(lines, fmt.Sprintf("- %s: %s -> %s [%s] %s", d.ID, d.FromSeat, d.ToSeat, d.Status, truncateRunes(d.Task, 60)))
		}
		return truncateToolResult("Delegasi terakhir:\n" + strings.Join(lines, "\n"))
	}
	for _, d := range a.data.Delegations {
		if d.ID != id {
			continue
		}
		switch d.Status {
		case "done":
			return truncateToolResult(fmt.Sprintf("Delegasi %s selesai (%s -> %s).\nHasil:\n%s", d.ID, d.FromSeat, d.ToSeat, d.Result))
		case "failed":
			return fmt.Sprintf("Delegasi %s gagal (%s -> %s): %s", d.ID, d.FromSeat, d.ToSeat, d.Error)
		default:
			return fmt.Sprintf("Delegasi %s masih %s (%s -> %s).", d.ID, d.Status, d.FromSeat, d.ToSeat)
		}
	}
	return fmt.Sprintf("Error: delegasi %q tidak ditemukan.", id)
}

// hubProcessIDs mengembalikan id semua proses latar yang hidup.
func (a *App) hubProcessIDs() []string {
	var ids []string
	a.serverMu.Lock()
	for project, server := range a.servers {
		if server.running() {
			ids = append(ids, fmt.Sprintf("server:%s (port %d, sejak %s)", project, server.port, server.startedAt.Format("15:04:05")))
		}
	}
	a.serverMu.Unlock()
	ids = append(ids, evalSessionList()...)
	ids = append(ids, debugSessionList()...)
	if cdpBrowserAlive() {
		ids = append(ids, "browser (Chromium CDP)")
	}
	slices.Sort(ids)
	return ids
}

func (a *App) toolHubProcesses() string {
	ids := a.hubProcessIDs()
	if len(ids) == 0 {
		return "Tidak ada proses latar yang hidup."
	}
	var out strings.Builder
	out.WriteString("Proses latar yang hidup:\n")
	for _, id := range ids {
		out.WriteString("- " + id + "\n")
	}
	return strings.TrimSpace(out.String())
}

func (a *App) toolHubStop(arg string) string {
	id := strings.TrimSpace(arg)
	// Buang keterangan dalam kurung dari hub_processes.
	if idx := strings.Index(id, " ("); idx >= 0 {
		id = id[:idx]
	}
	switch {
	case id == "browser":
		if stopCDPBrowser() {
			return "Browser CDP dihentikan."
		}
		return "Browser CDP tidak sedang berjalan."
	case strings.HasPrefix(id, "server:"):
		project := strings.TrimPrefix(id, "server:")
		a.serverMu.Lock()
		server, ok := a.servers[project]
		if ok {
			delete(a.servers, project)
		}
		a.serverMu.Unlock()
		if !ok {
			return fmt.Sprintf("Server proyek %q tidak ditemukan.", project)
		}
		server.stop()
		return fmt.Sprintf("Server proyek %q dihentikan.", project)
	case strings.HasPrefix(id, "eval:"):
		if stopEvalSession(strings.TrimPrefix(id, "eval:")) {
			return "Sesi eval dihentikan."
		}
		return "Sesi eval tidak ditemukan."
	case strings.HasPrefix(id, "debug:"):
		if stopDebugSession(strings.TrimPrefix(id, "debug:")) {
			return "Sesi debug dihentikan."
		}
		return "Sesi debug tidak ditemukan."
	default:
		return "Error: format hub_stop — id proses dari hub_processes (server:<proyek>, eval:<kunci>, debug:<kunci>, browser)."
	}
}
