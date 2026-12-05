package musehood

import (
	"strings"
)

type searchFilters struct {
	Seat            string // "" semua, "owner", atau kode kursi
	Room            string // "" semua ruang
	From            string // YYYY-MM-DD inklusif
	To              string // YYYY-MM-DD inklusif
	HasImage        bool
	IncludeArchived bool   // sertakan ruang arsip (fitur 18)
	Tag             string // filter tag pesan (fitur 17)
}

func (f searchFilters) active() bool {
	return f.Seat != "" || f.Room != "" || f.From != "" || f.To != "" || f.HasImage || f.IncludeArchived || f.Tag != ""
}

// filterMessagesLocked mengembalikan pesan yang cocok dengan kata kunci
// dan filter, urut seperti tersimpan. limit <= 0 berarti tanpa batas.
// Dipakai pencarian (/api/search) dan ekspor per topik (/api/export).
// Pemanggil wajib memegang a.mu.
func (a *App) filterMessagesLocked(q string, f searchFilters, limit int) []*message {
	q = strings.ToLower(strings.TrimSpace(q))
	matched := []*message{}
	if q == "" && !f.active() {
		return matched
	}
	// Indeks full-text (fitur 35): kandidat dari indeks digabung dengan
	// kecocokan frasa substring agar perilaku lama tidak hilang.
	var candidates map[string]bool
	indexApplies := false
	if q != "" {
		candidates, indexApplies = a.ftCandidatesLocked(q)
	}
	for _, m := range a.data.Messages {
		if q != "" {
			phrase := strings.Contains(strings.ToLower(m.Text), q)
			if indexApplies {
				if !candidates[m.ID] && !phrase {
					continue
				}
			} else if !phrase {
				continue
			}
		}
		if f.Seat == "owner" && m.AuthorType != "owner" {
			continue
		}
		if f.Seat != "" && f.Seat != "owner" && m.Seat != f.Seat {
			continue
		}
		if f.Room != "" && m.RoomID != f.Room {
			continue
		}
		date := m.CreatedAt
		if len(date) > 10 {
			date = date[:10]
		}
		if f.From != "" && date < f.From {
			continue
		}
		if f.To != "" && date > f.To {
			continue
		}
		if f.HasImage && m.ImageURL == "" && (m.Attachment == nil || !strings.HasPrefix(m.Attachment.Mime, "image/")) {
			continue
		}
		if f.Tag != "" {
			found := false
			for _, tag := range m.Tags {
				if strings.EqualFold(tag, f.Tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if !f.IncludeArchived {
			if r := a.data.findRoom(m.RoomID); r != nil && r.Archived {
				continue
			}
		}
		matched = append(matched, m)
		if limit > 0 && len(matched) >= limit {
			break
		}
	}
	return matched
}

func (a *App) searchLocked(q string, f searchFilters) any {
	results := []map[string]any{}
	for _, m := range a.filterMessagesLocked(q, f, 100) {
		roomName := ""
		if r := a.data.findRoom(m.RoomID); r != nil {
			roomName = r.Name
		}
		author := m.Seat
		if m.AuthorType == "owner" {
			author = a.data.Owner.Name
		} else if s := a.data.findSeat(m.Seat); s != nil {
			author = s.Name
		}
		results = append(results, map[string]any{"id": m.ID, "roomId": m.RoomID, "roomName": roomName, "author": author, "text": m.Text, "createdAt": m.CreatedAt})
	}
	return map[string]any{"results": results}
}

// --- Cadangkan & pulihkan ---
