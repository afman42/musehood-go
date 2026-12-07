package musehood

import (
	"fmt"
	"strings"
)

var review = map[string]string{
	"Longgar": "Cek ringan saja: cukup temukan masalah yang sangat jelas dan berisiko besar.",
	"Santai":  "Berikan masukan singkat, ramah, dan satu atau dua saran utama.",
	"Sedang":  "Lakukan review seimbang: jelaskan kekuatan, kelemahan, risiko, dan saran yang proporsional.",
	"Ketat":   "Lakukan kritik detail. Uji asumsi, ketepatan, dan kelengkapan. Akhiri dengan daftar perbaikan wajib yang konkret.",
}
var duties = map[string]string{
	"MUSE": "Koordinasikan grup sebagai admin dan integrator. Rangkum kontribusi tiap kursi, selesaikan pertentangan, bedakan hasil nyata dari rencana dan kegagalan. Jangan mengklaim pekerjaan yang belum dilakukan.",
	"M10":  "Susun rencana terstruktur dengan tujuan, urutan langkah, kebutuhan, risiko, dan kriteria selesai. Rencana harus bisa dijalankan Pelaksana.",
	"M01":  "Eksekusi rencana secara konkret: berikan hasil, langkah operasional, kode, atau dokumen yang diminta. Jelaskan batas kemampuan dan jangan mengklaim tindakan eksternal yang tidak dilakukan.",
	"M02":  "Tinjau hasil kursi sebelumnya untuk ketepatan, risiko, dan kesesuaian tujuan.",
	"M03":  "Deskripsikan visual yang akan dibuat: komposisi, gaya, warna, subjek, dan detail penting. Jika diminta gambar, gunakan jalur pembuatan gambar aplikasi; jangan mengklaim ada gambar tanpa hasil nyata.",
	"M04":  "Berbincang dengan hangat, beri masukan praktis, pertimbangkan dampak dan pilihan alternatif dengan bahasa sederhana.",
	"M05":  "Analisis menggunakan data dan angka. Cantumkan asumsi, metode perhitungan, ketidakpastian, dan sumber bila tersedia. Jangan mengarang data atau statistik.",
}

// defaultPromptFor adalah instruksi peran bawaan tiap kursi. Kursi custom
// tidak punya entri duties, jadi defaultnya mengikuti teks perannya. Kursi
// bawaan yang perannya diganti juga mengikuti teks peran barunya.
func defaultPromptFor(s seat) string {
	if text, ok := duties[s.Code]; ok {
		for _, def := range defaultSeats {
			if def.code == s.Code && strings.TrimSpace(s.Role) == def.role {
				return text
			}
		}
	}
	role := strings.TrimSpace(s.Role)
	if role == "" {
		return "Laksanakan permintaan sesuai peran kursi ini."
	}
	return "Laksanakan peran " + role + "."
}

func (a *App) systemPrompt(s seat, d data) string {
	rolePrompt := strings.TrimSpace(s.Prompt)
	if rolePrompt == "" {
		rolePrompt = defaultPromptFor(s)
	}
	prompt := fmt.Sprintf("Nama kursi: %s (%s). Peran: %s. Grup: %s. Nama pemilik: %s. Selalu sebut pemilik dengan nama %s. Gunakan Bahasa Indonesia yang jelas dan ringkas. %s", s.Name, s.Code, s.Role, d.Group.Name, d.Owner.Name, d.Owner.Name, rolePrompt)
	if s.Code == "M02" {
		prompt += " Level Review " + d.Settings.ReviewLevel + ": " + review[d.Settings.ReviewLevel]
	}
	if memory := strings.TrimSpace(s.Memory); memory != "" {
		// Budget token per lapisan (Book 1 bab 5): memori kursi punya
		// anggaran sendiri agar tidak menelan lapisan lain.
		// Penanda fragmen (Book 2 bab 2): sumber + precedence eksplisit.
		prompt += wrapFragment("memory", 3, "Memori kursi (catatan persisten yang harus kamu ingat dan pakai): "+trimToTokenBudget(memory, layerBudgets.Memory, "memori"))
	}
	if d.Settings.skillsOn() {
		prompt += wrapFragment("skills", 4, trimToTokenBudget(a.skillsPrompt(s), layerBudgets.Skills, "skill aktif"))
	}
	// Preset peran kursi (fitur 22): prompt perilaku tambahan digabung
	// setelah Memory/Skills.
	if preset := findRolePreset(s.RolePreset); preset != nil {
		prompt += wrapFragment("role-preset", 5, "Preset peran: "+preset.Prompt)
	}
	return prompt
}

type contextMessage struct {
	Name     string `json:"name"`
	Role     string `json:"role"`
	Text     string `json:"text"`
	Error    string `json:"error,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}
type chatContext struct {
	Group    string           `json:"group"`
	Owner    string           `json:"owner"`
	Messages []contextMessage `json:"messages"`
	Task     string           `json:"task"`
}

func contextFor(d data, j *job) chatContext {
	// Kompaksi konteks: bila ruang punya ringkasan dan riwayatnya panjang,
	// kirim ringkasan + 40 pesan terakhir saja.
	limit := 80
	var roomSummary string
	if j.RoomID != "" {
		if r := d.findRoom(j.RoomID); r != nil && r.Summary != "" {
			count := 0
			for _, m := range d.Messages {
				if m.RoomID == j.RoomID && m.Status != "typing" && m.Status != "waiting" {
					count++
				}
			}
			if count > 40 {
				limit = 40
				roomSummary = r.Summary
			}
		}
	}
	// Konteks hanya memakai pesan branch pekerjaan ini (fitur 14).
	branch := j.BranchID
	if branch == "" {
		if r := d.findRoom(j.RoomID); r != nil {
			branch = r.activeBranch()
		} else {
			branch = "main"
		}
	}
	history := []contextMessage{}
	for i := len(d.Messages) - 1; i >= 0 && len(history) < limit; i-- {
		m := d.Messages[i]
		if j.RoomID != "" && m.RoomID != j.RoomID {
			continue
		}
		if m.branchID() != branch {
			continue
		}
		if m.Status == "typing" || m.Status == "waiting" {
			continue
		}
		entry := contextMessage{Text: m.Text, Error: m.Error, ImageURL: m.ImageURL}
		if m.AuthorType == "owner" {
			entry.Name = d.Owner.Name
			entry.Role = "Pemilik"
		} else if s := d.findSeat(m.Seat); s != nil {
			entry.Name = s.Name
			entry.Role = s.Role
		}
		history = append(history, entry)
	}
	for i, k := 0, len(history)-1; i < k; i, k = i+1, k-1 {
		history[i], history[k] = history[k], history[i]
	}
	if roomSummary != "" {
		history = append([]contextMessage{{Name: "Ringkasan", Role: "Ringkasan diskusi sebelumnya", Text: roomSummary}}, history...)
	}
	return chatContext{d.Group.Name, d.Owner.Name, history, j.Prompt}
}

type gatewayMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (a *App) gatewayMessages(s seat, d data, j *job) []gatewayMessage {
	// Budget token per lapisan konteks (Book 1 bab 5): tiap lapisan
	// system prompt dipangkas ke anggarannya sendiri sebelum digabung,
	// agar satu lapisan besar tidak menelan lapisan lain.
	system := trimToTokenBudget(a.systemPrompt(s, d), layerBudgets.System, "sistem")
	// Konteks dokumen terlampir (fitur 26, sitasi fitur 33): chunk paling
	// relevan dengan pesan pemilik terakhir disisipkan ke system prompt,
	// masing-masing berlabel [nama-dokumen#nomor-potongan] agar kursi
	// bisa menyitasi sumbernya. Potongan yang disisipkan dicatat di
	// job agar sitasi balasan bisa divalidasi saat balasan selesai.
	if j.RoomID != "" {
		scored := relevantDocumentChunksScored(d, j.RoomID, j.Prompt, 3)
		j.docSources = scored
		if len(scored) > 0 {
			var docs strings.Builder
			docs.WriteString("Dokumen terlampir (kutipan yang relevan dengan permintaan; gunakan sebagai sumber bila membantu):\nBila jawabanmu memakai isi salah satu kutipan di bawah, cantumkan sitasi [nama-dokumen#nomor-potongan] tepat setelah kalimat yang memakai isi itu. Hanya sitasi potongan yang tertulis di bawah; jangan mengarang sitasi.\n")
			for _, c := range scored {
				fmt.Fprintf(&docs, "\n[Sumber: %s#%d]\n%s\n", c.DocName, c.ChunkIndex+1, c.Text)
			}
			system += wrapFragment("documents", 6, trimToTokenBudget(docs.String(), layerBudgets.Documents, "dokumen"))
		}
	}
	if d.Settings.toolsOn() {
		system += wrapFragment("tools", 7, trimToTokenBudget(a.buildToolInstructions(d.Settings.codeToolOn(), s, d.Settings.MCPServers, d.Settings.onDemandOn()), layerBudgets.Tools, "instruksi tool"))
	}
	// Katalog skill (progressive disclosure ala OpenCode/pi): model
	// melihat nama + deskripsi skill yang relevan dengan permintaan ini
	// dan memuat badan utuhnya dengan tool skill bila cocok.
	if d.Settings.skillsOn() {
		system += wrapFragment("skill-catalog", 8, trimToTokenBudget(a.skillCatalogPrompt(s, j.Prompt), layerBudgets.SkillCatalog, "katalog skill"))
	}
	// Goal/plan/vibe mode ruang (fitur omp 12): objektif persisten dan
	// mode kerja disuntikkan ke system prompt.
	if j.RoomID != "" {
		if r := d.findRoom(j.RoomID); r != nil {
			system += wrapFragment("room-mode", 9, trimToTokenBudget(roomModePrompt(r, s, d.Settings), layerBudgets.RoomMode, "mode ruang"))
		}
	}
	// HUMANS.md: preferensi bentuk komunikasi pemilik dari
	// ~/.humans/HUMANS.md. Precedence 10 — paling akhir di system prompt,
	// paling khusus bentuknya (angka lebih besar = lapisan lebih akhir,
	// bukan lebih rendah); bentuk saja, bukan izin; aturan repo dan
	// batas persetujuan tetap menang.
	if layer := a.humansLayer(); layer != "" {
		system += wrapFragment("humans", 10, trimToTokenBudget(layer, layerBudgets.Humans, "preferensi HUMANS"))
	}
	ctx := contextFor(d, j)
	// Ringkasan ruang dilipat ke pesan sistem, bukan jadi pesan riwayat
	// sendiri: applyContextBudget membuang pesan riwayat tertua, dan
	// ringkasan adalah yang tertua — tanpa ini ia hilang diam-diam saat
	// riwayat melewati budget. Pesan sistem selalu dipertahankan utuh.
	if len(ctx.Messages) > 0 && ctx.Messages[0].Role == "Ringkasan diskusi sebelumnya" {
		system += "\n\nRingkasan diskusi sebelumnya:\n" + ctx.Messages[0].Text
		ctx.Messages = ctx.Messages[1:]
	}
	history := []gatewayMessage{{"system", system}}
	for _, m := range ctx.Messages {
		role := "assistant"
		if m.Role == "Pemilik" {
			role = "user"
		}
		var text strings.Builder
		fmt.Fprintf(&text, "%s (%s): %s", m.Name, m.Role, m.Text)
		if m.ImageURL != "" {
			text.WriteString("\nGambar: " + m.ImageURL)
		}
		if m.Error != "" {
			text.WriteString("\nKegagalan provider: " + m.Error)
		}
		history = append(history, gatewayMessage{role, text.String()})
	}
	requester := d.Owner.Name
	history = append(history, gatewayMessage{"user", fmt.Sprintf("Permintaan %s: %s\nKontribusikan bagian sesuai peran %s berdasarkan konteks di atas.", requester, j.Prompt, s.Role)})
	// Budget konteks (Book 1 bab 5): tegakkan sebelum kirim, bukan
	// sesudah provider menolak karena overflow.
	return applyContextBudget(history, contextBudgetChars)
}
