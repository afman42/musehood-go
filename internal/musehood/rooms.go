package musehood

import (
	"regexp"
	"slices"
	"strings"
)

// --- Ruang (multi-room) ---

type roomInput struct {
	Name          *string   `json:"name"`
	SeatCodes     *[]string `json:"seatCodes"`
	SeatOrder     *[]string `json:"seatOrder"`
	Pinned        *bool     `json:"pinned"`
	Icon          *string   `json:"icon"`
	Color         *string   `json:"color"`
	DisabledTools *[]string `json:"disabledTools"`
	Goal          *string   `json:"goal"`
	PlanMode      *bool     `json:"planMode"`
	VibeMode      *bool     `json:"vibeMode"`
}

var roomColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// validateRoomIconColor memvalidasi ikon (maks 8 rune) dan warna
// (#rrggbb) ruang (fitur 19).
func validateRoomIconColor(icon, color string) error {
	if len([]rune(strings.TrimSpace(icon))) > 8 {
		return problem(400, "Ikon ruang maksimal 8 karakter.")
	}
	if color != "" && !roomColorPattern.MatchString(color) {
		return problem(400, "Warna ruang harus berformat #rrggbb.")
	}
	return nil
}

// validateRoomDisabledTools memvalidasi daftar tool nonaktif ruang
// (fitur 25).
func validateRoomDisabledTools(tools []string) ([]string, error) {
	if len(tools) > 60 {
		return nil, problem(400, "Terlalu banyak tool dinonaktifkan.")
	}
	out := []string{}
	for _, name := range tools {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !customToolNamePattern.MatchString(name) {
			return nil, problem(400, "Nama tool tidak valid.")
		}
		out = append(out, name)
	}
	return out, nil
}

func (a *App) roomViewsLocked() []map[string]any {
	views := []map[string]any{}
	for _, r := range a.data.Rooms {
		count := 0
		branchCounts := map[string]int{}
		branchOrder := []string{}
		for _, m := range a.data.Messages {
			if m.RoomID == r.ID {
				count++
				if branchCounts[m.branchID()] == 0 {
					branchOrder = append(branchOrder, m.branchID())
				}
				branchCounts[m.branchID()]++
			}
		}
		branches := make([]map[string]any, 0, len(branchOrder))
		for _, id := range branchOrder {
			branches = append(branches, map[string]any{"id": id, "messageCount": branchCounts[id]})
		}
		codes := r.SeatCodes
		if codes == nil {
			codes = []string{}
		}
		order := r.SeatOrder
		if order == nil {
			order = []string{}
		}
		participants := r.Participants
		if participants == nil {
			participants = []string{}
		}
		views = append(views, map[string]any{"id": r.ID, "name": r.Name, "createdAt": r.CreatedAt, "seatCodes": codes, "seatOrder": order, "messageCount": count, "active": r.ID == a.data.ActiveRoomID, "pinned": r.Pinned, "archived": r.Archived, "summary": r.Summary, "summaryCount": r.SummaryCount, "activeBranch": r.activeBranch(), "branches": branches, "icon": r.Icon, "color": r.Color, "disabledTools": r.DisabledTools, "participants": participants, "todos": roomTodosView(r), "checkpoints": roomCheckpointsView(r), "goal": r.Goal, "planMode": r.PlanMode, "vibeMode": r.VibeMode})
	}
	return views
}

func validateRoomName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || jsLength(name) > 80 || badName.MatchString(name) {
		return "", problem(400, "Nama ruang wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
	}
	return name, nil
}

func (a *App) validateSeatCodesLocked(codes []string) ([]string, error) {
	out := []string{}
	for _, code := range codes {
		if a.data.findSeat(code) == nil {
			return nil, problem(400, "Kode kursi ruang tidak dikenal: "+code)
		}
		if !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out, nil
}

func (a *App) createRoomLocked(input roomInput) (any, error) {
	if input.Name == nil {
		return nil, problem(400, "Nama ruang wajib diisi.")
	}
	name, err := validateRoomName(*input.Name)
	if err != nil {
		return nil, err
	}
	codes := []string{}
	if input.SeatCodes != nil {
		codes, err = a.validateSeatCodesLocked(*input.SeatCodes)
		if err != nil {
			return nil, err
		}
	}
	order := []string{}
	if input.SeatOrder != nil {
		order, err = a.validateSeatCodesLocked(*input.SeatOrder)
		if err != nil {
			return nil, err
		}
	}
	icon, color := "", ""
	if input.Icon != nil {
		icon = strings.TrimSpace(*input.Icon)
	}
	if input.Color != nil {
		color = strings.TrimSpace(*input.Color)
	}
	if err := validateRoomIconColor(icon, color); err != nil {
		return nil, err
	}
	disabledTools := []string{}
	if input.DisabledTools != nil {
		disabledTools, err = validateRoomDisabledTools(*input.DisabledTools)
		if err != nil {
			return nil, err
		}
	}
	r := room{ID: newRoomID(), Name: name, CreatedAt: now(), SeatCodes: codes, SeatOrder: order, Icon: icon, Color: color, DisabledTools: disabledTools}
	previous := a.data
	a.data.Rooms = append(a.data.Rooms, r)
	a.data.ActiveRoomID = r.ID
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return map[string]any{"rooms": a.roomViewsLocked(), "activeRoomId": a.data.ActiveRoomID}, nil
}

func (a *App) updateRoomLocked(id string, input roomInput) (any, error) {
	r := a.data.findRoom(id)
	if r == nil {
		return nil, problem(404, "Ruang tidak ditemukan.")
	}
	previous := a.data
	next := *r
	if input.Name != nil {
		name, err := validateRoomName(*input.Name)
		if err != nil {
			return nil, err
		}
		next.Name = name
	}
	if input.SeatCodes != nil {
		codes, err := a.validateSeatCodesLocked(*input.SeatCodes)
		if err != nil {
			return nil, err
		}
		next.SeatCodes = codes
	}
	if input.SeatOrder != nil {
		order, err := a.validateSeatCodesLocked(*input.SeatOrder)
		if err != nil {
			return nil, err
		}
		next.SeatOrder = order
	}
	if input.Pinned != nil {
		next.Pinned = *input.Pinned
	}
	if input.Icon != nil {
		next.Icon = strings.TrimSpace(*input.Icon)
	}
	if input.Color != nil {
		next.Color = strings.TrimSpace(*input.Color)
	}
	if err := validateRoomIconColor(next.Icon, next.Color); err != nil {
		return nil, err
	}
	if input.DisabledTools != nil {
		tools, err := validateRoomDisabledTools(*input.DisabledTools)
		if err != nil {
			return nil, err
		}
		next.DisabledTools = tools
	}
	if input.Goal != nil {
		goal := strings.TrimSpace(*input.Goal)
		if jsLength(goal) > 2000 || strings.Contains(goal, "\x00") {
			return nil, problem(400, "Objektif ruang maksimal 2000 karakter.")
		}
		next.Goal = goal
	}
	if input.PlanMode != nil {
		next.PlanMode = *input.PlanMode
	}
	if input.VibeMode != nil {
		next.VibeMode = *input.VibeMode
	}
	*r = next
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return map[string]any{"rooms": a.roomViewsLocked(), "activeRoomId": a.data.ActiveRoomID}, nil
}

func (a *App) activateRoomLocked(id string) (any, error) {
	r := a.data.findRoom(id)
	if r == nil {
		return nil, problem(404, "Ruang tidak ditemukan.")
	}
	previous := a.data
	a.data.ActiveRoomID = id
	// Mengaktifkan ruang arsip memulihkannya agar tetap terlihat di bilah ruang.
	r.Archived = false
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return a.stateLocked(), nil
}

// archiveRoomLocked mengarsipkan atau memulihkan ruang (fitur 18).
// Ruang aktif tidak dapat diarsipkan.
func (a *App) archiveRoomLocked(id string, archived bool) (any, error) {
	r := a.data.findRoom(id)
	if r == nil {
		return nil, problem(404, "Ruang tidak ditemukan.")
	}
	if archived && id == a.data.ActiveRoomID {
		return nil, problem(400, "Ruang aktif tidak dapat diarsipkan.")
	}
	previous := a.data
	r.Archived = archived
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return map[string]any{"rooms": a.roomViewsLocked(), "activeRoomId": a.data.ActiveRoomID}, nil
}

func (a *App) deleteRoomLocked(id string) (any, error) {
	if a.data.findRoom(id) == nil {
		return nil, problem(404, "Ruang tidak ditemukan.")
	}
	if len(a.data.Rooms) <= 1 {
		return nil, problem(400, "Ruang terakhir tidak dapat dihapus.")
	}
	previous := a.data
	queueIDs := map[string]bool{}
	for _, j := range a.data.Jobs {
		if j.RoomID != id {
			continue
		}
		if cancel, ok := a.running[j]; ok {
			cancel()
			delete(a.running, j)
		}
		// Propagasi abort (Book 1 opsi 3): subagent ruang ini ikut batal.
		a.cancelSubagentsOfLocked(j.RoomID)
		for _, s := range j.Steps {
			if s.QueueID != "" {
				queueIDs[s.QueueID] = true
			}
		}
	}
	rooms := make([]room, 0, len(a.data.Rooms)-1)
	for _, other := range a.data.Rooms {
		if other.ID != id {
			rooms = append(rooms, other)
		}
	}
	messages := make([]*message, 0, len(a.data.Messages))
	for _, m := range a.data.Messages {
		if m.RoomID != id {
			messages = append(messages, m)
		}
	}
	jobs := make([]*job, 0, len(a.data.Jobs))
	for _, j := range a.data.Jobs {
		if j.RoomID != id {
			jobs = append(jobs, j)
		}
	}
	a.data.Rooms = rooms
	a.data.Messages = messages
	a.data.Jobs = jobs
	if a.data.Task != nil && a.data.Task.RoomID == id {
		a.data.Task = nil
	}
	if a.data.ActiveRoomID == id {
		a.data.ActiveRoomID = rooms[0].ID
	}
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	if err := a.cancelQueueIDsLocked(queueIDs); err != nil {
		return nil, err
	}
	return map[string]any{"rooms": a.roomViewsLocked(), "activeRoomId": a.data.ActiveRoomID}, nil
}

// --- Preset kursi ---

func (a *App) createPresetLocked(name string) (any, error) {
	name = strings.TrimSpace(name)
	if name == "" || jsLength(name) > 80 || badName.MatchString(name) {
		return nil, problem(400, "Nama preset wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
	}
	p := seatPreset{ID: newPresetID(), Name: name, CreatedAt: now()}
	for _, s := range a.data.Seats {
		ps := presetSeat{Code: s.Code, Name: s.Name, Role: s.Role, Provider: s.Provider, Prompt: s.Prompt, FallbackModel: s.FallbackModel, FallbackModels: s.FallbackModels, DisabledTools: s.DisabledTools, Memory: s.Memory, Skills: s.Skills, RolePreset: s.RolePreset}
		if s.Model != nil {
			model := *s.Model
			ps.Model = &model
		}
		p.Seats = append(p.Seats, ps)
	}
	previous := a.data
	a.data.Presets = append(a.data.Presets, p)
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return p, nil
}

func (a *App) applyPresetLocked(id string) (any, error) {
	var preset *seatPreset
	for i := range a.data.Presets {
		if a.data.Presets[i].ID == id {
			preset = &a.data.Presets[i]
			break
		}
	}
	if preset == nil {
		return nil, problem(404, "Preset tidak ditemukan.")
	}
	next := a.data
	next.Seats = slices.Clone(next.Seats)
	applied := 0
	for _, ps := range preset.Seats {
		s := next.findSeat(ps.Code)
		if s == nil {
			continue
		}
		s.Name = ps.Name
		s.Role = ps.Role
		if ps.Provider == "muse" || ps.Provider == "gateway" {
			s.Provider = ps.Provider
		}
		if ps.Model != nil {
			model := *ps.Model
			s.Model = &model
		} else if s.Provider == "gateway" && s.Model == nil {
			s.Model = ptr("")
		}
		s.Prompt = ps.Prompt
		s.FallbackModel = ps.FallbackModel
		s.FallbackModels = ps.FallbackModels
		s.DisabledTools = ps.DisabledTools
		s.Memory = ps.Memory
		s.Skills = ps.Skills
		s.RolePreset = ps.RolePreset
		applied++
	}
	seen := map[string]bool{}
	for _, s := range next.Seats {
		name := strings.ToLower(s.Name)
		if seen[name] {
			return nil, problem(400, "Preset membuat nama kursi tidak unik; preset tidak diterapkan.")
		}
		seen[name] = true
	}
	if err := a.persistLocked(next); err != nil {
		return nil, err
	}
	a.data = next
	return map[string]any{"applied": applied, "state": a.stateLocked()}, nil
}

func (a *App) deletePresetLocked(id string) (any, error) {
	found := false
	kept := make([]seatPreset, 0, len(a.data.Presets))
	for _, p := range a.data.Presets {
		if p.ID == id {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return nil, problem(404, "Preset tidak ditemukan.")
	}
	previous := a.data
	a.data.Presets = kept
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

// --- Pencarian lintas ruang ---
