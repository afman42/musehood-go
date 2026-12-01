package musehood

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// toolLogEndpoint menyajikan log audit tool kursi: entri terbaru dulu,
// dengan filter opsional ?seat=<kode|nama> dan ?tool=<nama> (tidak peka
// huruf besar/kecil), serta ?limit= (bawaan 100, maks maxToolLogEntries).
func (a *App) toolLogEndpoint(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxToolLogEntries {
		limit = maxToolLogEntries
	}
	seatFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("seat")))
	toolFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tool")))
	return a.respondLocked(200, func() (any, error) {
		entries := []toolLogEntry{}
		for i := len(a.data.ToolLog) - 1; i >= 0 && len(entries) < limit; i-- {
			entry := a.data.ToolLog[i]
			if seatFilter != "" && !strings.EqualFold(entry.SeatCode, seatFilter) && !strings.EqualFold(entry.SeatName, seatFilter) {
				continue
			}
			if toolFilter != "" && !strings.EqualFold(entry.Tool, toolFilter) {
				continue
			}
			entries = append(entries, entry)
		}
		return map[string]any{"entries": entries}, nil
	})
}
