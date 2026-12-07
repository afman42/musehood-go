package musehood

// Lanjutan Book 2 (docs/harness-book2.md, 4 opsi yang disetujui
// pemilik 30 Nov 2026):
//
// 1. Rollout replay persisten: catatan terstruktur per balasan kursi
//    (putaran, tool, file diubah, pemulihan, verifikasi) disimpan di
//    pesan dan bisa diperiksa/diputar ulang lewat API.
// 2. Aturan awalan perintah shell (execpolicy-style): aturan prefix
//    allow/prompt/deny yang diatur pemilik; tanpa aturan, perilaku
//    lama (selalu minta persetujuan) tidak berubah.
// 3. send_input: mengirim masukan ke sesi subagent yang sedang
//    berjalan — diantrekan, atau menyela (interrupt) pekerjaan lama.
// 4. Verifikasi wajib oleh kursi pemeriksa terpisah: tugas kode
//    diverifikasi kursi lain bila tersedia; bila tidak, verifikasi
//    kursi penulis tetap berlaku dengan catatan jujur.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"
)

// --- Item 1: rollout persisten ---

// crossVerifyRecord adalah hasil verifikasi lintas-kursi untuk satu
// balasan (item 4). Verdict: "ok", "fail", "unclear", "unavailable",
// atau "error".
type crossVerifyRecord struct {
	Seat     string   `json:"seat,omitempty"`
	SeatName string   `json:"seatName,omitempty"`
	Verdict  string   `json:"verdict"`
	Summary  string   `json:"summary,omitempty"`
	Tools    []string `json:"toolsUsed,omitempty"`
}

// rolloutRecord adalah catatan persisten satu balasan kursi: ringkasan
// terstruktur dari turnState + identitas balasan. Detail tiap tool
// tetap di message.ToolCalls (tidak diduplikasi di sini); rollout
// menyimpan agregatnya agar satu balasan bisa diperiksa dan diputar
// ulang urutan kejadiannya sesudah selesai (pola rollout Codex,
// Book 2 bab 3).
type rolloutRecord struct {
	Version             int                `json:"version"`
	Seat                string             `json:"seat"`
	SeatName            string             `json:"seatName,omitempty"`
	Model               string             `json:"model,omitempty"`
	StartedAt           string             `json:"startedAt"`
	FinishedAt          string             `json:"finishedAt"`
	DurationMs          int64              `json:"durationMs"`
	Rounds              int                `json:"rounds"`
	StopReason          string             `json:"stopReason"` // completed | round-limit | cache
	ToolsUsed           []string           `json:"toolsUsed,omitempty"`
	FilesChanged        []string           `json:"filesChanged,omitempty"`
	WroteCode           bool               `json:"wroteCode"`
	Verified            bool               `json:"verified"`
	VerifyOK            bool               `json:"verifyOk"`
	Recoveries          int                `json:"recoveries,omitempty"`
	Nudges              int                `json:"nudges,omitempty"`
	LengthContinuations int                `json:"lengthContinuations,omitempty"`
	EmptyRetries        int                `json:"emptyRetries,omitempty"`
	VerifyNudges        int                `json:"verifyNudges,omitempty"`
	ContextCompactTried bool               `json:"contextCompactTried,omitempty"`
	CrossVerify         *crossVerifyRecord `json:"crossVerify,omitempty"`
}

// seatModelName mengembalikan nama model kursi ("" bila tidak ada).
func seatModelName(s seat) string {
	if s.Model == nil {
		return ""
	}
	return *s.Model
}

// newRolloutRecord membangun rollout dari turnState akhir satu balasan.
func newRolloutRecord(s seat, model string, state *turnState, stopReason string, started time.Time) *rolloutRecord {
	r := &rolloutRecord{
		Version:    1,
		Seat:       s.Code,
		SeatName:   s.Name,
		Model:      model,
		StartedAt:  started.Format(time.RFC3339),
		FinishedAt: now(),
		DurationMs: time.Since(started).Milliseconds(),
		StopReason: stopReason,
	}
	if state != nil {
		r.Rounds = state.Round
		r.ToolsUsed = append([]string{}, state.ToolsUsed...)
		r.FilesChanged = append([]string{}, state.FilesChanged...)
		r.WroteCode = state.WroteCode
		r.Verified = state.Verified
		r.VerifyOK = state.VerifyOK
		r.Recoveries = state.Recoveries
		r.Nudges = state.Nudges
		r.LengthContinuations = state.LengthContinuations
		r.EmptyRetries = state.EmptyRetries
		r.VerifyNudges = state.VerifyNudges
		r.ContextCompactTried = state.ContextCompactTried
	}
	return r
}

// rolloutReplayText merender rollout satu pesan sebagai teks urutan
// kejadian (replay = membaca ulang catatan, bukan menjalankan ulang
// tool — tool punya efek samping dan tidak aman diulang).
func rolloutReplayText(m *message) string {
	if m == nil || m.Rollout == nil {
		return ""
	}
	r := m.Rollout
	var b strings.Builder
	fmt.Fprintf(&b, "Rollout balasan %s oleh %s (%s)\n", m.ID, r.SeatName, r.Seat)
	fmt.Fprintf(&b, "Model: %s | mulai %s | selesai %s | durasi %d ms\n", r.Model, r.StartedAt, r.FinishedAt, r.DurationMs)
	fmt.Fprintf(&b, "Putaran tool: %d | berhenti: %s | pemulihan: %d (kompaksi konteks: %v, kelanjutan length: %d, retry kosong: %d, dorongan: %d)\n",
		r.Rounds, r.StopReason, r.Recoveries, r.ContextCompactTried, r.LengthContinuations, r.EmptyRetries, r.Nudges)
	if len(r.FilesChanged) > 0 {
		fmt.Fprintf(&b, "File kode diubah: %s\n", strings.Join(r.FilesChanged, ", "))
	}
	verify := "belum dijalankan"
	if r.Verified && r.VerifyOK {
		verify = "sudah dijalankan, hasil OK"
	} else if r.Verified {
		verify = "sudah dijalankan, hasil belum OK"
	}
	fmt.Fprintf(&b, "Verifikasi kursi penulis: %s (dorongan verifikasi: %d)\n", verify, r.VerifyNudges)
	if r.CrossVerify != nil {
		fmt.Fprintf(&b, "Verifikasi lintas-kursi: %s oleh %s (%s)\n", r.CrossVerify.Verdict, r.CrossVerify.SeatName, r.CrossVerify.Seat)
	}
	if len(m.ToolCalls) > 0 {
		b.WriteString("Urutan tool:\n")
		for i, c := range m.ToolCalls {
			status := "OK"
			if !c.OK {
				status = "gagal"
			}
			fmt.Fprintf(&b, "  %d. %s [%s] arg: %s\n", i+1, c.Name, status, truncateRunes(c.Arg, 120))
		}
	} else {
		b.WriteString("Urutan tool: (tidak ada tool dipakai)\n")
	}
	return strings.TrimSpace(b.String())
}

// --- Item 2: aturan awalan perintah shell ---

// shellRule adalah satu aturan awalan perintah shell (pola execpolicy
// Codex, Book 2 bab 4): perintah yang token awalnya cocok dengan
// Prefix mendapat Decision "allow" (jalan tanpa persetujuan, hanya
// untuk perintah sederhana yang tidak berbahaya), "prompt" (minta
// persetujuan pemilik), atau "deny" (ditolak tanpa persetujuan).
type shellRule struct {
	Prefix   string `json:"prefix"`
	Decision string `json:"decision"`
}

const maxShellRules = 100

// normalizeShellCommand merapikan perintah untuk pencocokan awalan:
// spasi berurutan menjadi satu spasi, tanpa spasi di ujung.
func normalizeShellCommand(command string) string {
	return strings.Join(strings.Fields(command), " ")
}

// shellFirstTokenMatches membandingkan token pertama perintah dengan
// token pertama awalan. Nama polos dan path absolut dibandingkan per
// nama dasar agar "/usr/bin/git status" cocok dengan awalan
// "git status". Path relatif ("./git", "bin/git") hanya cocok persis:
// executable lokal di folder proyek tidak boleh mewarisi aturan untuk
// binary sistem bernama sama.
func shellFirstTokenMatches(got, want string) bool {
	if got == want {
		return true
	}
	if strings.Contains(got, "/") && !filepath.IsAbs(got) {
		return false
	}
	if strings.Contains(want, "/") && !filepath.IsAbs(want) {
		return false
	}
	return filepath.Base(got) == filepath.Base(want)
}

// shellPrefixMatches melaporkan apakah token perintah diawali token
// awalan (token utuh, bukan potongan kata).
func shellPrefixMatches(command, prefix string) bool {
	cmdTokens := strings.Fields(normalizeShellCommand(command))
	prefixTokens := strings.Fields(normalizeShellCommand(prefix))
	if len(prefixTokens) == 0 || len(cmdTokens) < len(prefixTokens) {
		return false
	}
	for i, want := range prefixTokens {
		got := cmdTokens[i]
		if i == 0 {
			if !shellFirstTokenMatches(got, want) {
				return false
			}
			continue
		}
		if got != want {
			return false
		}
	}
	return true
}

// shellRuleDecision menentukan keputusan aturan awalan untuk satu
// perintah. Aturan deny menang atas aturan lain; di antara allow dan
// prompt, awalan terpanjang yang cocok menang (seri → prompt, yang
// lebih aman). Tanpa aturan cocok: "prompt" (perilaku lama).
func shellRuleDecision(rules []shellRule, command string) (decision, matchedPrefix string) {
	bestLen := -1
	best := ""
	for _, rule := range rules {
		if !shellPrefixMatches(command, rule.Prefix) {
			continue
		}
		if rule.Decision == "deny" {
			return "deny", rule.Prefix
		}
		length := len(strings.Fields(normalizeShellCommand(rule.Prefix)))
		if length > bestLen || (length == bestLen && rule.Decision == "prompt") {
			bestLen = length
			best = rule.Decision
			matchedPrefix = rule.Prefix
		}
	}
	if best == "" {
		return "prompt", ""
	}
	return best, matchedPrefix
}

// shellSimpleCommand melaporkan apakah perintah adalah satu perintah
// sederhana tanpa rantai/pengalihan shell dan tanpa pola berbahaya.
// Hanya perintah seperti ini yang boleh melewati persetujuan lewat
// aturan allow; perintah kompleks selalu kembali ke prompt agar
// aturan awalan tidak bisa dipakai menyelundupkan perintah kedua.
func shellSimpleCommand(command string) bool {
	if strings.ContainsAny(command, ";|&><`$()\n\r") || strings.Contains(command, "$(") {
		return false
	}
	if _, dangerous := dangerousCode(command); dangerous {
		return false
	}
	return true
}

// shellApprovalBlocked menegakkan aturan awalan shell + persetujuan
// pemilik untuk satu perintah shell. Mengembalikan "" bila perintah
// boleh jalan (disetujui pemilik, atau aturan allow untuk perintah
// sederhana); selain itu pesan penolakan untuk model. what adalah
// kata benda untuk pesan ("Perintah" / "Server").
func (a *App) shellApprovalBlocked(ctx context.Context, cfg settings, s seat, command, what string) string {
	decision, prefix := shellRuleDecision(cfg.ShellRules, command)
	switch decision {
	case "deny":
		slog.Warn("aturan awalan shell: perintah ditolak (deny)", "seat", s.Code, "prefix", prefix, "command", truncateRunes(command, 120))
		return fmt.Sprintf("%s TIDAK dijalankan: aturan awalan shell pemilik menolak perintah dengan awalan %q (deny) di Pengaturan.", what, prefix)
	case "allow":
		if shellSimpleCommand(command) {
			slog.Info("aturan awalan shell: perintah diizinkan tanpa persetujuan (allow)", "seat", s.Code, "prefix", prefix, "command", truncateRunes(command, 120))
			return ""
		}
		// Perintah kompleks/berbahaya tidak pernah melewati
		// persetujuan walau awalannya allow.
	}
	if !a.requestApproval(ctx, s, "shell", "", command) {
		return fmt.Sprintf("%s TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", what, int(approvalTimeout.Seconds()))
	}
	return ""
}

// settingsSnapshot mengambil salinan pengaturan saat ini (untuk tool
// yang tidak menerima cfg lewat dispatch).
func (a *App) settingsSnapshot() settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings
}

// --- Item 3: send_input ke sesi subagent ---

const maxPendingSubagentInputs = 10

// parseSendInputArg mengurai argumen send_input: JSON
// {"id": "...", "input": "...", "interrupt": true} (atau bungkus
// {"arg": "<teks>"} dari skema native generik), atau teks: baris
// pertama id, baris kedua opsional persis "interrupt:true", sisanya
// masukan.
func parseSendInputArg(arg string) (id, input string, interrupt bool) {
	trimmed := strings.TrimSpace(arg)
	if strings.HasPrefix(trimmed, "{") {
		var wrapped struct {
			Arg string `json:"arg"`
		}
		if json.Unmarshal([]byte(trimmed), &wrapped) == nil && wrapped.Arg != "" {
			trimmed = strings.TrimSpace(wrapped.Arg)
		}
	}
	if strings.HasPrefix(trimmed, "{") {
		var parsed struct {
			ID        string `json:"id"`
			Input     string `json:"input"`
			Interrupt bool   `json:"interrupt"`
		}
		if json.Unmarshal([]byte(trimmed), &parsed) == nil && parsed.ID != "" {
			return strings.TrimSpace(parsed.ID), strings.TrimSpace(parsed.Input), parsed.Interrupt
		}
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) == 0 {
		return "", "", false
	}
	id = strings.TrimSpace(lines[0])
	rest := lines[1:]
	if len(rest) > 0 && strings.TrimSpace(rest[0]) == "interrupt:true" {
		interrupt = true
		rest = rest[1:]
	}
	return id, strings.TrimSpace(strings.Join(rest, "\n")), interrupt
}

// findSubagentRoomLocked mencari ruang subagent dari id ruang atau id
// pekerjaan. Harus dipanggil dengan a.mu terkunci.
func (a *App) findSubagentRoomLocked(id string) *room {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	if r := a.data.findRoom(id); r != nil && r.SubagentOf != "" {
		return r
	}
	for _, j := range a.data.Jobs {
		if j.ID == id {
			if r := a.data.findRoom(j.RoomID); r != nil && r.SubagentOf != "" {
				return r
			}
		}
	}
	return nil
}

// runningJobInRoomLocked mengembalikan pekerjaan yang masih berjalan
// di satu ruang (terbaru), atau nil. Harus dipanggil dengan a.mu
// terkunci.
func (a *App) runningJobInRoomLocked(roomID string) *job {
	var found *job
	for _, j := range a.data.Jobs {
		if j.RoomID == roomID && !jobTerminal(j) {
			found = j
		}
	}
	return found
}

// cancelJobLocked membatalkan satu pekerjaan yang sedang berjalan:
// konteksnya dibatalkan, pekerjaan + langkah + pesan yang masih
// typing/waiting ditandai error dengan catatan jujur. Harus dipanggil
// dengan a.mu terkunci.
func (a *App) cancelJobLocked(j *job, note string) {
	if cancel, ok := a.running[j]; ok {
		cancel()
		delete(a.running, j)
	}
	j.Status = "error"
	if j.CompletedAt == "" {
		j.CompletedAt = now()
	}
	// Hapus file antrean langkah job ini agar pekerja Muse tidak
	// tetap memproses pekerjaan yang sudah dibatalkan.
	queueIDs := map[string]bool{}
	for _, s := range j.Steps {
		if s.QueueID != "" {
			queueIDs[s.QueueID] = true
		}
	}
	if len(queueIDs) > 0 {
		_ = a.cancelQueueIDsLocked(queueIDs)
	}
	for i := range j.Steps {
		if j.Steps[i].Status != "completed" {
			j.Steps[i].Status = "error"
		}
	}
	for _, m := range a.data.Messages {
		if m.JobID == j.ID && (m.Status == "typing" || m.Status == "waiting") {
			m.Status = "error"
			m.StatusText = ""
			m.Error = appendError(m.Error, note)
		}
	}
}

// startSubagentFollowUpLocked memulai pekerjaan lanjutan di ruang
// subagent yang sudah ada (pesan pemilik berisi masukan + satu
// pekerjaan untuk kursi ruang itu). Harus dipanggil dengan a.mu
// terkunci.
func (a *App) startSubagentFollowUpLocked(r *room, seatCode, prompt string) (*job, error) {
	target := a.data.findSeat(seatCode)
	if target == nil {
		return nil, problem(400, "Kode kursi tujuan tidak dikenal: "+seatCode)
	}
	if target.Provider != "gateway" {
		return nil, problem(400, "Kursi tujuan subagent harus kursi gateway.")
	}
	steps := []step{{Seat: seatCode, Kind: "chat", Status: "pending", Label: "Subagent"}}
	j := &job{
		ID: uuid(), Prompt: prompt, Kind: "subagent", CreatedAt: now(),
		Status: "processing", Steps: steps, RoomID: r.ID, BranchID: "main",
	}
	previous := a.data.clone()
	a.data.Jobs = append(a.data.Jobs, j)
	a.data.Messages = append(a.data.Messages, &message{
		ID: uuid(), CreatedAt: now(), AuthorType: "owner", JobID: j.ID,
		Text: prompt, Status: "completed", RoomID: r.ID, BranchID: "main",
	})
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	a.advanceLocked(j)
	return j, nil
}

// subagentSeatForRoomLocked memilih kursi untuk pekerjaan lanjutan di
// ruang subagent: kursi ruang, lalu kursi pekerjaan terakhir, lalu
// kursi pemanggil. Harus dipanggil dengan a.mu terkunci.
func (a *App) subagentSeatForRoomLocked(r *room, fallback string) string {
	if len(r.SeatCodes) > 0 {
		return r.SeatCodes[0]
	}
	for i := len(a.data.Jobs) - 1; i >= 0; i-- {
		j := a.data.Jobs[i]
		if j.RoomID == r.ID && len(j.Steps) > 0 {
			return j.Steps[0].Seat
		}
	}
	return fallback
}

const sendInputInterruptNote = "Disela oleh masukan baru dari kursi induk (send_input interrupt)."

// toolSendInput mengirim masukan ke sesi subagent (padanan send_input
// Codex, Book 2 bab 6). interrupt=false: masukan diantrekan dan
// dijalankan sesudah pekerjaan saat ini selesai. interrupt=true:
// pekerjaan yang sedang berjalan dibatalkan dan masukan baru langsung
// dijalankan. Bila sesi sedang diam, masukan langsung dijalankan.
func (a *App) toolSendInput(ctx context.Context, s seat, arg string) string {
	id, input, interrupt := parseSendInputArg(arg)
	if id == "" || input == "" {
		return "Error: format send_input adalah JSON {\"id\": \"<id ruang/pekerjaan subagent>\", \"input\": \"<teks>\", \"interrupt\": false} atau teks: baris pertama id, baris kedua opsional \"interrupt:true\", sisanya masukan."
	}
	if len([]rune(input)) > maxSubagentPromptChars {
		return fmt.Sprintf("Error: masukan send_input terlalu panjang (maks %d karakter).", maxSubagentPromptChars)
	}
	a.mu.Lock()
	r := a.findSubagentRoomLocked(id)
	if r == nil {
		a.mu.Unlock()
		return "Error: sesi subagent tidak ditemukan untuk id itu (send_input hanya untuk ruang subagent dari spawn_subagent)."
	}
	seatCode := a.subagentSeatForRoomLocked(r, s.Code)
	running := a.runningJobInRoomLocked(r.ID)
	if running != nil && !interrupt {
		if len(r.PendingInputs) >= maxPendingSubagentInputs {
			a.mu.Unlock()
			return fmt.Sprintf("Error: antrean masukan sesi subagent penuh (maks %d). Tunggu pekerjaan selesai atau pakai interrupt:true.", maxPendingSubagentInputs)
		}
		r.PendingInputs = append(r.PendingInputs, a.redactLocked(input))
		queued := len(r.PendingInputs)
		roomName := r.Name
		_ = a.saveLocked()
		a.mu.Unlock()
		return fmt.Sprintf("Masukan diantrekan untuk sesi subagent %q (antrean ke-%d); akan dijalankan sesudah pekerjaan saat ini selesai. Pantau dengan check_subagent/wait_subagent.", roomName, queued)
	}
	if running != nil && interrupt {
		a.cancelJobLocked(running, sendInputInterruptNote)
	}
	roomName := r.Name
	j, err := a.startSubagentFollowUpLocked(r, seatCode, a.redactLocked(input))
	a.mu.Unlock()
	if err != nil {
		return "Error: " + publicError(err)
	}
	if interrupt {
		return fmt.Sprintf("Pekerjaan lama sesi subagent %q dibatalkan dan masukan baru dijalankan sebagai pekerjaan %s. Baca hasilnya dengan check_subagent/wait_subagent.", roomName, j.ID)
	}
	return fmt.Sprintf("Masukan dikirim ke sesi subagent %q sebagai pekerjaan %s. Baca hasilnya dengan check_subagent/wait_subagent.", roomName, j.ID)
}

// startPendingSubagentInputLocked menjalankan masukan antrean pertama
// di ruang subagent sesudah pekerjaannya selesai. Dipanggil dari
// completeJobLocked dengan a.mu terkunci.
func (a *App) startPendingSubagentInputLocked(roomID string) {
	r := a.data.findRoom(roomID)
	if r == nil || r.SubagentOf == "" || len(r.PendingInputs) == 0 {
		return
	}
	if a.runningJobInRoomLocked(roomID) != nil {
		return
	}
	input := r.PendingInputs[0]
	r.PendingInputs = r.PendingInputs[1:]
	seatCode := a.subagentSeatForRoomLocked(r, "")
	if seatCode == "" {
		slog.Error("send_input: antrean ruang tidak bisa dijalankan (kursi tidak diketahui)", "room", roomID)
		return
	}
	if _, err := a.startSubagentFollowUpLocked(r, seatCode, input); err != nil {
		slog.Error("send_input: gagal menjalankan masukan antrean ruang", "room", roomID, "error", err)
	}
}

// --- Item 4: verifikasi oleh kursi pemeriksa terpisah ---

const crossVerifyPrompt = "FASE VERIFIKASI LINTAS-KURSI (wajib untuk tugas kode): kursi lain baru menulis/mengubah file kode dalam balasan di bawah. Tugasmu HANYA memverifikasi: jalankan atau tes hasilnya dengan tool yang sesuai (run_tests/run_code/read_file), periksa apakah klaim balasan itu terbukti oleh keluaran nyata, dan jangan mengubah file kecuali mutlak perlu untuk menjalankan verifikasi. Balasan akhirmu WAJIB diawali baris persis \"PUTUSAN: OK\" bila terbukti jalan, atau \"PUTUSAN: GAGAL\" bila tidak terbukti/error, diikuti bukti keluaran verifikasi secara ringkas."

// resolveVerifierSeatLocked memilih kursi pemeriksa: VerifierSeat,
// lalu ReviewerSeat, lalu kursi integrator. Kursi harus gateway dan
// bukan kursi penulis. Harus dipanggil dengan a.mu terkunci.
func (a *App) resolveVerifierSeatLocked(authorCode string) (seat, settings, bool) {
	candidates := []string{
		strings.TrimSpace(a.data.Settings.VerifierSeat),
		strings.TrimSpace(a.data.Settings.ReviewerSeat),
		a.integratorSeat(),
	}
	for _, code := range candidates {
		if code == "" || code == authorCode {
			continue
		}
		v := a.data.findSeat(code)
		if v == nil || v.Provider != "gateway" {
			continue
		}
		verifier := *v
		cfg := a.data.Settings
		if model := verifier.modelForTask("tools"); model != "" {
			var resolved string
			var err error
			cfg, resolved, err = a.data.resolveModelProviderLocked(cfg, model)
			if err != nil {
				slog.Warn("verifikasi dilewati: alias model tidak dikenal", "seat", verifier.Code, "model", model, "error", err)
				continue
			}
			verifier.Model = &resolved
		}
		return verifier, cfg, true
	}
	return seat{}, settings{}, false
}

// crossVerifyVerdict membaca putusan dari teks balasan pemeriksa:
// baris "PUTUSAN: OK/GAGAL" menang; tanpa itu, status verifikasi
// rollout pemeriksa dipakai; selain itu "unclear" (jujur).
func crossVerifyVerdict(text string, verifierRollout *rolloutRecord) string {
	upper := strings.ToUpper(text)
	if strings.Contains(upper, "PUTUSAN: OK") || strings.Contains(upper, "PUTUSAN:OK") {
		return "ok"
	}
	if strings.Contains(upper, "PUTUSAN: GAGAL") || strings.Contains(upper, "PUTUSAN:GAGAL") {
		return "fail"
	}
	if verifierRollout != nil && verifierRollout.Verified {
		if verifierRollout.VerifyOK {
			return "ok"
		}
		return "fail"
	}
	return "unclear"
}

func crossVerifyVerdictLabel(verdict string) string {
	switch verdict {
	case "ok":
		return "OK (terbukti jalan)"
	case "fail":
		return "GAGAL (tidak terbukti)"
	case "unavailable":
		return "tidak tersedia"
	case "error":
		return "gagal dijalankan"
	default:
		return "tidak jelas"
	}
}

// crossVerifyReply menjalankan fase verifikasi oleh kursi pemeriksa
// terpisah untuk balasan tugas kode (Book 2 bab 6: verifier ≠
// implementer). Mengembalikan catatan rollout + catatan teks untuk
// ditempel ke balasan. Bila fitur mati atau bukan tugas kode,
// mengembalikan (nil, ""). Dipanggil di luar a.mu.
func (a *App) crossVerifyReply(ctx context.Context, author seat, finalText string, rollout *rolloutRecord) (*crossVerifyRecord, string) {
	if rollout == nil || !rollout.WroteCode {
		return nil, ""
	}
	a.mu.Lock()
	if !a.data.Settings.crossVerifyOn() {
		a.mu.Unlock()
		return nil, ""
	}
	verifier, cfg, ok := a.resolveVerifierSeatLocked(author.Code)
	dataCopy := a.data
	a.mu.Unlock()
	if !ok {
		record := &crossVerifyRecord{Verdict: "unavailable"}
		note := "(Verifikasi lintas-kursi tidak tersedia: tidak ada kursi pemeriksa terpisah yang bisa dipakai; verifikasi di atas dilakukan kursi penulis. Atur kursi pemeriksa di Pengaturan untuk mengaktifkannya.)"
		return record, note
	}
	files := strings.Join(rollout.FilesChanged, ", ")
	if files == "" {
		files = "(file kode yang diubah dalam balasan ini)"
	}
	history := []gatewayMessage{
		{"system", a.systemPrompt(verifier, dataCopy)},
		{"user", crossVerifyPrompt + "\n\nFile yang diubah kursi penulis (" + author.Name + "): " + files + "\n\nBalasan kursi penulis:\n---\n" + truncateRunes(finalText, 4000)},
	}
	reply, err := a.chatWithTools(ctx, cfg, verifier, history, true, true, false, nil, nil)
	if err != nil {
		record := &crossVerifyRecord{Seat: verifier.Code, SeatName: verifier.Name, Verdict: "error", Summary: truncateRunes(publicError(err), 300)}
		note := fmt.Sprintf("(Verifikasi lintas-kursi oleh %s gagal dijalankan: %s; verifikasi kursi penulis tetap berlaku.)", verifier.Name, truncateRunes(publicError(err), 200))
		return record, note
	}
	verdict := crossVerifyVerdict(reply.Text, reply.Rollout)
	record := &crossVerifyRecord{
		Seat:     verifier.Code,
		SeatName: verifier.Name,
		Verdict:  verdict,
		Summary:  truncateRunes(strings.TrimSpace(reply.Text), 600),
		Tools:    reply.ToolsUsed,
	}
	note := fmt.Sprintf("(Verifikasi lintas-kursi oleh %s (%s): %s. %s)", verifier.Name, verifier.Code, crossVerifyVerdictLabel(verdict), truncateRunes(strings.Join(strings.Fields(reply.Text), " "), 240))
	return record, note
}
