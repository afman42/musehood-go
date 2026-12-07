package musehood

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Skill adalah instruksi tambahan per kursi dalam format SKILL.md yang sama
// dengan skill pi: frontmatter YAML (name, description) + badan Markdown.
// Skill dibaca dari <dataDir>/skills/: subfolder berisi SKILL.md atau file
// .md langsung. Kursi mengaktifkan skill lewat field Skills (daftar nama);
// badan skill disisipkan ke system prompt kursi tersebut.

// Batas-batas di bawah ini dalam rune (karakter), bukan byte —
// pemotongan harus aman UTF-8 (truncateRunesTo), karena pemotongan
// byte membelah rune multi-byte menjadi UTF-8 tidak valid.
const maxSkillBodyChars = 6000
const maxSkillsPromptChars = 12000

// maxSkillStoredChars membatasi badan skill yang disimpan di memori saat
// pemindaian. Badan TIDAK lagi dipotong ke maxSkillBodyChars saat parse:
// pemotongan 6000 karakter membuang langkah-langkah akhir skill panjang
// sehingga skill tidak pernah bisa dijalankan tuntas. Pemotongan hanya
// berlaku saat badan disisipkan ke system prompt (skillsPrompt); tool
// skill memuat badan utuh sampai maxSkillLoadChars.
const maxSkillStoredChars = 60000
const maxSkillLoadChars = 30000

type skillDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Source adalah asal skill: "lokal" (<dataDir>/skills), "skills.sh"
	// (~/.agents/skills, direktori universal skills.sh), atau "claude"
	// (~/.claude/skills). Kosong untuk skill yang dibuat di tes.
	Source string `json:"source,omitempty"`
	Body   string `json:"-"`
	// Fingerprint adalah sidik jari isi skill (Book 2 bab 5): 12 hex
	// pertama SHA-256 badan, diisi parseSkill. Berubah bila isi skill
	// berubah, sehingga klien bisa mendeteksi skill yang diperbarui.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Usage adalah hitungan pemakaian skill (fitur 27), diisi dari
	// data.SkillUsage saat daftar skill dibaca klien.
	Usage int `json:"usage,omitempty"`
}

func (a *App) skillsDir() string {
	return filepath.Join(a.dir, "skills")
}

type skillDirSource struct {
	dir    string
	source string
}

// skillDirs adalah direktori skill yang dipindai, urut prioritas:
// folder lokal aplikasi dulu (menang bila nama sama), lalu direktori
// standar ekosistem skills.sh (~/.agents/skills adalah target universal
// `npx skills add -g`; ~/.claude/skills biasanya symlink ke sana).
func (a *App) skillDirs() []skillDirSource {
	dirs := []skillDirSource{{a.skillsDir(), "lokal"}}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs,
			skillDirSource{filepath.Join(home, ".agents", "skills"), "skills.sh"},
			skillDirSource{filepath.Join(home, ".claude", "skills"), "claude"},
		)
	}
	return dirs
}

// parseSkill membaca frontmatter sederhana (name:/description:) dan badan.
func parseSkill(fallbackName string, content string) skillDef {
	skill := skillDef{Name: fallbackName}
	body := content
	if strings.HasPrefix(content, "---") {
		if end := strings.Index(content[3:], "\n---"); end >= 0 {
			front := content[3 : 3+end]
			body = content[3+end+len("\n---"):]
			for _, line := range strings.Split(front, "\n") {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				value = strings.Trim(strings.TrimSpace(value), `"'`)
				switch strings.TrimSpace(key) {
				case "name":
					if value != "" {
						skill.Name = value
					}
				case "description":
					skill.Description = value
				}
			}
		}
	}
	body = strings.TrimSpace(body)
	if len([]rune(body)) > maxSkillStoredChars {
		body = truncateRunesTo(body, maxSkillStoredChars) + "\n…(dipotong)"
	}
	skill.Body = body
	skill.Fingerprint = skillFingerprint(body)
	return skill
}

// skillsCacheTTL membatasi pemindaian ulang direktori skill: dengan
// ratusan skill terpasang via skills.sh, membaca semua SKILL.md pada
// setiap pesan terlalu boros.
const skillsCacheTTL = 30 * time.Second

func (a *App) loadSkills() []skillDef {
	a.skillsMu.Lock()
	defer a.skillsMu.Unlock()
	if a.skillsCache != nil && time.Since(a.skillsCacheAt) < skillsCacheTTL {
		return a.skillsCache
	}
	skills := a.scanSkills()
	a.skillsCache = skills
	a.skillsCacheAt = time.Now()
	return skills
}

func (a *App) scanSkills() []skillDef {
	var skills []skillDef
	seen := map[string]bool{}
	for _, source := range a.skillDirs() {
		entries, err := os.ReadDir(source.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			// Coba <entri>/SKILL.md dulu (folder skill standar skills.sh,
			// termasuk symlink antar-direktori agen); bila gagal dan
			// entrinya file .md, baca file itu langsung.
			path := filepath.Join(source.dir, entry.Name(), "SKILL.md")
			fallback := entry.Name()
			data, err := os.ReadFile(path)
			if err != nil {
				if !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
					continue
				}
				path = filepath.Join(source.dir, entry.Name())
				fallback = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
				data, err = os.ReadFile(path)
				if err != nil {
					continue
				}
			}
			skill := parseSkill(fallback, string(data))
			if skill.Name == "" || skill.Body == "" || seen[strings.ToLower(skill.Name)] {
				continue
			}
			seen[strings.ToLower(skill.Name)] = true
			skill.Source = source.source
			skills = append(skills, skill)
		}
	}
	slices.SortFunc(skills, func(a, b skillDef) int { return cmp.Compare(a.Name, b.Name) })
	return skills
}

// skillsPrompt menyusun teks skill aktif kursi untuk system prompt.
func (a *App) skillsPrompt(s seat) string {
	if len(s.Skills) == 0 {
		return ""
	}
	byName := map[string]skillDef{}
	for _, skill := range a.loadSkills() {
		byName[strings.ToLower(skill.Name)] = skill
	}
	var builder strings.Builder
	for _, name := range s.Skills {
		skill, ok := byName[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			continue
		}
		body := skill.Body
		if len([]rune(body)) > maxSkillBodyChars {
			body = truncateRunesTo(body, maxSkillBodyChars) + "\n…(dipotong; muat badan utuh dengan tool skill)"
		}
		builder.WriteString("\n\n## Skill: " + skill.Name + "\n" + body)
		// Statistik pemakaian skill (fitur 27): semua pemanggil
		// skillsPrompt memegang a.mu, jadi aman menaikkan hitungan.
		if a.data.SkillUsage == nil {
			a.data.SkillUsage = map[string]int{}
		}
		a.data.SkillUsage[skill.Name]++
		if len([]rune(builder.String())) > maxSkillsPromptChars {
			break
		}
	}
	text := builder.String()
	if len([]rune(text)) > maxSkillsPromptChars {
		text = truncateRunesTo(text, maxSkillsPromptChars) + "\n…(dipotong)"
	}
	if text == "" {
		return ""
	}
	return "\n\nSkill aktif yang harus kamu ikuti:" + text
}

// findSkill mencari skill berdasarkan nama (tidak peka huruf besar/kecil).
func (a *App) findSkill(name string) (skillDef, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return skillDef{}, false
	}
	for _, skill := range a.loadSkills() {
		if strings.ToLower(skill.Name) == name {
			return skill, true
		}
	}
	return skillDef{}, false
}

// skillTokens memecah teks menjadi token kata untuk pencocokan relevansi.
func skillTokens(text string) map[string]bool {
	tokens := map[string]bool{}
	for _, field := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(field) >= 3 {
			tokens[field] = true
		}
	}
	return tokens
}

// skillRelevance memberi skor kecocokan skill terhadap teks tugas:
// token nama berbobot 3, token deskripsi berbobot 1, dan nama skill yang
// disebut utuh dalam tugas mendapat bonus besar.
func skillRelevance(skill skillDef, taskTokens map[string]bool, taskLower string) int {
	score := 0
	for token := range skillTokens(skill.Name) {
		if taskTokens[token] {
			score += 3
		}
	}
	for token := range skillTokens(skill.Description) {
		if taskTokens[token] {
			score++
		}
	}
	if taskLower != "" && strings.Contains(taskLower, strings.ToLower(skill.Name)) {
		score += 20
	}
	return score
}

const maxSkillCatalogEntries = 40
const maxSkillCatalogDescChars = 160

// skillCatalogPrompt menyusun katalog skill tersedia untuk system prompt
// (pola progressive disclosure OpenCode/pi: hanya nama + deskripsi yang
// ditampilkan; badan utuh dimuat model dengan tool skill saat tugas
// cocok). Karena instalasi bisa punya ratusan skill, katalog diurutkan
// berdasarkan relevansi terhadap permintaan saat ini dan dibatasi
// maxSkillCatalogEntries entri; skill yang sudah aktif di kursi ditandai
// dan selalu disertakan.
func (a *App) skillCatalogPrompt(s seat, task string) string {
	skills := a.loadSkills()
	if len(skills) == 0 {
		return ""
	}
	active := map[string]bool{}
	for _, name := range s.Skills {
		active[strings.ToLower(strings.TrimSpace(name))] = true
	}
	taskTokens := skillTokens(task)
	taskLower := strings.ToLower(task)
	type scored struct {
		skill skillDef
		score int
	}
	var ranked []scored
	for _, skill := range skills {
		score := skillRelevance(skill, taskTokens, taskLower)
		if active[strings.ToLower(skill.Name)] {
			score += 1000
		}
		if score > 0 {
			ranked = append(ranked, scored{skill, score})
		}
	}
	slices.SortFunc(ranked, func(x, y scored) int {
		if x.score != y.score {
			return cmp.Compare(y.score, x.score)
		}
		return cmp.Compare(x.skill.Name, y.skill.Name)
	})
	if len(ranked) > maxSkillCatalogEntries {
		ranked = ranked[:maxSkillCatalogEntries]
	}
	var builder strings.Builder
	builder.WriteString("\n\nSkill menyediakan instruksi dan alur kerja khusus untuk tugas tertentu. Muat skill dengan tool skill bila tugas cocok dengan deskripsinya, lalu ikuti langkah-langkahnya sampai tuntas dalam balasan ini. Skill yang sudah aktif di kursimu tidak perlu dimuat lagi.")
	if len(ranked) == 0 {
		builder.WriteString(fmt.Sprintf("\nTidak ada skill yang tampak relevan dengan permintaan ini (%d skill terpasang; muat dengan tool skill memakai namanya bila pemilik menyebut nama skill).", len(skills)))
		return builder.String()
	}
	builder.WriteString("\n<available_skills>")
	for _, item := range ranked {
		desc := strings.TrimSpace(item.skill.Description)
		if len([]rune(desc)) > maxSkillCatalogDescChars {
			desc = truncateRunesTo(desc, maxSkillCatalogDescChars) + "…"
		}
		builder.WriteString("\n  <skill>\n    <name>" + item.skill.Name + "</name>\n    <description>" + desc + "</description>")
		if active[strings.ToLower(item.skill.Name)] {
			builder.WriteString("\n    <active>true</active>")
		}
		builder.WriteString("\n  </skill>")
	}
	builder.WriteString("\n</available_skills>")
	builder.WriteString(fmt.Sprintf("\nTotal %d skill terpasang; daftar di atas adalah yang paling relevan dengan permintaan ini. Skill lain tetap bisa dimuat dengan tool skill memakai namanya.", len(skills)))
	return builder.String()
}
