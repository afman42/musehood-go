package musehood

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	return parseData(raw)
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
	if d.Task != nil && (d.Task.Status == "processing" || d.Task.Status == "waiting") {
		d.Task = nil
	}
}

// migrateRooms memastikan selalu ada minimal satu ruang dan semua pesan,
// pekerjaan, serta tugas aktif punya RoomID yang valid. Data lama (sebelum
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
	if d.Task != nil && d.findRoom(d.Task.RoomID) == nil {
		d.Task.RoomID = d.Rooms[0].ID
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
