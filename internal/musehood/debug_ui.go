package musehood

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Panel Debug untuk UI (fitur #34): breakpoint, launch, step,
// variabel, dan watch lewat DAP/delve yang sama dengan tool
// debug_* kursi. Satu sesi per ruang, sama seperti tool.
// Launch menjalankan program target sebagai user server, jadi
// selalu lewat persetujuan pemilik seperti tool debug_launch.

func (a *App) debugUI(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	switch r.URL.Path {
	case "/api/debug/state":
		return a.debugStateEndpoint(r.Context(), r.URL.Query().Get("room"), r.URL.Query().Get("project"))
	case "/api/debug/launch":
		var body struct {
			Room    string `json:"room"`
			Project string `json:"project"`
			Program string `json:"program"`
			Args    string `json:"args"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugLaunchEndpoint(r.Context(), body.Room, body.Project, body.Program, body.Args)
	case "/api/debug/breakpoint":
		var body struct {
			Room      string `json:"room"`
			Project   string `json:"project"`
			File      string `json:"file"`
			Line      int    `json:"line"`
			Condition string `json:"condition"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugBreakpointEndpoint(r.Context(), body.Room, body.Project, body.File, body.Line, body.Condition)
	case "/api/debug/breakpoint/remove":
		var body struct {
			Room    string `json:"room"`
			Project string `json:"project"`
			File    string `json:"file"`
			Line    int    `json:"line"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugBreakpointRemoveEndpoint(body.Room, body.Project, body.File, body.Line)
	case "/api/debug/breakpoint/toggle":
		var body struct {
			Room    string `json:"room"`
			Project string `json:"project"`
			File    string `json:"file"`
			Line    int    `json:"line"`
			Enabled bool   `json:"enabled"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugBreakpointToggleEndpoint(body.Room, body.Project, body.File, body.Line, body.Enabled)
	case "/api/debug/step":
		var body struct {
			Room   string `json:"room"`
			Action string `json:"action"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugStepEndpoint(r.Context(), body.Room, body.Action)
	case "/api/debug/evaluate":
		var body struct {
			Room       string `json:"room"`
			Expression string `json:"expression"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugEvaluateEndpoint(body.Room, body.Expression)
	case "/api/debug/watch":
		var body struct {
			Room       string `json:"room"`
			Expression string `json:"expression"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugWatchEndpoint(body.Room, body.Expression)
	case "/api/debug/watch/remove":
		var body struct {
			Room       string `json:"room"`
			Expression string `json:"expression"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugWatchRemoveEndpoint(body.Room, body.Expression)
	case "/api/debug/stop":
		var body struct {
			Room string `json:"room"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.debugStopEndpoint(body.Room)
	}
	return 0, nil, problem(404, "Endpoint debug tidak ditemukan.")
}

// debugRoomOK memeriksa ruang ada (kosong = ruang aktif bawaan).
func (a *App) debugRoomOK(roomID string) (string, error) {
	if roomID == "" {
		roomID = defaultRoomID
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.findRoom(roomID) == nil {
		return "", problem(400, "Ruang tidak ditemukan: "+roomID)
	}
	return roomID, nil
}

func debugProjectName(project string) string {
	project = strings.TrimSpace(project)
	if project == "" {
		project = defaultProjectName
	}
	return project
}

func (a *App) debugStateEndpoint(ctx context.Context, roomID, project string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	project = debugProjectName(project)
	if session := debugSessionByKey(roomID); session != nil {
		return 200, mustJSON(session.snapshot()), nil
	}
	// Tanpa sesi: panel tetap menampilkan breakpoint tertunda.
	state := debugState{
		Active: false, Project: project,
		Stack: []debugFrame{}, Variables: []debugVariable{},
		Watches: []debugWatchResult{}, Breakpoints: []debugBreakpointJSON{},
	}
	for _, bp := range pendingBreakpointsFor(roomID, project) {
		state.Breakpoints = append(state.Breakpoints, debugBreakpointJSON{
			File: bp.Path, Line: bp.Line, Condition: bp.Condition,
			Enabled: !bp.Disabled, Verified: bp.Verified,
		})
	}
	// Tampilkan path relatif terhadap folder proyek bila bisa.
	if dir, err := a.ensureProject(project); err == nil {
		for i := range state.Breakpoints {
			state.Breakpoints[i].File = projectRel(dir, state.Breakpoints[i].File)
		}
	}
	return 200, mustJSON(state), nil
}

func (a *App) debugLaunchEndpoint(ctx context.Context, roomID, project, program, args string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	project = debugProjectName(project)
	program = strings.TrimSpace(program)
	if program == "" {
		program = "."
	}
	var programArgs []string
	if strings.TrimSpace(args) != "" {
		programArgs = strings.Fields(args)
	}
	if findDelve() == "" {
		return 0, nil, problem(400, debugMissingError)
	}
	// Pesan launch (termasuk penolakan persetujuan) dikembalikan
	// sebagai hasil, bukan error HTTP, agar panel menampilkannya.
	out := a.startDebugSession(ctx, seat{Code: "OWNER", Name: "Pemilik"}, roomID, project, program, programArgs)
	if strings.HasPrefix(out, "Error:") || strings.HasPrefix(out, "Program TIDAK dijalankan") {
		return 0, nil, problem(403, out)
	}
	if session := debugSessionByKey(roomID); session != nil {
		return 200, mustJSON(map[string]any{"message": out, "state": session.snapshot()}), nil
	}
	return 200, mustJSON(map[string]any{"message": out}), nil
}

func validDebugFile(file string) bool {
	return validGitFilePath(file)
}

func (a *App) debugBreakpointEndpoint(ctx context.Context, roomID, project, file string, line int, condition string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	project = debugProjectName(project)
	file = strings.TrimSpace(file)
	if !validDebugFile(file) {
		return 0, nil, problem(400, "Path file tidak valid.")
	}
	if line < 1 {
		return 0, nil, problem(400, "Nomor baris harus angka >= 1.")
	}
	condition = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(condition), "if "))
	if len(condition) > 500 {
		return 0, nil, problem(400, "Kondisi breakpoint maksimal 500 karakter.")
	}
	full, err := a.projectPath(project, file)
	if err != nil {
		return 0, nil, problem(400, err.Error())
	}
	bp := debugBreakpoint{Path: full, Line: line, Condition: condition}
	addPendingBreakpoint(roomID, project, bp)
	if session := debugSessionByKey(roomID); session != nil {
		session.mu.Lock()
		updated := false
		for i := range session.breakpoints {
			if session.breakpoints[i].Path == full && session.breakpoints[i].Line == line {
				session.breakpoints[i].Condition = condition
				session.breakpoints[i].Disabled = false
				updated = true
			}
		}
		if !updated {
			session.breakpoints = append(session.breakpoints, bp)
		}
		note := session.sendBreakpoints()
		session.mu.Unlock()
		a.logEvent(eventLogEntry{
			Kind: "debug", OK: boolPtr(true),
			Summary: fmt.Sprintf("breakpoint %s:%d di proyek %s", file, line, project),
			Detail:  map[string]any{"project": project, "file": file, "line": line},
		})
		return 200, mustJSON(map[string]any{"message": "Breakpoint " + file + ":" + strconv.Itoa(line) + " dipasang (" + note + ").", "state": session.snapshot()}), nil
	}
	return 200, mustJSON(map[string]any{"message": "Breakpoint " + file + ":" + strconv.Itoa(line) + " tercatat; akan dipasang saat sesi debug dimulai."}), nil
}

func (a *App) debugBreakpointRemoveEndpoint(roomID, project, file string, line int) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	project = debugProjectName(project)
	if !validDebugFile(strings.TrimSpace(file)) || line < 1 {
		return 0, nil, problem(400, "File atau baris breakpoint tidak valid.")
	}
	if !a.removeDebugBreakpoint(roomID, project, strings.TrimSpace(file), line) {
		return 0, nil, problem(404, "Breakpoint tidak ditemukan.")
	}
	return 200, mustJSON(map[string]any{"message": "Breakpoint dihapus."}), nil
}

func (a *App) debugBreakpointToggleEndpoint(roomID, project, file string, line int, enabled bool) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	project = debugProjectName(project)
	if !validDebugFile(strings.TrimSpace(file)) || line < 1 {
		return 0, nil, problem(400, "File atau baris breakpoint tidak valid.")
	}
	if !a.toggleDebugBreakpoint(roomID, project, strings.TrimSpace(file), line, enabled) {
		return 0, nil, problem(404, "Breakpoint tidak ditemukan.")
	}
	status := "diaktifkan"
	if !enabled {
		status = "dinonaktifkan"
	}
	return 200, mustJSON(map[string]any{"message": "Breakpoint " + status + "."}), nil
}

func (a *App) debugStepEndpoint(ctx context.Context, roomID, action string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	session := debugSessionByKey(roomID)
	if session == nil {
		return 0, nil, problem(400, "Belum ada sesi debug; jalankan debug dulu.")
	}
	action = strings.TrimSpace(action)
	if action != "continue" && action != "next" && action != "stepIn" && action != "stepOut" {
		return 0, nil, problem(400, "Aksi langkah harus continue, next, stepIn, atau stepOut.")
	}
	out := session.step(action)
	if strings.HasPrefix(out, "Error:") {
		return 0, nil, problem(500, out)
	}
	return 200, mustJSON(map[string]any{"message": out, "state": session.snapshot()}), nil
}

func (a *App) debugEvaluateEndpoint(roomID, expr string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	expr = strings.TrimSpace(expr)
	if expr == "" || len(expr) > 500 {
		return 0, nil, problem(400, "Ekspresi watch wajib diisi (maks 500 karakter).")
	}
	session := debugSessionByKey(roomID)
	if session == nil {
		return 0, nil, problem(400, "Belum ada sesi debug; jalankan debug dulu.")
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if !session.stopped {
		return 0, nil, problem(400, "Program sedang berjalan (tidak berhenti); lanjutkan sampai breakpoint dulu.")
	}
	frames, topFrameID, err := session.stackFramesLocked()
	if err != nil || topFrameID == 0 {
		_ = frames
		return 0, nil, problem(500, "Stack trace gagal dibaca.")
	}
	value, err := session.evaluateLocked(expr, topFrameID)
	if err != nil {
		return 200, mustJSON(map[string]any{"expression": expr, "error": err.Error()}), nil
	}
	return 200, mustJSON(map[string]any{"expression": expr, "value": value}), nil
}

func (a *App) debugWatchEndpoint(roomID, expr string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	expr = strings.TrimSpace(expr)
	if expr == "" || len(expr) > 500 {
		return 0, nil, problem(400, "Ekspresi watch wajib diisi (maks 500 karakter).")
	}
	session := debugSessionByKey(roomID)
	if session == nil {
		return 0, nil, problem(400, "Belum ada sesi debug; jalankan debug dulu.")
	}
	session.mu.Lock()
	added := session.addWatchLocked(expr)
	session.mu.Unlock()
	if !added {
		return 0, nil, problem(400, "Ekspresi sudah ada di daftar watch.")
	}
	return 200, mustJSON(map[string]any{"message": "Watch ditambah.", "state": session.snapshot()}), nil
}

func (a *App) debugWatchRemoveEndpoint(roomID, expr string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	expr = strings.TrimSpace(expr)
	session := debugSessionByKey(roomID)
	if session == nil {
		return 0, nil, problem(400, "Belum ada sesi debug; jalankan debug dulu.")
	}
	session.mu.Lock()
	found := false
	kept := []string{}
	for _, w := range session.watches {
		if w == expr {
			found = true
			continue
		}
		kept = append(kept, w)
	}
	session.watches = kept
	session.mu.Unlock()
	if !found {
		return 0, nil, problem(404, "Watch tidak ditemukan.")
	}
	return 200, mustJSON(map[string]any{"message": "Watch dihapus.", "state": session.snapshot()}), nil
}

func (a *App) debugStopEndpoint(roomID string) (int, json.RawMessage, error) {
	roomID, err := a.debugRoomOK(roomID)
	if err != nil {
		return 0, nil, err
	}
	if !stopDebugSession(roomID) {
		return 200, mustJSON(map[string]any{"message": "Tidak ada sesi debug aktif."}), nil
	}
	a.logEvent(eventLogEntry{
		Kind: "debug", OK: boolPtr(true),
		Summary: "sesi debug dihentikan dari panel",
		Detail:  map[string]any{"room": roomID},
	})
	return 200, mustJSON(map[string]any{"message": "Sesi debug dihentikan."}), nil
}
