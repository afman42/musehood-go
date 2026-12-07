package musehood

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// --- Tool debug (fitur omp 4): client DAP minimal untuk delve ---
//
// Satu sesi debug per ruang: debug_launch menjalankan
// `dlv dap --listen=127.0.0.1:<port>` lalu client DAP berbicara
// Content-Length JSON-RPC di atas TCP: initialize → launch →
// (event initialized) setBreakpoints → configurationDone →
// continue/next/stepIn/stepOut → stackTrace/scopes/variables →
// disconnect. Tanpa delve terpasang, tool mengembalikan pesan jelas.
// Target debug adalah proyek Go (mode "debug" delve).

const (
	debugTimeout     = 30 * time.Second
	debugLaunchWait  = 120 * time.Second // build pertama delve bisa lambat
	debugMaxSessions = 4
)

const debugMissingError = "Error: delve (dlv) tidak ditemukan di server. Pasang dengan: go install github.com/go-delve/delve/cmd/dlv@latest (binary ke ~/.local/bin), lalu coba lagi."

type debugBreakpoint struct {
	Path string
	Line int
	// Condition adalah ekspresi bersyarat DAP (opsional): breakpoint
	// hanya berhenti bila ekspresi bernilai benar di program target.
	Condition string
	// Disabled true berarti breakpoint nonaktif: tidak dikirim
	// ke delve tapi tetap tercatat agar bisa diaktifkan lagi.
	// Nilai nol (aktif) disengaja agar literal lama tetap jalan.
	Disabled bool
	// Verified diisi dari respons setBreakpoints delve terakhir.
	Verified bool
}

type debugVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

type debugFrame struct {
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type debugWatchResult struct {
	Expression string `json:"expression"`
	Value      string `json:"value,omitempty"`
	Error      string `json:"error,omitempty"`
}

type debugBreakpointJSON struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Condition string `json:"condition,omitempty"`
	Enabled   bool   `json:"enabled"`
	Verified  bool   `json:"verified"`
}

type debugState struct {
	Active  bool   `json:"active"`
	Project string `json:"project"`
	Program string `json:"program"`
	Stopped bool   `json:"stopped"`
	// Exited true bila program sudah selesai (event terminated/exited).
	Exited      bool                  `json:"exited"`
	File        string                `json:"file,omitempty"`
	Line        int                   `json:"line,omitempty"`
	Function    string                `json:"function,omitempty"`
	Stack       []debugFrame          `json:"stack"`
	Variables   []debugVariable       `json:"variables"`
	Watches     []debugWatchResult    `json:"watches"`
	Breakpoints []debugBreakpointJSON `json:"breakpoints"`
	Message     string                `json:"message,omitempty"`
}

type debugSession struct {
	key         string
	project     string
	projectDir  string
	program     string
	cmd         *exec.Cmd
	conn        net.Conn
	reader      *bufio.Reader
	seq         int
	mu          sync.Mutex
	breakpoints []debugBreakpoint
	watches     []string
	stopped     bool
	threadID    int
	lastEvent   string
}

var (
	debugMu       sync.Mutex
	debugSessions = map[string]*debugSession{}
)

// debugPending menyimpan breakpoint yang dipasang sebelum sesi
// dimulai (panel bisa menambah breakpoint dulu, baru launch):
// kunci ruang, nilai per proyek.
type debugPendingEntry struct {
	Project string
	BP      debugBreakpoint
}

var (
	debugPendingMu sync.Mutex
	debugPending   = map[string][]debugPendingEntry{}
)

func findDelve() string {
	if path := strings.TrimSpace(os.Getenv("MUSEHOOD_DLV")); path != "" {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return resolveLocalBinary("dlv")
}

// --- Protokol DAP ---

func (s *debugSession) send(command string, arguments any) int {
	s.seq++
	payload := map[string]any{"seq": s.seq, "type": "request", "command": command}
	if arguments != nil {
		payload["arguments"] = arguments
	}
	raw, _ := json.Marshal(payload)
	_, _ = fmt.Fprintf(s.conn, "Content-Length: %d\r\n\r\n%s", len(raw), raw)
	return s.seq
}

func (s *debugSession) readMessage() (map[string]any, error) {
	length := 0
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			length, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}
	if length <= 0 || length > 32*1024*1024 {
		return nil, fmt.Errorf("Content-Length DAP tidak valid: %d", length)
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(s.reader, buf); err != nil {
		return nil, err
	}
	var msg map[string]any
	if err := json.Unmarshal(buf, &msg); err != nil {
		return nil, err
	}
	return msg, nil
}

// waitResponse menunggu respons untuk request_seq tertentu, sambil
// mencatat event yang lewat. Mengembalikan body respons.
func (s *debugSession) waitResponse(requestSeq int, timeout time.Duration) (map[string]any, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = s.conn.SetReadDeadline(deadline)
		msg, err := s.readMessage()
		if err != nil {
			return nil, err
		}
		s.noteMessage(msg)
		if msg["type"] == "response" {
			if rs, ok := msg["request_seq"].(float64); ok && int(rs) == requestSeq {
				if success, _ := msg["success"].(bool); !success {
					return nil, fmt.Errorf("DAP: %v", msg["message"])
				}
				body, _ := msg["body"].(map[string]any)
				return body, nil
			}
		}
	}
	return nil, fmt.Errorf("batas waktu menunggu respons DAP")
}

// waitStopped menunggu event stopped/terminated/exited.
func (s *debugSession) waitStopped(timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = s.conn.SetReadDeadline(deadline)
		msg, err := s.readMessage()
		if err != nil {
			return "koneksi DAP berakhir: " + err.Error()
		}
		s.noteMessage(msg)
		if msg["type"] == "event" {
			switch msg["event"] {
			case "stopped":
				return s.describeStop()
			case "terminated", "exited":
				s.stopped = false
				return "Program selesai (event " + fmt.Sprint(msg["event"]) + ")."
			}
		}
	}
	return "Masih berjalan (belum berhenti dalam batas waktu)."
}

func (s *debugSession) noteMessage(msg map[string]any) {
	if msg["type"] != "event" {
		return
	}
	event, _ := msg["event"].(string)
	s.lastEvent = event
	if event == "stopped" {
		s.stopped = true
		if body, ok := msg["body"].(map[string]any); ok {
			if tid, ok := body["threadId"].(float64); ok {
				s.threadID = int(tid)
			}
		}
	}
	if event == "continued" {
		s.stopped = false
	}
}

func (s *debugSession) describeStop() string {
	if s.threadID == 0 {
		s.threadID = 1
	}
	seq := s.send("stackTrace", map[string]any{"threadId": s.threadID, "startFrame": 0, "levels": 5})
	body, err := s.waitResponse(seq, 10*time.Second)
	if err != nil || body == nil {
		return "Program berhenti."
	}
	frames, _ := body["stackFrames"].([]any)
	if len(frames) == 0 {
		return "Program berhenti."
	}
	top, _ := frames[0].(map[string]any)
	source, _ := top["source"].(map[string]any)
	path, _ := source["path"].(string)
	line, _ := top["line"].(float64)
	name, _ := top["name"].(string)
	return fmt.Sprintf("Program berhenti di %s:%d (%s). Gunakan debug_inspect untuk variabel, debug_step untuk melanjutkan.", projectRel(s.projectDir, path), int(line), name)
}

// breakpointPoints mengubah daftar breakpoint satu berkas menjadi
// payload DAP SourceBreakpoint (dengan condition bila ada). Hanya
// breakpoint aktif yang dikirim; nonaktif tidak sampai ke delve.
func breakpointPoints(bps []debugBreakpoint) []map[string]any {
	points := make([]map[string]any, 0, len(bps))
	for _, bp := range bps {
		if bp.Disabled {
			continue
		}
		point := map[string]any{"line": bp.Line}
		if bp.Condition != "" {
			point["condition"] = bp.Condition
		}
		points = append(points, point)
	}
	return points
}

// pendingBreakpointsFor mengembalikan salinan breakpoint tertunda
// untuk ruang + proyek.
func pendingBreakpointsFor(roomID, project string) []debugBreakpoint {
	debugPendingMu.Lock()
	defer debugPendingMu.Unlock()
	var out []debugBreakpoint
	for _, entry := range debugPending[roomID] {
		if entry.Project == project {
			out = append(out, entry.BP)
		}
	}
	return out
}

func addPendingBreakpoint(roomID, project string, bp debugBreakpoint) {
	debugPendingMu.Lock()
	defer debugPendingMu.Unlock()
	entries := debugPending[roomID]
	for i, entry := range entries {
		if entry.Project == project && entry.BP.Path == bp.Path && entry.BP.Line == bp.Line {
			entries[i].BP.Condition = bp.Condition
			entries[i].BP.Disabled = false
			return
		}
	}
	debugPending[roomID] = append(entries, debugPendingEntry{Project: project, BP: bp})
}

func removePendingBreakpoint(roomID, project, path string, line int) bool {
	debugPendingMu.Lock()
	defer debugPendingMu.Unlock()
	entries := debugPending[roomID]
	for i, entry := range entries {
		if entry.Project == project && entry.BP.Path == path && entry.BP.Line == line {
			debugPending[roomID] = append(entries[:i], entries[i+1:]...)
			return true
		}
	}
	return false
}

func togglePendingBreakpoint(roomID, project, path string, line int, enabled bool) bool {
	debugPendingMu.Lock()
	defer debugPendingMu.Unlock()
	for i, entry := range debugPending[roomID] {
		if entry.Project == project && entry.BP.Path == path && entry.BP.Line == line {
			debugPending[roomID][i].BP.Disabled = !enabled
			return true
		}
	}
	return false
}

// breakpointJSON mengubah breakpoint sesi menjadi bentuk API/panel.
func breakpointJSON(s *debugSession, bp debugBreakpoint) debugBreakpointJSON {
	return debugBreakpointJSON{
		File:      projectRel(s.projectDir, bp.Path),
		Line:      bp.Line,
		Condition: bp.Condition,
		Enabled:   !bp.Disabled,
		Verified:  bp.Verified,
	}
}

// queueBreakpointRequests mengirim setBreakpoints per berkas tanpa
// menunggu respons (dipakai handshake launch); mengembalikan peta
// seq → path berkas agar responsnya bisa menandai Verified.
func (s *debugSession) queueBreakpointRequests() map[int]string {
	byFile := map[string][]debugBreakpoint{}
	for _, bp := range s.breakpoints {
		byFile[bp.Path] = append(byFile[bp.Path], bp)
	}
	seqs := map[int]string{}
	for path, bps := range byFile {
		seqs[s.send("setBreakpoints", map[string]any{
			"source":      map[string]any{"path": path},
			"breakpoints": breakpointPoints(bps),
		})] = path
	}
	return seqs
}

// markVerifiedLocked menandai breakpoint aktif satu berkas dari
// daftar respons setBreakpoints delve (pemanggil memegang s.mu).
func (s *debugSession) markVerifiedLocked(path string, list []any) {
	j := 0
	for i := range s.breakpoints {
		if s.breakpoints[i].Path != path {
			continue
		}
		if s.breakpoints[i].Disabled {
			s.breakpoints[i].Verified = false
			continue
		}
		if j < len(list) {
			if bp, ok := list[j].(map[string]any); ok {
				s.breakpoints[i].Verified, _ = bp["verified"].(bool)
			}
		}
		j++
	}
}

func (s *debugSession) sendBreakpoints() string {
	if len(s.breakpoints) == 0 {
		return ""
	}
	// Indeks breakpoint per berkas, agar flag Verified dari respons
	// delve bisa ditulis kembali ke entri yang tepat.
	byFile := map[string][]int{}
	for i, bp := range s.breakpoints {
		byFile[bp.Path] = append(byFile[bp.Path], i)
	}
	var notes []string
	for path, idxs := range byFile {
		bps := make([]debugBreakpoint, 0, len(idxs))
		for _, i := range idxs {
			bps = append(bps, s.breakpoints[i])
		}
		seq := s.send("setBreakpoints", map[string]any{
			"source":      map[string]any{"path": path},
			"breakpoints": breakpointPoints(bps),
		})
		body, err := s.waitResponse(seq, 10*time.Second)
		if err != nil {
			notes = append(notes, "setBreakpoints gagal: "+err.Error())
			continue
		}
		verified := 0
		enabled := 0
		if body != nil {
			if list, ok := body["breakpoints"].([]any); ok {
				s.markVerifiedLocked(path, list)
			}
		}
		for _, i := range idxs {
			if !s.breakpoints[i].Disabled {
				enabled++
				if s.breakpoints[i].Verified {
					verified++
				}
			}
		}
		notes = append(notes, fmt.Sprintf("%s: %d/%d breakpoint terverifikasi", projectRel(s.projectDir, path), verified, enabled))
	}
	return strings.Join(notes, "; ")
}

// removeBreakpointLocked menghapus breakpoint dari sesi (pemanggil
// memegang s.mu) lalu mengirim ulang daftar ke delve.
func (s *debugSession) removeBreakpointLocked(path string, line int) bool {
	found := false
	kept := s.breakpoints[:0]
	for _, bp := range s.breakpoints {
		if bp.Path == path && bp.Line == line {
			found = true
			continue
		}
		kept = append(kept, bp)
	}
	if !found {
		return false
	}
	s.breakpoints = kept
	s.sendBreakpoints()
	return true
}

// toggleBreakpointLocked mengubah status aktif breakpoint di sesi
// (pemanggil memegang s.mu) lalu mengirim ulang daftar ke delve.
func (s *debugSession) toggleBreakpointLocked(path string, line int, enabled bool) bool {
	found := false
	for i := range s.breakpoints {
		if s.breakpoints[i].Path == path && s.breakpoints[i].Line == line {
			s.breakpoints[i].Disabled = !enabled
			found = true
		}
	}
	if !found {
		return false
	}
	s.sendBreakpoints()
	return true
}

func (s *debugSession) stop() {
	// Tutup koneksi dulu agar operasi yang sedang berjalan (memegang
	// s.mu dan menunggu respons) segera error dan melepas kunci;
	// sebelumnya stop() menulis/membaca koneksi + seq tanpa s.mu
	// sehingga berlomba dengan operasi lain (bug ronde 2). Proses
	// delve dibunuh langsung; jabat tangan disconnect tidak lagi
	// dikirim karena koneksi sudah tertutup.
	if s.conn != nil {
		_ = s.conn.Close()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		go func() { _ = s.cmd.Wait() }()
	}
}

func debugSessionFor(ctx context.Context) *debugSession {
	info := toolRunInfoFrom(ctx)
	key := info.RoomID
	debugMu.Lock()
	defer debugMu.Unlock()
	return debugSessions[key]
}

// --- Tool ---

func (a *App) toolDebugLaunch(ctx context.Context, s seat, arg string) string {
	project, rest := parseProjectArg(arg)
	lines := strings.Split(rest, "\n")
	program := strings.TrimSpace(lines[0])
	if program == "" {
		program = "."
	}
	var programArgs []string
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		programArgs = strings.Fields(lines[1])
	}
	info := toolRunInfoFrom(ctx)
	return a.startDebugSession(ctx, s, info.RoomID, project, program, programArgs)
}

// startDebugSession menjalankan delve + handshake DAP untuk satu
// ruang. Dipakai tool debug_launch kursi dan panel Debug UI
// (pemilik sudah di depan layar saat memakai panel, jadi panel
// memakai kursi OWNER untuk persetujuan yang sama).
func (a *App) startDebugSession(ctx context.Context, s seat, roomID, project, program string, programArgs []string) string {
	dlv := findDelve()
	if dlv == "" {
		return debugMissingError
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	programPath := program
	if !filepath.IsAbs(programPath) {
		programPath = filepath.Join(dir, program)
	}
	if !withinDir(dir, programPath) {
		return "Error: program harus di dalam folder proyek."
	}
	// Delve selalu berjalan langsung sebagai user server (tidak
	// pernah di dalam bwrap) dan menjalankan program target, jadi
	// persetujuan pemilik wajib di kedua mode.
	if !a.requestApproval(ctx, s, "code", "debug", "debug "+program+" di proyek "+project) {
		return fmt.Sprintf("Program TIDAK dijalankan: debug_launch menjalankan program sebagai user server dan pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
	}
	key := roomID

	// Sesi lama di ruang yang sama TIDAK dihentikan dulu: launch baru
	// yang gagal tidak boleh membunuh sesi yang sedang bekerja.
	// Penggantian terjadi sesudah handshake berhasil (di bawah).
	debugMu.Lock()
	_, replacing := debugSessions[key]
	if !replacing && len(debugSessions) >= debugMaxSessions {
		debugMu.Unlock()
		return fmt.Sprintf("Error: batas %d sesi debug tercapai; hentikan sesi lain dengan debug_stop/hub_stop.", debugMaxSessions)
	}
	debugMu.Unlock()

	// Port bebas untuk server DAP delve.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "Error: tidak bisa membuka port DAP: " + err.Error()
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	cmd := exec.Command(dlv, "dap", "--listen=127.0.0.1:"+strconv.Itoa(port))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME=/tmp", "GOCACHE="+filepath.Join(a.dir, "gocache-debug"))
	if err := cmd.Start(); err != nil {
		return "Error: gagal menjalankan delve: " + err.Error()
	}
	var conn net.Conn
	for i := 0; i < 50; i++ {
		conn, err = net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if conn == nil {
		_ = cmd.Process.Kill()
		return "Error: server DAP delve tidak merespons."
	}
	session := &debugSession{
		key: key, project: project, projectDir: dir, program: program,
		cmd: cmd, conn: conn, reader: bufio.NewReader(conn),
		// Breakpoint yang dipasang sebelum launch (panel/tool) ikut
		// dipasang saat handshake.
		breakpoints: pendingBreakpointsFor(key, project),
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	// Kegagalan handshake tidak boleh meninggalkan sesi zombie
	// (proses delve hidup, sesi tak bisa dipakai): bunuh prosesnya.
	// Sesi lama di peta tidak disentuh sampai launch ini berhasil.
	cleanup := func() {
		_ = conn.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			go func() { _ = cmd.Wait() }()
		}
	}
	seq := session.send("initialize", map[string]any{
		"adapterID": "go", "pathFormat": "path",
		"linesStartAt1": true, "columnsStartAt1": true,
	})
	if _, err := session.waitResponse(seq, 10*time.Second); err != nil {
		cleanup()
		return "Error: inisialisasi DAP gagal: " + err.Error()
	}
	launchArgs := map[string]any{
		"mode": "debug", "program": programPath, "cwd": dir,
		"stopOnEntry": true,
	}
	if len(programArgs) > 0 {
		launchArgs["args"] = programArgs
	}
	launchSeq := session.send("launch", launchArgs)
	// Satu loop untuk seluruh handshake: event initialized ->
	// setBreakpoints -> configurationDone -> respons launch. Semua
	// respons dicocokkan berdasarkan request_seq agar tidak ada yang
	// tertelan menunggu respons lain.
	deadline := time.Now().Add(debugLaunchWait)
	configured := false
	launchDone := false
	var launchOutput strings.Builder
	pendingBreakpoints := map[int]string{}
	for time.Now().Before(deadline) && !launchDone {
		_ = conn.SetReadDeadline(deadline)
		msg, err := session.readMessage()
		if err != nil {
			cleanup()
			return "Error: koneksi DAP berakhir saat launch: " + err.Error()
		}
		session.noteMessage(msg)
		switch {
		case msg["type"] == "event" && msg["event"] == "output":
			if body, ok := msg["body"].(map[string]any); ok {
				if text, ok := body["output"].(string); ok {
					launchOutput.WriteString(text)
				}
			}
		case msg["type"] == "event" && msg["event"] == "initialized" && !configured:
			configured = true
			pendingBreakpoints = session.queueBreakpointRequests()
			session.send("configurationDone", nil)
		case msg["type"] == "response":
			rs, _ := msg["request_seq"].(float64)
			switch {
			case int(rs) == launchSeq:
				if success, _ := msg["success"].(bool); !success {
					detail := strings.TrimSpace(launchOutput.String())
					cleanup()
					if detail != "" {
						return truncateToolResult(fmt.Sprintf("Error: launch gagal: %v\n%s", msg["message"], detail))
					}
					return fmt.Sprintf("Error: launch gagal: %v", msg["message"])
				}
				launchDone = true
			case pendingBreakpoints[int(rs)] != "":
				path := pendingBreakpoints[int(rs)]
				delete(pendingBreakpoints, int(rs))
				if body, ok := msg["body"].(map[string]any); ok {
					if list, ok := body["breakpoints"].([]any); ok {
						session.markVerifiedLocked(path, list)
					}
				}
			}
		}
	}
	if !launchDone {
		cleanup()
		return "Error: batas waktu menunggu launch DAP."
	}
	// Launch berhasil: kini ganti sesi lama di ruang yang sama.
	debugMu.Lock()
	if old, ok := debugSessions[key]; ok && old != session {
		old.stop()
	}
	debugSessions[key] = session
	debugMu.Unlock()
	// stopOnEntry: tunggu berhenti di awal.
	status := session.waitStopped(debugTimeout)
	// Kirim ulang breakpoint agar flag Verified terisi dari respons
	// delve: respons setBreakpoints handshake bisa tiba sesudah
	// respons launch dan terbuang oleh waitStopped.
	if len(session.breakpoints) > 0 {
		session.sendBreakpoints()
	}
	return "Sesi debug dimulai untuk " + program + ". " + status
}

func (a *App) toolDebugBreakpoint(ctx context.Context, arg string) string {
	project, rest := parseProjectArg(arg)
	lines := strings.Split(rest, "\n")
	if len(lines) < 2 {
		return "Error: format debug_breakpoint — baris pertama path file, baris kedua nomor baris, baris ketiga (opsional) kondisi \"if <ekspresi>\"."
	}
	rel := strings.TrimSpace(lines[0])
	line, err := strconv.Atoi(strings.TrimSpace(lines[1]))
	if err != nil || line < 1 {
		return "Error: nomor baris harus angka >= 1."
	}
	condition := ""
	if len(lines) > 2 {
		condition = strings.TrimSpace(strings.Join(lines[2:], "\n"))
		condition = strings.TrimSpace(strings.TrimPrefix(condition, "if "))
		if len(condition) > 500 {
			return "Error: kondisi breakpoint maksimal 500 karakter."
		}
	}
	full, err := a.projectPath(project, rel)
	if err != nil {
		return "Error: " + err.Error()
	}
	bp := debugBreakpoint{Path: full, Line: line, Condition: condition}
	info := toolRunInfoFrom(ctx)
	addPendingBreakpoint(info.RoomID, project, bp)
	session := debugSessionFor(ctx)
	if session == nil {
		if condition != "" {
			return fmt.Sprintf("Breakpoint bersyarat %s:%d tercatat (if %s); akan dipasang saat sesi debug dimulai.", rel, line, condition)
		}
		return fmt.Sprintf("Breakpoint %s:%d tercatat; akan dipasang saat sesi debug dimulai.", rel, line)
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	// Pasang ulang di baris yang sama memperbarui kondisi, bukan
	// menambah duplikat.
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
	if note == "" {
		note = "breakpoint tercatat"
	}
	if condition != "" {
		return fmt.Sprintf("Breakpoint bersyarat %s:%d dipasang (if %s) (%s).", rel, line, condition, note)
	}
	return fmt.Sprintf("Breakpoint %s:%d dipasang (%s).", rel, line, note)
}

// removeDebugBreakpoint menghapus breakpoint dari daftar tertunda
// dan dari sesi hidup (bila ada) di ruang + proyek.
func (a *App) removeDebugBreakpoint(roomID, project, rel string, line int) bool {
	full, err := a.projectPath(project, rel)
	if err != nil {
		return false
	}
	found := removePendingBreakpoint(roomID, project, full, line)
	if session := debugSessionByKey(roomID); session != nil {
		session.mu.Lock()
		if session.removeBreakpointLocked(full, line) {
			found = true
		}
		session.mu.Unlock()
	}
	return found
}

// toggleDebugBreakpoint mengubah status aktif breakpoint di daftar
// tertunda dan di sesi hidup (bila ada) di ruang + proyek.
func (a *App) toggleDebugBreakpoint(roomID, project, rel string, line int, enabled bool) bool {
	full, err := a.projectPath(project, rel)
	if err != nil {
		return false
	}
	found := togglePendingBreakpoint(roomID, project, full, line, enabled)
	if session := debugSessionByKey(roomID); session != nil {
		session.mu.Lock()
		if session.toggleBreakpointLocked(full, line, enabled) {
			found = true
		}
		session.mu.Unlock()
	}
	return found
}

func debugSessionByKey(roomID string) *debugSession {
	debugMu.Lock()
	defer debugMu.Unlock()
	return debugSessions[roomID]
}

func (a *App) toolDebugStep(ctx context.Context, arg string) string {
	session := debugSessionFor(ctx)
	if session == nil {
		return "Error: belum ada sesi debug; jalankan debug_launch dulu."
	}
	return session.step(strings.TrimSpace(arg))
}

// step menjalankan satu perintah langkah DAP (continue/next/stepIn/
// stepOut) lalu menunggu program berhenti lagi.
func (s *debugSession) step(action string) string {
	command := map[string]string{"continue": "continue", "next": "next", "stepIn": "stepIn", "stepOut": "stepOut"}[action]
	if command == "" {
		return "Error: format debug_step — continue, next, stepIn, atau stepOut."
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.threadID == 0 {
		s.threadID = 1
	}
	seq := s.send(command, map[string]any{"threadId": s.threadID})
	if _, err := s.waitResponse(seq, 10*time.Second); err != nil {
		return "Error: " + err.Error()
	}
	return s.waitStopped(debugTimeout)
}

type debugScopeVars struct {
	Name string
	Vars []debugVariable
}

// stackFramesLocked membaca stack trace (pemanggil memegang s.mu);
// mengembalikan frame + id frame teratas.
func (s *debugSession) stackFramesLocked() ([]debugFrame, int, error) {
	if s.threadID == 0 {
		s.threadID = 1
	}
	seq := s.send("stackTrace", map[string]any{"threadId": s.threadID, "startFrame": 0, "levels": 10})
	body, err := s.waitResponse(seq, 10*time.Second)
	if err != nil {
		return nil, 0, err
	}
	frames, _ := body["stackFrames"].([]any)
	out := make([]debugFrame, 0, len(frames))
	topFrameID := 0
	for i, item := range frames {
		frame, _ := item.(map[string]any)
		source, _ := frame["source"].(map[string]any)
		path, _ := source["path"].(string)
		line, _ := frame["line"].(float64)
		name, _ := frame["name"].(string)
		out = append(out, debugFrame{Name: name, File: projectRel(s.projectDir, path), Line: int(line)})
		if i == 0 {
			if id, ok := frame["id"].(float64); ok {
				topFrameID = int(id)
			}
		}
	}
	return out, topFrameID, nil
}

// scopesLocked membaca variabel tiap scope frame (pemanggil
// memegang s.mu).
func (s *debugSession) scopesLocked(frameID int) []debugScopeVars {
	seq := s.send("scopes", map[string]any{"frameId": frameID})
	scopeBody, err := s.waitResponse(seq, 10*time.Second)
	if err != nil || scopeBody == nil {
		return nil
	}
	scopes, _ := scopeBody["scopes"].([]any)
	var out []debugScopeVars
	for _, item := range scopes {
		scope, _ := item.(map[string]any)
		ref, _ := scope["variablesReference"].(float64)
		scopeName, _ := scope["name"].(string)
		if ref == 0 {
			continue
		}
		varSeq := s.send("variables", map[string]any{"variablesReference": int(ref)})
		varBody, err := s.waitResponse(varSeq, 10*time.Second)
		if err != nil || varBody == nil {
			continue
		}
		vars, _ := varBody["variables"].([]any)
		entry := debugScopeVars{Name: scopeName}
		for _, vItem := range vars {
			v, _ := vItem.(map[string]any)
			entry.Vars = append(entry.Vars, debugVariable{
				Name:  fmt.Sprint(v["name"]),
				Value: fmt.Sprint(v["value"]),
				Type:  fmt.Sprint(v["type"]),
			})
		}
		out = append(out, entry)
	}
	return out
}

// evaluateLocked menghitung satu ekspresi watch di frame teratas
// (pemanggil memegang s.mu). Mengembalikan nilai atau pesan error.
func (s *debugSession) evaluateLocked(expr string, frameID int) (string, error) {
	seq := s.send("evaluate", map[string]any{
		"expression": expr, "frameId": frameID, "context": "watch",
	})
	body, err := s.waitResponse(seq, 10*time.Second)
	if err != nil {
		return "", err
	}
	if body == nil {
		return "", fmt.Errorf("delve tidak mengembalikan hasil")
	}
	if result, ok := body["result"]; ok {
		return fmt.Sprint(result), nil
	}
	return "", fmt.Errorf("delve tidak mengembalikan hasil")
}

// snapshotLocked merangkum keadaan sesi untuk panel UI (pemanggil
// memegang s.mu). Saat program berjalan, stack/variabel/watch
// dikosongkan karena delve tidak bisa membacanya.
func (s *debugSession) snapshotLocked() debugState {
	state := debugState{
		Active:      true,
		Project:     s.project,
		Program:     s.program,
		Stopped:     s.stopped,
		Exited:      s.lastEvent == "terminated" || s.lastEvent == "exited",
		Stack:       []debugFrame{},
		Variables:   []debugVariable{},
		Watches:     []debugWatchResult{},
		Breakpoints: []debugBreakpointJSON{},
	}
	for _, bp := range s.breakpoints {
		state.Breakpoints = append(state.Breakpoints, breakpointJSON(s, bp))
	}
	if !s.stopped {
		watchNote := "Program sedang berjalan."
		if state.Exited {
			watchNote = "Program sudah selesai."
		}
		for _, expr := range s.watches {
			state.Watches = append(state.Watches, debugWatchResult{Expression: expr, Error: watchNote})
		}
		return state
	}
	frames, topFrameID, err := s.stackFramesLocked()
	if err != nil {
		state.Message = "Stack trace gagal dibaca: " + err.Error()
		return state
	}
	state.Stack = frames
	if len(frames) > 0 {
		state.File = frames[0].File
		state.Line = frames[0].Line
		state.Function = frames[0].Name
	}
	if topFrameID != 0 {
		for _, scope := range s.scopesLocked(topFrameID) {
			state.Variables = append(state.Variables, scope.Vars...)
		}
		for _, expr := range s.watches {
			value, err := s.evaluateLocked(expr, topFrameID)
			if err != nil {
				state.Watches = append(state.Watches, debugWatchResult{Expression: expr, Error: err.Error()})
			} else {
				state.Watches = append(state.Watches, debugWatchResult{Expression: expr, Value: value})
			}
		}
	}
	return state
}

// snapshot mengembalikan keadaan sesi untuk panel UI.
func (s *debugSession) snapshot() debugState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// addWatchLocked mencatat ekspresi watch (pemanggil memegang s.mu).
func (s *debugSession) addWatchLocked(expr string) bool {
	for _, w := range s.watches {
		if w == expr {
			return false
		}
	}
	s.watches = append(s.watches, expr)
	return true
}

func (a *App) toolDebugInspect(ctx context.Context, arg string) string {
	session := debugSessionFor(ctx)
	if session == nil {
		return "Error: belum ada sesi debug; jalankan debug_launch dulu."
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if !session.stopped {
		return "Program sedang berjalan (tidak berhenti); gunakan debug_step continue sampai breakpoint, lalu debug_inspect."
	}
	frames, topFrameID, err := session.stackFramesLocked()
	if err != nil {
		return "Error: " + err.Error()
	}
	var out strings.Builder
	out.WriteString("Stack trace:\n")
	for i, frame := range frames {
		out.WriteString(fmt.Sprintf("%d. %s (%s:%d)\n", i, frame.Name, frame.File, frame.Line))
	}
	if topFrameID != 0 {
		for _, scope := range session.scopesLocked(topFrameID) {
			out.WriteString("Variabel (" + scope.Name + "):\n")
			for _, v := range scope.Vars {
				out.WriteString(fmt.Sprintf("- %s = %s\n", v.Name, v.Value))
			}
		}
	}
	return truncateToolResult(strings.TrimSpace(out.String()))
}

func (a *App) toolDebugStop(ctx context.Context, arg string) string {
	info := toolRunInfoFrom(ctx)
	key := info.RoomID
	debugMu.Lock()
	session, ok := debugSessions[key]
	if ok {
		delete(debugSessions, key)
	}
	debugMu.Unlock()
	if !ok {
		return "Tidak ada sesi debug aktif."
	}
	session.stop()
	return "Sesi debug dihentikan."
}

// debugSessionList mengembalikan daftar sesi debug hidup (untuk hub).
func debugSessionList() []string {
	debugMu.Lock()
	defer debugMu.Unlock()
	out := make([]string, 0, len(debugSessions))
	for key := range debugSessions {
		out = append(out, "debug:"+key)
	}
	return out
}

// stopDebugSession menghentikan sesi debug berdasarkan kunci hub.
func stopDebugSession(key string) bool {
	debugMu.Lock()
	session, ok := debugSessions[key]
	if ok {
		delete(debugSessions, key)
	}
	debugMu.Unlock()
	if !ok {
		return false
	}
	session.stop()
	return true
}
