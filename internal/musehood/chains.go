package musehood

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// Rantai prompt (fitur 24): template langkah otomatis. Setiap langkah
// adalah satu panggilan gateway ke kursi pilihan (non-streaming, tanpa
// tool); output langkah sebelumnya menjadi input langkah berikutnya
// (instruction + "\n\n" + output sebelumnya). Hasil tiap langkah disimpan
// sebagai pesan asisten berlabel rantai (ChainID + ChainStep).

type chainStep struct {
	SeatCode    string `json:"seatCode"`
	Instruction string `json:"instruction"`
	// Group > 0: langkah-langkah berurutan dengan Group yang sama
	// dijalankan paralel (fan-out) dengan input yang sama; output
	// mereka digabung (fan-in) menjadi input tahap berikutnya.
	Group int `json:"group,omitempty"`
	// Condition dievaluasi atas output tahap sebelumnya:
	// "contains:<teks>", "notcontains:<teks>", "equals:<teks>",
	// "notempty", "empty". Bila tidak terpenuhi langkah dilewati
	// (output diteruskan apa adanya).
	Condition string `json:"condition,omitempty"`
	// Retries adalah jumlah percobaan ulang maksimum bila panggilan
	// gateway gagal (0-3), dengan jeda RetryBackoffMs * percobaan.
	Retries        int `json:"retries,omitempty"`
	RetryBackoffMs int `json:"retryBackoffMs,omitempty"`
}

type promptChain struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Steps     []chainStep `json:"steps"`
	CreatedAt string      `json:"createdAt"`
	// Schedule adalah pola cron 5 kolom (opsional): rantai dijalankan
	// otomatis oleh ticker internal dengan ScheduleInput sebagai teks
	// awal di ruang ScheduleRoomID (kosong = ruang aktif).
	Schedule       string `json:"schedule,omitempty"`
	ScheduleInput  string `json:"scheduleInput,omitempty"`
	ScheduleRoomID string `json:"scheduleRoomId,omitempty"`
	NextRunAt      string `json:"nextRunAt,omitempty"`
	LastRunAt      string `json:"lastRunAt,omitempty"`
}

type chainInput struct {
	Name           *string      `json:"name"`
	Steps          *[]chainStep `json:"steps"`
	Schedule       *string      `json:"schedule"`
	ScheduleInput  *string      `json:"scheduleInput"`
	ScheduleRoomID *string      `json:"scheduleRoomId"`
}

const maxChains = 20
const maxChainSteps = 6

func (a *App) validateChainLocked(c *promptChain) error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || jsLength(c.Name) > 80 || badName.MatchString(c.Name) {
		return problem(400, "Nama rantai wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
	}
	if len(c.Steps) == 0 || len(c.Steps) > maxChainSteps {
		return problem(400, "Rantai harus berisi 1 sampai 6 langkah.")
	}
	for i := range c.Steps {
		step := &c.Steps[i]
		step.SeatCode = strings.TrimSpace(step.SeatCode)
		if a.data.findSeat(step.SeatCode) == nil {
			return problem(400, "Kode kursi langkah rantai tidak dikenal: "+step.SeatCode)
		}
		step.Instruction = strings.TrimSpace(step.Instruction)
		if step.Instruction == "" || jsLength(step.Instruction) > 2000 || strings.Contains(step.Instruction, "\x00") {
			return problem(400, "Instruksi langkah rantai wajib diisi, maksimal 2000 karakter.")
		}
		if step.Group < 0 || step.Group > maxChainSteps {
			return problem(400, "Grup paralel langkah rantai harus 0 sampai 6.")
		}
		if step.Retries < 0 || step.Retries > 3 {
			return problem(400, "Retry langkah rantai harus 0 sampai 3.")
		}
		if step.RetryBackoffMs < 0 || step.RetryBackoffMs > 60000 {
			return problem(400, "Backoff retry langkah rantai harus 0 sampai 60000 ms.")
		}
		step.Condition = strings.TrimSpace(step.Condition)
		if step.Condition != "" && !validChainCondition(step.Condition) {
			return problem(400, "Kondisi langkah rantai tidak dikenal: "+step.Condition)
		}
	}
	c.Schedule = strings.TrimSpace(c.Schedule)
	if c.Schedule != "" {
		if _, err := parseCron(c.Schedule); err != nil {
			return err
		}
		if strings.TrimSpace(c.ScheduleInput) == "" {
			return problem(400, "Rantai terjadwal membutuhkan scheduleInput (teks awal).")
		}
		if jsLength(c.ScheduleInput) > 20000 {
			return problem(400, "scheduleInput maksimal 20.000 karakter.")
		}
		if c.ScheduleRoomID != "" && a.data.findRoom(c.ScheduleRoomID) == nil {
			return problem(400, "Ruang jadwal rantai tidak ditemukan.")
		}
	}
	return nil
}

// validChainCondition memeriksa format kondisi langkah rantai.
func validChainCondition(cond string) bool {
	switch {
	case cond == "notempty" || cond == "empty":
		return true
	case strings.HasPrefix(cond, "contains:") && strings.TrimSpace(cond[len("contains:"):]) != "":
		return true
	case strings.HasPrefix(cond, "notcontains:") && strings.TrimSpace(cond[len("notcontains:"):]) != "":
		return true
	case strings.HasPrefix(cond, "equals:"):
		return true
	}
	return false
}

// chainConditionMet mengevaluasi kondisi atas output tahap sebelumnya.
func chainConditionMet(cond, previousOutput string) bool {
	switch {
	case cond == "":
		return true
	case cond == "notempty":
		return strings.TrimSpace(previousOutput) != ""
	case cond == "empty":
		return strings.TrimSpace(previousOutput) == ""
	case strings.HasPrefix(cond, "contains:"):
		return strings.Contains(previousOutput, strings.TrimSpace(cond[len("contains:"):]))
	case strings.HasPrefix(cond, "notcontains:"):
		return !strings.Contains(previousOutput, strings.TrimSpace(cond[len("notcontains:"):]))
	case strings.HasPrefix(cond, "equals:"):
		return strings.TrimSpace(previousOutput) == strings.TrimSpace(cond[len("equals:"):])
	}
	return false
}

// chainScheduleZone adalah zona waktu jadwal rantai (WIB).
func chainScheduleZone() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

// refreshChainNextRunLocked menghitung NextRunAt dari pola cron.
func (a *App) refreshChainNextRunLocked(c *promptChain) {
	if c.Schedule == "" {
		c.NextRunAt = ""
		return
	}
	sched, err := parseCron(c.Schedule)
	if err != nil {
		c.NextRunAt = ""
		return
	}
	next, err := nextCronOccurrence(sched, time.Now(), chainScheduleZone())
	if err != nil {
		c.NextRunAt = ""
		return
	}
	c.NextRunAt = formatScheduleTime(next)
}

func (a *App) createChainLocked(input chainInput) (promptChain, error) {
	if len(a.data.Chains) >= maxChains {
		return promptChain{}, problem(400, "Maksimal 20 rantai prompt.")
	}
	c := promptChain{ID: uuid(), CreatedAt: now()}
	if input.Name != nil {
		c.Name = *input.Name
	}
	if input.Steps != nil {
		c.Steps = *input.Steps
	}
	if input.Schedule != nil {
		c.Schedule = *input.Schedule
	}
	if input.ScheduleInput != nil {
		c.ScheduleInput = *input.ScheduleInput
	}
	if input.ScheduleRoomID != nil {
		c.ScheduleRoomID = *input.ScheduleRoomID
	}
	if err := a.validateChainLocked(&c); err != nil {
		return promptChain{}, err
	}
	a.refreshChainNextRunLocked(&c)
	for i := range c.Steps {
		c.Steps[i].Instruction = a.redactLocked(c.Steps[i].Instruction)
	}
	previous := a.data.Chains
	a.data.Chains = append(a.data.Chains, c)
	if err := a.saveLocked(); err != nil {
		a.data.Chains = previous
		return promptChain{}, err
	}
	return c, nil
}

func (a *App) updateChainLocked(id string, input chainInput) (promptChain, error) {
	for i := range a.data.Chains {
		if a.data.Chains[i].ID != id {
			continue
		}
		c := a.data.Chains[i]
		if input.Name != nil {
			c.Name = *input.Name
		}
		if input.Steps != nil {
			c.Steps = *input.Steps
		}
		if input.Schedule != nil {
			c.Schedule = *input.Schedule
		}
		if input.ScheduleInput != nil {
			c.ScheduleInput = *input.ScheduleInput
		}
		if input.ScheduleRoomID != nil {
			c.ScheduleRoomID = *input.ScheduleRoomID
		}
		if err := a.validateChainLocked(&c); err != nil {
			return promptChain{}, err
		}
		a.refreshChainNextRunLocked(&c)
		for j := range c.Steps {
			c.Steps[j].Instruction = a.redactLocked(c.Steps[j].Instruction)
		}
		previous := a.data.Chains[i]
		a.data.Chains[i] = c
		if err := a.saveLocked(); err != nil {
			a.data.Chains[i] = previous
			return promptChain{}, err
		}
		return c, nil
	}
	return promptChain{}, problem(404, "Rantai tidak ditemukan.")
}

func (a *App) deleteChainLocked(id string) error {
	for i := range a.data.Chains {
		if a.data.Chains[i].ID == id {
			previous := a.data.Chains
			a.data.Chains = slices.Delete(slices.Clone(a.data.Chains), i, i+1)
			if err := a.saveLocked(); err != nil {
				a.data.Chains = previous
				return err
			}
			return nil
		}
	}
	return problem(404, "Rantai tidak ditemukan.")
}

func (a *App) findChainLocked(id string) *promptChain {
	for i := range a.data.Chains {
		if a.data.Chains[i].ID == id {
			return &a.data.Chains[i]
		}
	}
	return nil
}

// runChainLocked menjalankan satu rantai: membuat pesan pemilik (teks
// awal) + pesan asisten per langkah (status typing), lalu goroutine
// menjalankan langkah berurutan. Pemanggil wajib memegang a.mu.
func (a *App) runChainLocked(id, text, roomID string) (any, error) {
	c := a.findChainLocked(id)
	if c == nil {
		return nil, problem(404, "Rantai tidak ditemukan.")
	}
	text = strings.TrimSpace(text)
	if text == "" || jsLength(text) > 20000 {
		return nil, problem(400, "Teks awal rantai wajib diisi, maksimal 20.000 karakter.")
	}
	r := a.data.activeRoom()
	if roomID != "" {
		r = a.data.findRoom(roomID)
		if r == nil {
			return nil, problem(400, "Ruang tidak ditemukan.")
		}
	}
	if r == nil {
		return nil, problem(500, "Ruang bawaan tidak tersedia.")
	}
	// Salin rantai agar goroutine tidak membaca data yang berubah.
	chain := *c
	chain.Steps = slices.Clone(c.Steps)
	text = a.redactLocked(text)
	previous := a.data
	a.data.Messages = append(a.data.Messages, &message{ID: uuid(), CreatedAt: now(), AuthorType: "owner", Text: text, Status: "completed", RoomID: r.ID, BranchID: r.activeBranch()})
	ids := make([]string, 0, len(chain.Steps))
	answers := make([]*message, 0, len(chain.Steps))
	for i, step := range chain.Steps {
		seatName := step.SeatCode
		if s := a.data.findSeat(step.SeatCode); s != nil {
			seatName = s.Name
		}
		m := &message{ID: uuid(), CreatedAt: now(), AuthorType: "seat", Seat: step.SeatCode, Status: "typing", StatusText: seatName + " menjalankan langkah rantai…", Label: "Rantai: " + chain.Name, ChainID: chain.ID, ChainStep: i + 1, RoomID: r.ID, BranchID: r.activeBranch()}
		a.data.Messages = append(a.data.Messages, m)
		answers = append(answers, m)
		ids = append(ids, m.ID)
	}
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	a.wg.Go(func() { a.runChainSteps(chain, answers, text) })
	return map[string]any{"chainId": chain.ID, "messages": ids}, nil
}

// runChainSteps menjalankan langkah rantai di goroutine. Langkah
// berurutan dengan Group yang sama (>0) berjalan paralel dengan
// input yang sama (fan-out); output mereka digabung menjadi input
// tahap berikutnya (fan-in). Kondisi langkah dievaluasi atas output
// tahap sebelumnya; langkah yang kondisinya tidak terpenuhi dilewati
// (output diteruskan). Panggilan gateway yang gagal dicoba ulang
// sampai Retries kali dengan backoff. Bila satu tahap gagal, tahap
// berikutnya dibatalkan karena inputnya tidak tersedia.
func (a *App) runChainSteps(chain promptChain, answers []*message, input string) {
	previousOutput := input
	i := 0
	for i < len(chain.Steps) {
		// Kumpulkan satu tahap: satu langkah biasa, atau rentetan
		// langkah dengan Group sama > 0.
		j := i + 1
		if chain.Steps[i].Group > 0 {
			for j < len(chain.Steps) && chain.Steps[j].Group == chain.Steps[i].Group {
				j++
			}
		}
		stage := chain.Steps[i:j]
		stageAnswers := answers[i:j]
		outputs := make([]string, len(stage))
		errs := make([]string, len(stage))
		var wg sync.WaitGroup
		for k, step := range stage {
			if !chainConditionMet(step.Condition, previousOutput) {
				a.finishChainMessage(stageAnswers[k], "Langkah dilewati (kondisi tidak terpenuhi).", "")
				outputs[k] = previousOutput
				continue
			}
			wg.Add(1)
			go func(k int, step chainStep) {
				defer wg.Done()
				outputs[k], errs[k] = a.runOneChainStep(step, stageAnswers[k], previousOutput)
			}(k, step)
		}
		wg.Wait()
		failed := false
		for _, e := range errs {
			if e != "" {
				failed = true
			}
		}
		if failed {
			a.cancelRemainingChainSteps(answers, j)
			return
		}
		if len(outputs) == 1 {
			previousOutput = outputs[0]
		} else {
			parts := make([]string, len(outputs))
			for k, out := range outputs {
				parts[k] = "[" + stage[k].SeatCode + "]\n" + out
			}
			previousOutput = strings.Join(parts, "\n\n---\n\n")
		}
		i = j
	}
}

// runOneChainStep menjalankan satu langkah (dengan retry) dan
// memfinalkan pesan langkahnya. Mengembalikan output atau teks error.
func (a *App) runOneChainStep(step chainStep, m *message, input string) (string, string) {
	a.mu.Lock()
	member := a.data.findSeat(step.SeatCode)
	var memberCopy seat
	var cfg settings
	if member != nil {
		memberCopy = *member
		cfg = a.data.Settings
		if model := memberCopy.modelForTask("chat"); model != "" {
			var resolved string
			cfg, resolved = a.data.resolveModelProviderLocked(cfg, model)
			memberCopy.Model = &resolved
		}
	}
	dataCopy := a.data
	a.mu.Unlock()
	if member == nil {
		a.finishChainMessage(m, "", "Kursi langkah rantai tidak ditemukan.")
		return "", "Kursi langkah rantai tidak ditemukan."
	}
	if memberCopy.Provider != "gateway" {
		a.finishChainMessage(m, "", "Kursi antrean Muse tidak dapat menjalankan langkah rantai.")
		return "", "Kursi antrean Muse tidak dapat menjalankan langkah rantai."
	}
	history := []gatewayMessage{
		{"system", a.systemPrompt(memberCopy, dataCopy)},
		{"user", step.Instruction + "\n\n" + input},
	}
	for k := range history {
		a.mu.Lock()
		history[k].Content = a.redactLocked(history[k].Content)
		a.mu.Unlock()
	}
	attempts := 1 + step.Retries
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			// Periksa pembatalan konteks antar percobaan (juga tanpa
			// backoff) agar retry tidak terus memukul gateway sesudah
			// aplikasi berhenti.
			if a.ctx.Err() != nil {
				a.finishChainMessage(m, "", "aplikasi berhenti")
				return "", "aplikasi berhenti"
			}
			if step.RetryBackoffMs > 0 {
				backoff := time.Duration(step.RetryBackoffMs*attempt) * time.Millisecond
				if backoff > 30*time.Second {
					backoff = 30 * time.Second
				}
				select {
				case <-a.ctx.Done():
					a.finishChainMessage(m, "", "aplikasi berhenti")
					return "", "aplikasi berhenti"
				case <-time.After(backoff):
				}
			}
		}
		reply, err := a.chat(a.ctx, cfg, memberCopy, history)
		if err == nil {
			output := strings.TrimSpace(reply)
			a.finishChainMessage(m, output, "")
			return output, ""
		}
		lastErr = err
	}
	a.mu.Lock()
	errText := a.redactLocked(publicError(lastErr))
	a.mu.Unlock()
	a.finishChainMessage(m, "", errText)
	return "", errText
}

// runChainSchedulesLocked menjalankan rantai terjadwal yang jatuh
// tempo (dipanggil dari tickLocked; pemanggil memegang a.mu).
func (a *App) runChainSchedulesLocked() {
	if len(a.data.Chains) == 0 {
		return
	}
	nowTime := time.Now()
	changed := false
	for i := range a.data.Chains {
		c := &a.data.Chains[i]
		if c.Schedule == "" || c.NextRunAt == "" {
			continue
		}
		next, err := parseScheduleTime(c.NextRunAt)
		if err != nil || next.After(nowTime) {
			continue
		}
		if _, err := a.runChainLocked(c.ID, c.ScheduleInput, c.ScheduleRoomID); err != nil {
			// Kegagalan permanen (mis. ruang jadwal sudah dihapus)
			// tidak boleh dicoba ulang tiap tick selamanya: lewati
			// kejadian ini dan majukan jadwal ke berikutnya.
			a.refreshChainNextRunLocked(c)
			changed = true
			continue
		}
		c.LastRunAt = now()
		a.refreshChainNextRunLocked(c)
		changed = true
	}
	if changed {
		a.saveLocked()
	}
}

// finishChainMessage memfinalkan satu pesan langkah rantai.
func (a *App) finishChainMessage(m *message, text, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	if errText != "" {
		m.Error = errText
		m.Status = "error"
	} else {
		m.Text = a.redactLocked(text)
		m.Status = "completed"
	}
	m.StatusText = ""
	a.saveJobLocked()
}

// cancelRemainingChainSteps menandai langkah-langkah sesudah langkah
// yang gagal sebagai error (inputnya tidak tersedia).
func (a *App) cancelRemainingChainSteps(answers []*message, from int) {
	for _, m := range answers[from:] {
		a.finishChainMessage(m, "", "Langkah rantai dibatalkan: langkah sebelumnya gagal.")
	}
}
