package musehood

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
)

func mustJSON(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

// slugifyFilename mengubah nama ruang menjadi slug aman untuk nama file
// ekspor: huruf kecil, spasi dan karakter lain menjadi tanda hubung.
func slugifyFilename(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteRune('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "ruang"
	}
	return slug
}

// exportChat streams the whole conversation as JSON or Markdown download.
// API keys never leave the app: settings are exported through the same
// redaction path as GET /api/state.
func (a *App) exportChat(w http.ResponseWriter, r *http.Request) {
	if err := method(w, r, http.MethodGet); err != nil {
		a.writeJSON(w, r, 0, nil, err)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "md" && format != "html" && format != "markdown" && format != "pdf" {
		a.writeJSON(w, r, 0, nil, problem(400, "Format ekspor harus json, md, html, markdown, atau pdf."))
		return
	}
	// Ekspor per topik: parameter pencarian yang sama dengan /api/search
	// (q, seat, from, to, hasImage, tag) menyaring pesan yang diekspor.
	// Tanpa parameter room, topik dicari di semua ruang.
	query := r.URL.Query()
	topicMode := query.Get("message") == "" && (query.Get("q") != "" || query.Get("seat") != "" || query.Get("from") != "" || query.Get("to") != "" || query.Get("hasImage") == "1" || query.Get("tag") != "")
	a.mu.Lock()
	rm := a.data.activeRoom()
	if roomID := query.Get("room"); roomID != "" {
		rm = a.data.findRoom(roomID)
	}
	if rm == nil && !topicMode {
		a.mu.Unlock()
		a.writeJSON(w, r, 0, nil, problem(400, "Ruang tidak ditemukan."))
		return
	}
	roomName := "Semua ruang"
	roomMessages := []*message{}
	if topicMode {
		filters := searchFilters{
			Seat:            query.Get("seat"),
			Room:            query.Get("room"),
			From:            query.Get("from"),
			To:              query.Get("to"),
			HasImage:        query.Get("hasImage") == "1",
			IncludeArchived: query.Get("includeArchived") == "1",
			Tag:             query.Get("tag"),
		}
		roomMessages = a.filterMessagesLocked(query.Get("q"), filters, 0)
		if rm != nil && filters.Room != "" {
			roomName = rm.Name
		}
	} else {
		roomName = rm.Name
		for _, m := range a.data.Messages {
			if m.RoomID == rm.ID {
				roomMessages = append(roomMessages, m)
			}
		}
	}
	// Ekspor satu diskusi (fitur 16): pesan terpilih + semua pesan dalam
	// pekerjaan yang sama; pesan pemilik tanpa jobId memakai balasan
	// berikutnya sampai pesan pemilik berikutnya.
	filenamePrefix := "riwayat-musehood"
	if topicMode {
		filenamePrefix = "topik-musehood"
	}
	if messageID := r.URL.Query().Get("message"); messageID != "" {
		targetIdx := -1
		for i, m := range roomMessages {
			if m.ID == messageID {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			a.mu.Unlock()
			a.writeJSON(w, r, 0, nil, problem(400, "Pesan untuk ekspor tidak ditemukan."))
			return
		}
		target := roomMessages[targetIdx]
		filtered := []*message{}
		switch {
		case target.JobID != "":
			for _, m := range roomMessages {
				if m.JobID == target.JobID {
					filtered = append(filtered, m)
				}
			}
		case target.AuthorType == "owner":
			filtered = append(filtered, target)
			for _, m := range roomMessages[targetIdx+1:] {
				if m.AuthorType == "owner" {
					break
				}
				filtered = append(filtered, m)
			}
		default:
			filtered = append(filtered, target)
		}
		roomMessages = filtered
		filenamePrefix = "diskusi-musehood"
	}
	// Ekspor Markdown untuk Notion/Obsidian (fitur 29): frontmatter YAML,
	// judul ruang, tiap pesan sebagai blok "### Nama — jam", gambar
	// sebagai tautan relatif.
	if format == "markdown" {
		seatNames := map[string]string{}
		for _, s := range a.data.Seats {
			seatNames[s.Code] = s.Name
		}
		ownerName := a.data.Owner.Name
		exported := make([]*message, len(roomMessages))
		copy(exported, roomMessages)
		a.mu.Unlock()
		today := time.Now().Format("2006-01-02")
		filename := slugifyFilename(roomName) + "-" + today + ".md"
		var buf bytes.Buffer
		buf.WriteString("---\n")
		fmt.Fprintf(&buf, "title: %q\n", roomName)
		fmt.Fprintf(&buf, "date: %s\n", today)
		buf.WriteString("tags: [musehood]\n---\n\n")
		fmt.Fprintf(&buf, "# %s\n\n", roomName)
		for _, m := range exported {
			name := ownerName
			if m.AuthorType == "owner" {
				if m.Author != "" {
					name = m.Author
				}
			} else if seatName, ok := seatNames[m.Seat]; ok {
				name = seatName
			} else if m.Seat != "" {
				name = m.Seat
			} else if m.Model != "" {
				name = m.Model
			}
			stamp, err := time.Parse(time.RFC3339Nano, m.CreatedAt)
			if err != nil {
				stamp = time.Time{}
			}
			fmt.Fprintf(&buf, "### %s — %s\n\n", name, stamp.Format("15:04"))
			if m.ImageURL != "" {
				fmt.Fprintf(&buf, "![gambar](%s)\n\n", m.ImageURL)
			}
			if m.Text != "" {
				fmt.Fprintf(&buf, "%s\n\n", m.Text)
			}
			if m.Error != "" {
				fmt.Fprintf(&buf, "> Error: %s\n\n", m.Error)
			}
		}
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write(buf.Bytes())
		return
	}
	rawState, err := json.Marshal(a.safeLocked(a.stateLocked()))
	rawMessages, merr := json.Marshal(a.safeLocked(roomMessages))
	a.mu.Unlock()
	if err != nil || merr != nil {
		a.writeJSON(w, r, 0, nil, problem(500, "Gagal menyusun ekspor."))
		return
	}
	stateMap := map[string]any{}
	if err := json.Unmarshal(rawState, &stateMap); err != nil {
		a.writeJSON(w, r, 0, nil, problem(500, "Gagal menyusun ekspor."))
		return
	}
	var roomMessagesAny []any
	if err := json.Unmarshal(rawMessages, &roomMessagesAny); err != nil {
		a.writeJSON(w, r, 0, nil, problem(500, "Gagal menyusun ekspor."))
		return
	}
	stateMap["messages"] = roomMessagesAny
	// Kunci API tidak ikut ter-export sama sekali (bukan hanya ter-mask).
	if settings, ok := stateMap["settings"].(map[string]any); ok {
		delete(settings, "apiKey")
	}

	if format == "json" {
		payload := map[string]any{
			"exportedAt": time.Now().Format(time.RFC3339),
			"room":       roomName,
			"group":      stateMap["group"],
			"owner":      stateMap["owner"],
			"seats":      stateMap["seats"],
			"settings":   stateMap["settings"],
			"messages":   stateMap["messages"],
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			a.writeJSON(w, r, 0, nil, problem(500, "Gagal menyusun ekspor."))
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filenamePrefix+".json\"")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(append(raw, '\n'))
		return
	}

	group, _ := stateMap["group"].(map[string]any)
	owner, _ := stateMap["owner"].(map[string]any)
	groupName, _ := group["name"].(string)
	ownerName, _ := owner["name"].(string)
	names := map[string]string{ownerName: ownerName}
	seats, _ := stateMap["seats"].([]any)
	for _, s := range seats {
		seat, _ := s.(map[string]any)
		code, _ := seat["code"].(string)
		name, _ := seat["name"].(string)
		names[code] = name
	}
	authorName := func(m map[string]any) string {
		authorType, _ := m["authorType"].(string)
		seat, _ := m["seat"].(string)
		if authorType == "owner" {
			return ownerName
		}
		if name, ok := names[seat]; ok {
			return name
		}
		return seat
	}
	messages, _ := stateMap["messages"].([]any)

	if format == "pdf" {
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filenamePrefix+".pdf\"")
		w.Header().Set("Content-Type", "application/pdf")
		w.Write(renderPDF(exportPDFLines(groupName, roomName, ownerName, messages, authorName)))
		return
	}

	if format == "html" {
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filenamePrefix+".html\"")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "<!DOCTYPE html><html lang=\"id\"><head><meta charset=\"utf-8\"><title>Riwayat %s — %s</title><style>body{font-family:system-ui,sans-serif;max-width:760px;margin:2rem auto;padding:0 1rem;line-height:1.5}h2{border-bottom:1px solid #ccc;padding-bottom:.3rem}.msg{margin:1rem 0}.meta{color:#666;font-size:.85em}.err{color:#b00;white-space:pre-wrap}pre{white-space:pre-wrap;font:inherit}@media print{body{margin:0}}</style></head><body>", html.EscapeString(groupName), html.EscapeString(roomName))
		fmt.Fprintf(&buf, "<h1>Riwayat %s — Ruang %s</h1><p>Pemilik: %s · Diekspor: %s</p>", html.EscapeString(groupName), html.EscapeString(roomName), html.EscapeString(ownerName), time.Now().Format("2006-01-02 15:04"))
		currentDay := ""
		for _, raw := range messages {
			m, _ := raw.(map[string]any)
			created, _ := m["createdAt"].(string)
			stamp, err := time.Parse(time.RFC3339Nano, created)
			if err != nil {
				stamp = time.Time{}
			}
			if day := stamp.Format("2006-01-02"); day != currentDay {
				currentDay = day
				fmt.Fprintf(&buf, "<h2>%s</h2>", day)
			}
			fmt.Fprintf(&buf, "<div class=\"msg\"><div class=\"meta\"><strong>%s</strong> — %s", html.EscapeString(authorName(m)), stamp.Format("15:04"))
			if label, ok := m["label"].(string); ok && label != "" {
				fmt.Fprintf(&buf, " [%s]", html.EscapeString(label))
			}
			buf.WriteString("</div>")
			if image, ok := m["imageUrl"].(string); ok && image != "" {
				fmt.Fprintf(&buf, "<p>[gambar: %s]</p>", html.EscapeString(image))
			}
			if text, ok := m["text"].(string); ok && text != "" {
				fmt.Fprintf(&buf, "<pre>%s</pre>", html.EscapeString(text))
			}
			if errorText, ok := m["error"].(string); ok && errorText != "" {
				fmt.Fprintf(&buf, "<p class=\"err\">Error: %s</p>", html.EscapeString(errorText))
			}
			buf.WriteString("</div>")
		}
		buf.WriteString("</body></html>")
		w.Write(buf.Bytes())
		return
	}

	w.Header().Set("Content-Disposition", "attachment; filename=\""+filenamePrefix+".md\"")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# Riwayat %s — Ruang %s\n\n", groupName, roomName)
	fmt.Fprintf(&buf, "Pemilik: %s\n\nDiekspor: %s\n\n---\n\n", ownerName, time.Now().Format("2006-01-02 15:04"))
	currentDay := ""
	for _, raw := range messages {
		m, _ := raw.(map[string]any)
		created, _ := m["createdAt"].(string)
		stamp, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			stamp = time.Time{}
		}
		day := stamp.Format("2006-01-02")
		if day != currentDay {
			currentDay = day
			fmt.Fprintf(&buf, "\n## %s\n\n", day)
		}
		author := authorName(m)
		fmt.Fprintf(&buf, "**%s** — %s", author, stamp.Format("15:04"))
		if label, ok := m["label"].(string); ok && label != "" {
			fmt.Fprintf(&buf, " _[%s]_", label)
		}
		buf.WriteString("\n\n")
		if image, ok := m["imageUrl"].(string); ok && image != "" {
			fmt.Fprintf(&buf, "[gambar: %s]\n\n", image)
		}
		if text, ok := m["text"].(string); ok && text != "" {
			fmt.Fprintf(&buf, "%s\n\n", text)
		}
		if errorText, ok := m["error"].(string); ok && errorText != "" {
			fmt.Fprintf(&buf, "> Error: %s\n\n", errorText)
		}
	}
	w.Write(buf.Bytes())
}
