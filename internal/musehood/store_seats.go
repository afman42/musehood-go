package musehood

import (
	"fmt"
	"slices"
	"strings"
)

func (d *data) findSeat(code string) *seat {
	for i := range d.Seats {
		if d.Seats[i].Code == code {
			return &d.Seats[i]
		}
	}
	return nil
}
func isBuiltinSeat(code string) bool {
	for _, def := range defaultSeats {
		if def.code == code {
			return true
		}
	}
	return false
}

// createSeatLocked adds a custom seat (code C01, C02, ...). Caller must hold a.mu.
func (a *App) createSeatLocked(name, role, model string) (*seat, error) {
	name = strings.TrimSpace(name)
	if name == "" || jsLength(name) > 40 || badName.MatchString(name) {
		return nil, problem(400, "Nama kursi wajib diisi, maksimal 40 karakter, tanpa @ atau baris baru.")
	}
	role = strings.TrimSpace(role)
	if role == "" || jsLength(role) > 80 || badName.MatchString(role) {
		return nil, problem(400, "Peran kursi wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
	}
	model = strings.TrimSpace(model)
	if jsLength(model) > 200 || badSetting.MatchString(model) {
		return nil, problem(400, "Nama model tidak valid.")
	}
	lower := strings.ToLower(name)
	for _, s := range a.data.Seats {
		if strings.ToLower(s.Name) == lower {
			return nil, problem(400, "Nama kursi sudah dipakai. Pilih nama lain agar @mention tidak ambigu.")
		}
	}
	code := ""
	for n := 1; n < 100; n++ {
		candidate := fmt.Sprintf("C%02d", n)
		if a.data.findSeat(candidate) == nil {
			code = candidate
			break
		}
	}
	if code == "" {
		return nil, problem(400, "Jumlah kursi custom sudah mencapai batas.")
	}
	next := a.data
	next.Seats = slices.Clone(next.Seats)
	created := seat{identity: identity{name, "/avatars/custom.svg"}, Code: code, Role: role, Provider: "gateway", Model: ptr(model), Present: true}
	next.Seats = append(next.Seats, created)
	if err := a.persistLocked(next); err != nil {
		return nil, err
	}
	a.data = next
	return a.data.findSeat(code), nil
}

// deleteSeatLocked removes a custom seat. Caller must hold a.mu.
func (a *App) deleteSeatLocked(code string) error {
	if isBuiltinSeat(code) {
		return problem(400, "Kursi bawaan tidak dapat dihapus.")
	}
	index := -1
	for i := range a.data.Seats {
		if a.data.Seats[i].Code == code {
			index = i
			break
		}
	}
	if index < 0 {
		return problem(404, "Kursi tidak ditemukan.")
	}
	for _, j := range a.data.Jobs {
		if j.Status != "completed" && j.Status != "error" {
			for _, s := range j.Steps {
				if s.Seat == code {
					return problem(409, "Kursi sedang dipakai tugas yang berjalan. Tunggu tugas selesai.")
				}
			}
		}
	}
	next := a.data
	next.Seats = slices.Clone(next.Seats)
	next.Seats = append(next.Seats[:index], next.Seats[index+1:]...)
	if next.Settings.IntegratorSeat == code {
		next.Settings.IntegratorSeat = ""
	}
	if err := a.persistLocked(next); err != nil {
		return err
	}
	a.data = next
	return nil
}
