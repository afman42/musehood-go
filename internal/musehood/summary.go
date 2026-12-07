package musehood

const summaryLabel = "Ringkasan diskusi"
const summaryPrompt = "Ringkas seluruh diskusi di ruang ini sejauh ini untuk pemilik: keputusan yang diambil, fakta penting, dan hal yang masih terbuka. Tulis ringkas dan jelas dalam Bahasa Indonesia. Ringkasan ini akan dipakai sebagai konteks percakapan berikutnya."

// summarizeRoomLocked membuat pekerjaan ringkasan ruang oleh kursi integrator.
func (a *App) summarizeRoomLocked(roomID string) (*job, error) {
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
	for _, j := range a.data.Jobs {
		if j.RoomID == r.ID && j.Kind == "roomsum" && !jobTerminal(j) {
			return nil, problem(409, "Ringkasan ruang ini sedang dibuat.")
		}
	}
	j := &job{ID: uuid(), Prompt: summaryPrompt, Kind: "roomsum", CreatedAt: now(), Status: "processing",
		Steps: []step{{Seat: a.summarySeatLocked(), Kind: "roomsum", Status: "pending"}}, RoomID: r.ID, BranchID: r.activeBranch()}
	previous := a.data.clone()
	a.data.Jobs = append(a.data.Jobs, j)
	if err := a.saveLocked(); err != nil {
		a.data = previous
		return nil, err
	}
	a.advanceLocked(j)
	return j, nil
}

// autoCompactLocked memicu ringkasan otomatis bila ruang menumpuk 80 pesan
// baru sejak ringkasan terakhir (kompaksi konteks). Circuit breaker
// (Book 1 bab 6): ruang dengan 3 kegagalan ringkasan berurutan dilewati
// sampai ringkasan berhasil lagi, agar pemulihan tidak jadi loop mati.
func (a *App) autoCompactLocked() {
	for i := range a.data.Rooms {
		r := &a.data.Rooms[i]
		if a.compactFailures[r.ID] >= 3 {
			continue
		}
		count := 0
		for _, m := range a.data.Messages {
			if m.RoomID == r.ID && m.Status != "typing" && m.Status != "waiting" {
				count++
			}
		}
		if count-r.SummaryCount >= 80 {
			_, _ = a.summarizeRoomLocked(r.ID)
		}
	}
}
