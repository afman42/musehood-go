package musehood

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

const defaultRoomID = "room-utama"

var defaultSeats = []struct{ code, name, role string }{
	{"MUSE", "Muse", "Admin dan Integrasi"}, {"M10", "Opus", "Perencana"}, {"M01", "Plamo", "Pelaksana"},
	{"M02", "GLM", "Peninjau"}, {"M03", "Argon", "Visual"}, {"M04", "Deepseek", "Penasihat"}, {"M05", "Fable", "Analis Data"},
}
var badName = regexp.MustCompile(`[@\x00-\x1f]`)
var badSetting = regexp.MustCompile(`[\r\n\x00]`)

func ptr[T any](value T) *T { return &value }
func now() string           { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func jsLength(s string) int { return len(utf16.Encode([]rune(s))) }
func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// defaultData adalah data awal untuk instalasi baru.
func defaultData() data {
	d := data{Version: 1, Group: identity{"Musehood", "/avatars/group.svg"}, Owner: owner{identity{"Arman", "/avatars/owner.svg"}, true}, Settings: settings{RoundRobin: true, ReviewLevel: "Sedang"}, Messages: []*message{}, Jobs: []*job{}, Rooms: []room{{ID: defaultRoomID, Name: "Utama", CreatedAt: now()}}, ActiveRoomID: defaultRoomID}
	for _, def := range defaultSeats {
		s := seat{identity: identity{def.name, "/avatars/" + strings.ToLower(def.code) + ".svg"}, Code: def.code, Role: def.role, Provider: "gateway", Model: ptr(""), Present: true}
		if s.Code == "MUSE" {
			s.Provider = "muse"
			s.Model = nil
		}
		d.Seats = append(d.Seats, s)
	}
	d.migrateProviders()
	return d
}

func loadData(dir string) (data, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if errors.Is(err, os.ErrNotExist) {
		return defaultData(), nil
	}
	if err != nil {
		return data{}, err
	}
	d, err := parseData(raw)
	if err == nil {
		return d, nil
	}
	// data.json korup: pulihkan dari cadangan terbaru di backups/,
	// jangan langsung menyerah. Berkas korup dikarantina (bukan
	// ditimpa diam-diam) dan data pulih langsung ditulis kembali agar
	// restart berikut tidak mulai dari data kosong.
	recovered, backupName, recErr := tryRecoverFromBackups(dir, raw)
	if recErr != nil {
		return data{}, err
	}
	quarantine := filepath.Join(dir, "data.json.corrupt-"+time.Now().Format(autoBackupLayout))
	if rerr := os.Rename(filepath.Join(dir, "data.json"), quarantine); rerr != nil {
		if werr := os.WriteFile(quarantine, raw, 0o600); werr != nil {
			slog.Error("data.json korup tidak bisa dikarantina", "error", werr)
		}
	} else {
		slog.Warn("data.json korup dikarantina", "karantina", quarantine, "cadangan", backupName)
	}
	if werr := writeJSONFile(filepath.Join(dir, "data.json"), recovered); werr != nil {
		slog.Error("data pulih gagal ditulis kembali ke data.json", "error", werr)
	}
	return recovered, nil
}

// tryRecoverFromBackups mencoba memulihkan data dari cadangan terbaru
// di <dir>/backups saat berkas utama korup. Nama berkas cadangan
// berformat waktu sehingga urutan nama adalah urutan kronologis;
// cadangan yang tidak lolos validasi dilewati ke yang lebih lama.
// Rahasia diselamatkan dari bytes korup bila masih bisa dibaca.
func tryRecoverFromBackups(dir string, corruptRaw []byte) (data, string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		return data{}, "", err
	}
	names := []string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), "backup-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	var lastErr error
	for i := len(names) - 1; i >= 0; i-- {
		raw, err := os.ReadFile(filepath.Join(dir, "backups", names[i]))
		if err != nil {
			lastErr = err
			continue
		}
		d, err := parseData(raw)
		if err != nil {
			lastErr = err
			continue
		}
		salvaged := salvageSecrets(corruptRaw, &d)
		slog.Warn("data utama korup; dipulihkan dari cadangan", "cadangan", names[i], "rahasiaDiselamatkan", salvaged)
		if d.WorkerToken == "" {
			slog.Warn("token pekerja tidak terselamatkan; token baru dibuat saat start — pekerja Muse perlu token baru")
		}
		return d, names[i], nil
	}
	if lastErr == nil {
		lastErr = errors.New("tidak ada cadangan di backups/")
	}
	return data{}, "", lastErr
}

// salvageSecrets mengisi rahasia yang dikosongkan cadangan dari berkas
// korup, bila berkas itu masih JSON sintaks valid (mis. gagal validasi
// karena urutan kursi, bukan karena terpotong). Bila JSON-nya sendiri
// rusak, tidak ada yang bisa diselamatkan dan pemulihan jalan dengan
// rahasia kosong — pemilik harus mengisi ulang PIN/kunci. Mengembalikan
// daftar nama rahasia yang berhasil diselamatkan (untuk log).
func salvageSecrets(corruptRaw []byte, d *data) []string {
	var raw struct {
		Settings struct {
			APIKey           string `json:"apiKey"`
			PINHash          string `json:"pinHash"`
			TOTPSecret       string `json:"totpSecret"`
			TOTPLastCounter  uint64 `json:"totpLastCounter"`
			APIToken         string `json:"apiToken"`
			TelegramBotToken string `json:"telegramBotToken"`
			GitHubToken      string `json:"githubToken"`
			MCPServers       []struct {
				Name    string            `json:"name"`
				Env     map[string]string `json:"env"`
				Headers map[string]string `json:"headers"`
			} `json:"mcpServers"`
		} `json:"settings"`
		Providers []struct {
			ID     string `json:"id"`
			APIKey string `json:"apiKey"`
		} `json:"providers"`
		WorkerToken string `json:"workerToken"`
	}
	if json.Unmarshal(corruptRaw, &raw) != nil {
		return nil
	}
	salvaged := []string{}
	fill := func(name string, dst *string, src string) {
		if *dst == "" && src != "" {
			*dst = src
			salvaged = append(salvaged, name)
		}
	}
	fill("apiKey", &d.Settings.APIKey, raw.Settings.APIKey)
	fill("pinHash", &d.Settings.PINHash, raw.Settings.PINHash)
	fill("totpSecret", &d.Settings.TOTPSecret, raw.Settings.TOTPSecret)
	fill("apiToken", &d.Settings.APIToken, raw.Settings.APIToken)
	fill("telegramBotToken", &d.Settings.TelegramBotToken, raw.Settings.TelegramBotToken)
	fill("githubToken", &d.Settings.GitHubToken, raw.Settings.GitHubToken)
	fill("workerToken", &d.WorkerToken, raw.WorkerToken)
	if d.Settings.TOTPLastCounter == 0 && raw.Settings.TOTPLastCounter != 0 {
		d.Settings.TOTPLastCounter = raw.Settings.TOTPLastCounter
		salvaged = append(salvaged, "totpLastCounter")
	}
	for _, rp := range raw.Providers {
		for i := range d.Providers {
			if d.Providers[i].ID == rp.ID {
				fill("provider:"+rp.ID, &d.Providers[i].APIKey, rp.APIKey)
			}
		}
	}
	for _, rs := range raw.Settings.MCPServers {
		for i := range d.Settings.MCPServers {
			if d.Settings.MCPServers[i].Name != rs.Name {
				continue
			}
			for key, value := range rs.Env {
				if value == "" {
					continue
				}
				if d.Settings.MCPServers[i].Env == nil {
					d.Settings.MCPServers[i].Env = map[string]string{}
				}
				if d.Settings.MCPServers[i].Env[key] == "" {
					d.Settings.MCPServers[i].Env[key] = value
					salvaged = append(salvaged, "mcp:"+rs.Name+":"+key)
				}
			}
			for key, value := range rs.Headers {
				if value == "" {
					continue
				}
				if d.Settings.MCPServers[i].Headers == nil {
					d.Settings.MCPServers[i].Headers = map[string]string{}
				}
				if d.Settings.MCPServers[i].Headers[key] == "" {
					d.Settings.MCPServers[i].Headers[key] = value
					salvaged = append(salvaged, "mcp:"+rs.Name+":"+key)
				}
			}
		}
	}
	return salvaged
}

// parseData memvalidasi dan memigrasi blob JSON data (dipakai backend
// JSON dan SQLite, fitur 34).
func parseData(raw []byte) (data, error) {
	var d data
	var structure struct {
		Settings *settings `json:"settings"`
	}
	if json.Unmarshal(raw, &structure) != nil || structure.Settings == nil || json.Unmarshal(raw, &d) != nil || len(d.Seats) < 7 || d.Messages == nil {
		return d, errors.New("data.json tidak valid; pulihkan dari salinan sebelum menjalankan server")
	}
	for i, def := range defaultSeats {
		s := &d.Seats[i]
		if s.Code != def.code {
			return d, errors.New("urutan kursi data.json tidak valid")
		}
		if strings.TrimSpace(s.Role) == "" {
			s.Role = def.role
		}
		if s.Provider != "muse" && s.Provider != "gateway" {
			if s.Code == "MUSE" {
				s.Provider = "muse"
			} else {
				s.Provider = "gateway"
			}
		}
		if s.Provider == "gateway" && s.Model == nil {
			s.Model = ptr("")
		}
	}
	// Custom seats (index 7+) must have unique codes and names; codes start with "C".
	seenCodes := map[string]bool{}
	seenNames := map[string]bool{}
	for i := range d.Seats {
		s := &d.Seats[i]
		if seenCodes[s.Code] {
			return d, errors.New("kode kursi data.json tidak unik")
		}
		seenCodes[s.Code] = true
		name := strings.ToLower(strings.TrimSpace(s.Name))
		if name == "" || seenNames[name] {
			return d, errors.New("nama kursi data.json tidak valid atau tidak unik")
		}
		seenNames[name] = true
		if i >= len(defaultSeats) {
			if !strings.HasPrefix(s.Code, "C") {
				return d, errors.New("kode kursi custom data.json harus diawali C")
			}
			if s.Provider != "muse" && s.Provider != "gateway" {
				s.Provider = "gateway"
			}
			if s.Provider == "gateway" && s.Model == nil {
				s.Model = ptr("")
			}
		}
	}
	if d.Settings.IntegratorSeat != "" && d.findSeat(d.Settings.IntegratorSeat) == nil {
		d.Settings.IntegratorSeat = ""
	}
	if d.Jobs == nil {
		d.Jobs = []*job{}
	}
	for _, m := range d.Messages {
		if m == nil {
			return d, errors.New("pesan data.json tidak valid")
		}
	}
	for _, j := range d.Jobs {
		if j == nil || j.Index < 0 || j.Index > len(j.Steps) {
			return d, errors.New("pekerjaan data.json tidak valid")
		}
		for _, s := range j.Steps {
			if j.Status != "completed" && d.findSeat(s.Seat) == nil {
				return d, errors.New("kursi pekerjaan data.json tidak valid")
			}
		}
	}
	seenProviders := map[string]bool{}
	for i := range d.Providers {
		p := &d.Providers[i]
		if p.ID == "" || seenProviders[p.ID] {
			return d, errors.New("ID provider data.json tidak valid atau tidak unik")
		}
		seenProviders[p.ID] = true
		if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.BaseURL) == "" {
			return d, errors.New("provider data.json tidak valid")
		}
	}
	d.recoverOrphanedWork()
	d.migrateRooms()
	d.migrateProviders()
	return d, nil
}

// recoverOrphanedWork memulihkan pekerjaan yang terhenti di tengah jalan
// (server dimulai ulang saat balasan sedang diproses, mis. rotasi tunnel
// yang me-restart service): pesan kursi berstatus typing/waiting dan job
// processing/waiting ditandai error agar tidak menggantung selamanya di UI.
func (d *data) recoverOrphanedWork() {
	for _, m := range d.Messages {
		if m.Status == "typing" || m.Status == "waiting" {
			m.Status = "error"
			m.StatusText = ""
			if m.Error == "" {
				m.Error = "Balasan terhenti karena server dimulai ulang."
			}
		}
	}
	for _, j := range d.Jobs {
		if j.Status == "processing" || j.Status == "waiting" {
			j.Status = "error"
			if j.CompletedAt == "" {
				j.CompletedAt = now()
			}
		}
	}
}

// migrateRooms memastikan selalu ada minimal satu ruang dan semua pesan,
// pekerjaan punya RoomID yang valid. Data lama (sebelum
// fitur multi-ruang) dipindah ke ruang bawaan "Utama". Dijalankan setiap
// kali data dimuat; hasilnya menetap saat data berikutnya disimpan.
func (d *data) migrateRooms() {
	seen := map[string]bool{}
	rooms := make([]room, 0, len(d.Rooms))
	for _, r := range d.Rooms {
		r.Name = strings.TrimSpace(r.Name)
		if r.ID == "" || seen[r.ID] || r.Name == "" {
			continue
		}
		seen[r.ID] = true
		codes := make([]string, 0, len(r.SeatCodes))
		for _, code := range r.SeatCodes {
			if d.findSeat(code) != nil && !slices.Contains(codes, code) {
				codes = append(codes, code)
			}
		}
		r.SeatCodes = codes
		order := make([]string, 0, len(r.SeatOrder))
		for _, code := range r.SeatOrder {
			if d.findSeat(code) != nil && !slices.Contains(order, code) {
				order = append(order, code)
			}
		}
		r.SeatOrder = order
		rooms = append(rooms, r)
	}
	if len(rooms) == 0 {
		rooms = []room{{ID: defaultRoomID, Name: "Utama", CreatedAt: now()}}
	}
	d.Rooms = rooms
	if d.findRoom(d.ActiveRoomID) == nil {
		d.ActiveRoomID = d.Rooms[0].ID
	}
	// Ruang aktif tidak boleh berstatus arsip.
	if active := d.findRoom(d.ActiveRoomID); active != nil {
		active.Archived = false
	}
	for _, m := range d.Messages {
		if d.findRoom(m.RoomID) == nil {
			m.RoomID = d.Rooms[0].ID
		}
	}
	for _, j := range d.Jobs {
		if d.findRoom(j.RoomID) == nil {
			j.RoomID = d.Rooms[0].ID
		}
	}
	if d.Presets == nil {
		d.Presets = []seatPreset{}
	}
	if d.Stats == nil {
		d.Stats = map[string]*usageStat{}
	}
}

func (d *data) findRoom(id string) *room {
	for i := range d.Rooms {
		if d.Rooms[i].ID == id {
			return &d.Rooms[i]
		}
	}
	return nil
}

// activeRoom mengembalikan ruang aktif; bila ID aktif tidak valid, ruang
// pertama dipakai (migrateRooms menjaga invariant ini, ini pengaman saja).
func (d *data) activeRoom() *room {
	if r := d.findRoom(d.ActiveRoomID); r != nil {
		return r
	}
	if len(d.Rooms) > 0 {
		return &d.Rooms[0]
	}
	return nil
}

// roomSeatCodes mengembalikan kode kursi peserta ruang. Bila ruang punya
// SeatOrder, urutan itu dipakai lebih dulu (hanya kursi peserta), lalu
// kursi peserta lain yang belum tercantum menyusul dalam urutan global.
// SeatCodes kosong berarti semua kursi ikut.
func (d *data) roomSeatCodes(r *room) []string {
	codes := []string{}
	if r != nil {
		for _, code := range r.SeatOrder {
			if d.roomHasSeat(r, code) && !slices.Contains(codes, code) {
				codes = append(codes, code)
			}
		}
	}
	for _, s := range d.Seats {
		if r == nil || len(r.SeatCodes) == 0 || slices.Contains(r.SeatCodes, s.Code) {
			if !slices.Contains(codes, s.Code) {
				codes = append(codes, s.Code)
			}
		}
	}
	return codes
}

func (d *data) roomHasSeat(r *room, code string) bool {
	if r == nil || len(r.SeatCodes) == 0 {
		return d.findSeat(code) != nil
	}
	return slices.Contains(r.SeatCodes, code)
}

func newRoomID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "room-" + hex.EncodeToString(b[:])
}

func newPresetID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "preset-" + hex.EncodeToString(b[:])
}

func writeJSONFile(file string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(file), ".musehood-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(append(raw, '\n'))
	// Sync sebelum rename: tanpa fsync, crash daya bisa meninggalkan
	// berkas kosong/parsial meski rename sudah terlihat berhasil.
	syncErr := temp.Sync()
	if err := errors.Join(writeErr, syncErr, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), file)
}
func (a *App) saveLocked() error {
	a.markFTDirty()
	return a.persistLocked(a.data)
}

// clone menyalin data secara dalam: tiap slice, map, dan pointer disalin
// sendiri agar salinan tidak berbagi penyimpanan dengan aslinya. Dipakai
// snapshot rollback gagal-simpan: `previous := a.data` hanya menyalin
// header, sehingga mutasi elemen (isi pesan, memori kursi, entri map)
// tidak bisa dibatalkan walau a.data dikembalikan. Satu-satunya yang
// tidak disalin adalah job.docSources — data memori per langkah yang
// diturunkan ulang saat langkah berikutnya jalan.
func (d data) clone() data {
	out := d
	out.Seats = cloneSeats(d.Seats)
	out.Settings = d.Settings.clone()
	out.Providers = slices.Clone(d.Providers)
	out.Messages = cloneMessages(d.Messages)
	out.Jobs = cloneJobs(d.Jobs)
	if d.Connection != nil {
		c := *d.Connection
		c.Models = slices.Clone(c.Models)
		out.Connection = &c
	}
	out.Rooms = cloneRooms(d.Rooms)
	out.Presets = clonePresets(d.Presets)
	out.Stats = cloneStats(d.Stats)
	out.Scheduled = slices.Clone(d.Scheduled)
	out.ToolLog = slices.Clone(d.ToolLog)
	out.DailyUsage = cloneDailyUsage(d.DailyUsage)
	out.ProviderDailyUsage = cloneDailyUsage(d.ProviderDailyUsage)
	out.SkillUsage = maps.Clone(d.SkillUsage)
	out.LoginLog = slices.Clone(d.LoginLog)
	out.TelegramPrefsByChat = maps.Clone(d.TelegramPrefsByChat)
	out.Documents = cloneDocuments(d.Documents)
	out.Memories = cloneMemories(d.Memories)
	out.HubMessages = slices.Clone(d.HubMessages)
	out.Delegations = slices.Clone(d.Delegations)
	return out
}

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	return ptr(*p)
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	return ptr(*p)
}

func cloneSeats(in []seat) []seat {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		if out[i].Model != nil {
			out[i].Model = ptr(*out[i].Model)
		}
		if out[i].AutoMemory != nil {
			out[i].AutoMemory = ptr(*out[i].AutoMemory)
		}
		if out[i].Health != nil {
			h := *out[i].Health
			out[i].Health = &h
		}
		out[i].FallbackModels = slices.Clone(out[i].FallbackModels)
		out[i].DisabledTools = slices.Clone(out[i].DisabledTools)
		out[i].Skills = slices.Clone(out[i].Skills)
	}
	return out
}

func (s settings) clone() settings {
	out := s
	out.ToolsEnabled = cloneBoolPtr(s.ToolsEnabled)
	out.CodeToolEnabled = cloneBoolPtr(s.CodeToolEnabled)
	out.SkillsEnabled = cloneBoolPtr(s.SkillsEnabled)
	out.StreamingEnabled = cloneBoolPtr(s.StreamingEnabled)
	out.ResponseCacheEnabled = cloneBoolPtr(s.ResponseCacheEnabled)
	out.ChainReplies = cloneBoolPtr(s.ChainReplies)
	out.WebhookEnabled = cloneBoolPtr(s.WebhookEnabled)
	out.ToolHooks = cloneBoolPtr(s.ToolHooks)
	out.AutoReview = cloneBoolPtr(s.AutoReview)
	out.DailySummaryEnabled = cloneBoolPtr(s.DailySummaryEnabled)
	out.AutoBackupEnabled = cloneBoolPtr(s.AutoBackupEnabled)
	out.EventLogEnabled = cloneBoolPtr(s.EventLogEnabled)
	out.ModelHealthMinutes = cloneIntPtr(s.ModelHealthMinutes)
	out.MemoryEnabled = cloneBoolPtr(s.MemoryEnabled)
	out.OnDemandTools = cloneBoolPtr(s.OnDemandTools)
	out.NativeToolsEnabled = cloneBoolPtr(s.NativeToolsEnabled)
	out.LoadBalanceProviders = cloneBoolPtr(s.LoadBalanceProviders)
	out.ParallelMode = cloneBoolPtr(s.ParallelMode)
	out.CrossVerifyEnabled = cloneBoolPtr(s.CrossVerifyEnabled)
	out.MCPServers = cloneMCPServers(s.MCPServers)
	out.LSPServers = maps.Clone(s.LSPServers)
	out.ToolPolicies = maps.Clone(s.ToolPolicies)
	out.ShellRules = slices.Clone(s.ShellRules)
	return out
}

func cloneMCPServers(in []mcpServerConfig) []mcpServerConfig {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		out[i].Args = slices.Clone(out[i].Args)
		out[i].Env = maps.Clone(out[i].Env)
		out[i].Headers = maps.Clone(out[i].Headers)
	}
	return out
}

func cloneMessages(in []*message) []*message {
	if in == nil {
		return nil
	}
	out := make([]*message, len(in))
	for i, m := range in {
		if m == nil {
			continue
		}
		c := *m
		c.Reactions = slices.Clone(m.Reactions)
		c.ToolsUsed = slices.Clone(m.ToolsUsed)
		c.Sources = slices.Clone(m.Sources)
		c.ToolCalls = slices.Clone(m.ToolCalls)
		c.Tags = slices.Clone(m.Tags)
		if m.Attachment != nil {
			a := *m.Attachment
			c.Attachment = &a
		}
		if m.Rollout != nil {
			r := *m.Rollout
			r.ToolsUsed = slices.Clone(m.Rollout.ToolsUsed)
			r.FilesChanged = slices.Clone(m.Rollout.FilesChanged)
			if m.Rollout.CrossVerify != nil {
				cv := *m.Rollout.CrossVerify
				cv.Tools = slices.Clone(m.Rollout.CrossVerify.Tools)
				r.CrossVerify = &cv
			}
			c.Rollout = &r
		}
		out[i] = &c
	}
	return out
}

func cloneJobs(in []*job) []*job {
	if in == nil {
		return nil
	}
	out := make([]*job, len(in))
	for i, j := range in {
		if j == nil {
			continue
		}
		c := *j
		c.Steps = slices.Clone(j.Steps)
		c.docSources = nil
		out[i] = &c
	}
	return out
}

func cloneRooms(in []room) []room {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		out[i].SeatCodes = slices.Clone(out[i].SeatCodes)
		out[i].SeatOrder = slices.Clone(out[i].SeatOrder)
		out[i].DisabledTools = slices.Clone(out[i].DisabledTools)
		out[i].PendingInputs = slices.Clone(out[i].PendingInputs)
		out[i].Checkpoints = slices.Clone(out[i].Checkpoints)
		out[i].Todos = slices.Clone(out[i].Todos)
	}
	return out
}

func clonePresets(in []seatPreset) []seatPreset {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		seats := slices.Clone(out[i].Seats)
		for k := range seats {
			if seats[k].Model != nil {
				seats[k].Model = ptr(*seats[k].Model)
			}
			seats[k].FallbackModels = slices.Clone(seats[k].FallbackModels)
			seats[k].DisabledTools = slices.Clone(seats[k].DisabledTools)
			seats[k].Skills = slices.Clone(seats[k].Skills)
		}
		out[i].Seats = seats
	}
	return out
}

func cloneStats(in map[string]*usageStat) map[string]*usageStat {
	if in == nil {
		return nil
	}
	out := make(map[string]*usageStat, len(in))
	for k, v := range in {
		if v == nil {
			out[k] = nil
			continue
		}
		c := *v
		out[k] = &c
	}
	return out
}

func cloneDailyUsage(in map[string]map[string]*dailyUsage) map[string]map[string]*dailyUsage {
	if in == nil {
		return nil
	}
	out := make(map[string]map[string]*dailyUsage, len(in))
	for date, perSeat := range in {
		if perSeat == nil {
			out[date] = nil
			continue
		}
		inner := make(map[string]*dailyUsage, len(perSeat))
		for code, u := range perSeat {
			if u == nil {
				inner[code] = nil
				continue
			}
			c := *u
			inner[code] = &c
		}
		out[date] = inner
	}
	return out
}

func cloneDocuments(in []roomDocument) []roomDocument {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		out[i].Chunks = slices.Clone(out[i].Chunks)
	}
	return out
}

func cloneMemories(in []durableMemory) []durableMemory {
	if in == nil {
		return nil
	}
	out := slices.Clone(in)
	for i := range out {
		out[i].Tags = slices.Clone(out[i].Tags)
	}
	return out
}
