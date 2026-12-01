package musehood

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Dukungan HUMANS.md (draft 0.3, https://humansmd.dev/): profil pemilik
// di ~/.humans/HUMANS.md dimuat sebagai lapisan preferensi BENTUK
// komunikasi di system prompt kursi. Bentuk saja, bukan izin: aturan
// repo (AGENTS.md) dan batas persetujuan tool tetap menang. File tidak
// ada atau tidak valid = perilaku lama (tanpa lapisan). Field tak
// dikenal diabaikan; komentar dan isi di luar frontmatter tidak diteruskan.

const humansCacheTTL = 30 * time.Second

// humansProfile adalah field HUMANS.md yang dikenal aplikasi ini.
type humansProfile struct {
	Version    string
	ID         string
	Name       string
	Updated    string
	Visibility string

	LeadWith string
	MaxWords int
	Visual   []string

	Reversible     string
	BatchQuestions string
	DefaultAnswer  string
	QuestionStyle  string

	InterruptFor string

	Notes string
}

// humansProfilePath menentukan lokasi profil: env MUSEHOOD_HUMANS_PATH
// bila diatur (untuk tes), selain itu ~/.humans/HUMANS.md.
func humansProfilePath() string {
	if p := strings.TrimSpace(os.Getenv("MUSEHOOD_HUMANS_PATH")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".humans", "HUMANS.md")
}

// loadHumansProfile membaca dan mem-parse frontmatter YAML sederhana
// dari path. Mengembalikan nil bila file tidak ada/tidak valid.
func loadHumansProfile(path string) *humansProfile {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseHumansProfile(string(raw))
}

// parseHumansProfile mem-parse subset YAML frontmatter HUMANS.md:
// kunci tingkat atas, satu tingkat sarang (indentasi 2 spasi), nilai
// skalar (boleh dikutip), daftar inline [a, b], dan bilangan bulat.
// Baris komentar (#) dilewati; kunci tak dikenal diabaikan.
func parseHumansProfile(text string) *humansProfile {
	lines := strings.Split(text, "\n")
	// Frontmatter: baris pertama "---", ditutup baris "---" berikutnya.
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "---" {
			start = i
			break
		}
		if strings.TrimSpace(line) != "" {
			return nil
		}
	}
	if start < 0 {
		return nil
	}
	end := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil
	}

	p := &humansProfile{}
	section := ""
	for _, line := range lines[start+1 : end] {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indented := strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !indented {
			section = ""
			if value == "" {
				// Kunci induk: reading/deciding/interrupting (atau tak dikenal).
				section = key
				continue
			}
			switch key {
			case "humans":
				p.Version = unquoteYAML(value)
			case "id":
				p.ID = unquoteYAML(value)
			case "name":
				p.Name = unquoteYAML(value)
			case "updated":
				p.Updated = unquoteYAML(value)
			case "visibility":
				p.Visibility = unquoteYAML(value)
			case "notes":
				p.Notes = unquoteYAML(value)
			}
			continue
		}
		switch section {
		case "reading":
			switch key {
			case "lead_with":
				p.LeadWith = unquoteYAML(value)
			case "max_words":
				if n, err := strconv.Atoi(unquoteYAML(value)); err == nil && n > 0 {
					p.MaxWords = n
				}
			case "visual":
				p.Visual = parseYAMLList(value)
			}
		case "deciding":
			switch key {
			case "reversible":
				p.Reversible = unquoteYAML(value)
			case "batch_questions":
				p.BatchQuestions = unquoteYAML(value)
			case "default_answer":
				p.DefaultAnswer = unquoteYAML(value)
			case "question_style":
				p.QuestionStyle = unquoteYAML(value)
			}
		case "interrupting":
			if key == "interrupt_for" {
				p.InterruptFor = unquoteYAML(value)
			}
		}
	}
	if p.Version == "" && p.Name == "" && p.ID == "" {
		return nil
	}
	return p
}

func unquoteYAML(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func parseYAMLList(v string) []string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		if v == "" {
			return nil
		}
		return []string{unquoteYAML(v)}
	}
	inner := strings.TrimSpace(v[1 : len(v)-1])
	if inner == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(inner, ",") {
		if s := unquoteYAML(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// humansLayerText merender profil menjadi teks lapisan prompt. Hanya
// nilai yang dikenal yang diterjemahkan; nilai tak dikenal dilewati.
func humansLayerText(p *humansProfile) string {
	if p == nil {
		return ""
	}
	var clauses []string
	if p.LeadWith == "tldr" {
		clauses = append(clauses, "awali jawaban dengan TL;DR")
	}
	if p.MaxWords > 0 {
		clauses = append(clauses, "maksimal "+strconv.Itoa(p.MaxWords)+" kata")
	}
	if len(p.Visual) > 0 {
		names := map[string]string{"table": "tabel", "example": "contoh", "list": "daftar", "diagram": "diagram"}
		var known []string
		for _, v := range p.Visual {
			if id, ok := names[v]; ok {
				known = append(known, id)
			}
		}
		if len(known) > 0 {
			clauses = append(clauses, "utamakan "+strings.Join(known, " dan "))
		}
	}
	if p.Reversible == "decide_and_report" {
		clauses = append(clauses, "pilihan yang mudah dibatalkan: putuskan sendiri lalu laporkan")
	}
	if p.BatchQuestions == "end_of_task" {
		clauses = append(clauses, "pertanyaan yang tidak memblokir dikumpulkan di akhir tugas")
	}
	if p.DefaultAnswer == "always" {
		clauses = append(clauses, "selalu sertakan rekomendasi pada pertanyaan")
	}
	if p.QuestionStyle == "yes_confirms_recommendation" {
		clauses = append(clauses, "\"ya\" dari pemilik berarti menyetujui rekomendasi")
	}
	if p.InterruptFor == "blocking_only" {
		clauses = append(clauses, "hanya interupsi pemilik bila pekerjaan benar-benar terblokir")
	}
	if len(clauses) == 0 && strings.TrimSpace(p.Notes) == "" {
		return ""
	}
	who := p.Name
	if who == "" {
		who = p.ID
	}
	var b strings.Builder
	b.WriteString("Preferensi bentuk komunikasi pemilik (HUMANS.md")
	if who != "" {
		b.WriteString(", profil " + who)
	}
	b.WriteString("): ")
	b.WriteString(strings.Join(clauses, "; "))
	if len(clauses) > 0 {
		b.WriteString(". ")
	}
	if notes := strings.TrimSpace(p.Notes); notes != "" {
		b.WriteString("Catatan pemilik: " + notes + " ")
	}
	b.WriteString("Ini hanya mengatur bentuk komunikasi, bukan izin: aturan repo (AGENTS.md) dan batas persetujuan tool tetap menang.")
	return b.String()
}

// humansLayer mengembalikan teks lapisan HUMANS.md (cache TTL pendek
// agar perubahan file cepat terlihat tanpa membaca disk tiap balasan).
func (a *App) humansLayer() string {
	a.humansMu.Lock()
	defer a.humansMu.Unlock()
	if a.humansCacheAt.IsZero() || time.Since(a.humansCacheAt) >= humansCacheTTL {
		a.humansCache = loadHumansProfile(humansProfilePath())
		a.humansCacheAt = time.Now()
	}
	return humansLayerText(a.humansCache)
}
