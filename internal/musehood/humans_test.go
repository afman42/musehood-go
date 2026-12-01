package musehood

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const humansSample = `---
humans: "0.3"
id: arman
name: Arman
updated: "2026-12-01"
visibility: private
reading:
  lead_with: tldr
  max_words: 149
  visual: [table, example]
deciding:
  reversible: decide_and_report
  batch_questions: end_of_task
  default_answer: always
  question_style: yes_confirms_recommendation
interrupting:
  interrupt_for: blocking_only
notes: "Bahasa Indonesia singkat dan langsung."
---
`

// TestParseHumansProfile memeriksa parser frontmatter: field dikenal
// terbaca, field tak dikenal diabaikan, komentar dilewati.
func TestParseHumansProfile(t *testing.T) {
	p := parseHumansProfile(humansSample)
	if p == nil {
		t.Fatal("profil valid tidak ter-parse")
	}
	if p.Version != "0.3" || p.ID != "arman" || p.Name != "Arman" || p.Visibility != "private" {
		t.Fatalf("field atas salah: %+v", p)
	}
	if p.LeadWith != "tldr" || p.MaxWords != 149 || len(p.Visual) != 2 || p.Visual[0] != "table" || p.Visual[1] != "example" {
		t.Fatalf("reading salah: %+v", p)
	}
	if p.Reversible != "decide_and_report" || p.BatchQuestions != "end_of_task" || p.DefaultAnswer != "always" || p.QuestionStyle != "yes_confirms_recommendation" {
		t.Fatalf("deciding salah: %+v", p)
	}
	if p.InterruptFor != "blocking_only" {
		t.Fatalf("interrupting salah: %+v", p)
	}
	if p.Notes != "Bahasa Indonesia singkat dan langsung." {
		t.Fatalf("notes salah: %q", p.Notes)
	}

	// Field dan bagian tak dikenal diabaikan; komentar dilewati.
	p2 := parseHumansProfile("---\n# komentar\nhumans: \"0.3\"\nname: Uji\nunknown_section:\n  foo: bar\nreading:\n  lead_with: tldr\n  mystery: 42\n---\nisi bebas diabaikan\n")
	if p2 == nil || p2.Name != "Uji" || p2.LeadWith != "tldr" {
		t.Fatalf("field tak dikenal mengganggu parse: %+v", p2)
	}

	// Tanpa frontmatter / tanpa penutup / kosong = nil (perilaku lama).
	for _, bad := range []string{"", "tanpa frontmatter", "---\nhumans: \"0.3\"\n", "---\n---\n"} {
		if got := parseHumansProfile(bad); got != nil {
			t.Fatalf("input tidak valid harus nil: %q -> %+v", bad, got)
		}
	}
}

// TestLoadHumansProfileMissingFile: file tidak ada = nil, tanpa error.
func TestLoadHumansProfileMissingFile(t *testing.T) {
	if got := loadHumansProfile(filepath.Join(t.TempDir(), "tidak-ada.md")); got != nil {
		t.Fatalf("file hilang harus nil: %+v", got)
	}
	if got := loadHumansProfile(""); got != nil {
		t.Fatalf("path kosong harus nil: %+v", got)
	}
}

// TestHumansLayerText memeriksa render lapisan: frasa preferensi hadir
// dan penegasan bentuk-saja/bukan-izin selalu ikut.
func TestHumansLayerText(t *testing.T) {
	text := humansLayerText(parseHumansProfile(humansSample))
	for _, want := range []string{
		"awali jawaban dengan TL;DR",
		"maksimal 149 kata",
		"utamakan tabel dan contoh",
		"putuskan sendiri lalu laporkan",
		"dikumpulkan di akhir tugas",
		"selalu sertakan rekomendasi",
		"menyetujui rekomendasi",
		"hanya interupsi pemilik bila pekerjaan benar-benar terblokir",
		"Bahasa Indonesia singkat dan langsung.",
		"bukan izin",
		"AGENTS.md",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("lapisan HUMANS tanpa %q: %q", want, text)
		}
	}
	// Nilai tak dikenal dilewati, bukan diteruskan mentah.
	p := parseHumansProfile("---\nhumans: \"0.3\"\nname: Uji\nreading:\n  lead_with: sesuatu_yang_asing\n---\n")
	if got := humansLayerText(p); got != "" {
		t.Fatalf("nilai tak dikenal harus menghasilkan lapisan kosong: %q", got)
	}
	if got := humansLayerText(nil); got != "" {
		t.Fatalf("profil nil harus kosong: %q", got)
	}
}

// TestHumansLayerInGatewayMessages adalah skenario kursi nyata di
// jalur perakitan prompt yang sama dengan chat: dengan file profil,
// system prompt memuat fragmen humans precedence 10; tanpa file,
// tidak ada fragmen (perilaku lama).
func TestHumansLayerInGatewayMessages(t *testing.T) {
	dir := t.TempDir()
	profilePath := filepath.Join(dir, "HUMANS.md")
	if err := os.WriteFile(profilePath, []byte(humansSample), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSEHOOD_HUMANS_PATH", profilePath)

	app := &App{dir: t.TempDir()}
	s := seat{identity: identity{"Plamo", ""}, Code: "M01", Role: "Pelaksana"}
	d := data{Group: identity{"G", ""}, Owner: owner{identity{"Arman", ""}, true}}

	msgs := app.gatewayMessages(s, d, &job{Prompt: "halo"})
	if len(msgs) == 0 || msgs[0].Role != "system" {
		t.Fatalf("gatewayMessages tanpa pesan sistem: %+v", msgs)
	}
	for _, want := range []string{
		`<context-fragment source="humans" precedence="10">`,
		"awali jawaban dengan TL;DR",
		"bukan izin",
	} {
		if !strings.Contains(msgs[0].Content, want) {
			t.Fatalf("system prompt tanpa %q", want)
		}
	}

	// Tanpa file profil: tidak ada fragmen humans.
	t.Setenv("MUSEHOOD_HUMANS_PATH", filepath.Join(dir, "tidak-ada.md"))
	app2 := &App{dir: t.TempDir()}
	msgs2 := app2.gatewayMessages(s, d, &job{Prompt: "halo"})
	if strings.Contains(msgs2[0].Content, `source="humans"`) {
		t.Fatalf("fragmen humans muncul tanpa file profil: %q", msgs2[0].Content)
	}
}

// TestHumansLayerSeatScenario menjalankan alur kursi nyata lewat HTTP:
// pesan pemilik -> perakitan prompt -> panggilan gateway. System prompt
// yang benar-benar dikirim ke gateway harus memuat fragmen HUMANS.md.
func TestHumansLayerSeatScenario(t *testing.T) {
	dir := t.TempDir()
	profilePath := filepath.Join(dir, "HUMANS.md")
	if err := os.WriteFile(profilePath, []byte(humansSample), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSEHOOD_HUMANS_PATH", profilePath)

	var mu sync.Mutex
	var systems []string
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			w.Write([]byte(`{"data":[{"id":"array"}]}`))
		case "POST /v1/chat/completions":
			var body struct {
				Messages []struct {
					Role    string
					Content string
				}
			}
			json.NewDecoder(r.Body).Decode(&body)
			for _, m := range body.Messages {
				if m.Role == "system" {
					mu.Lock()
					systems = append(systems, m.Content)
					mu.Unlock()
				}
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": "siap"}}}})
		default:
			http.NotFound(w, r)
		}
	})
	f.api("POST", "/api/message", object{"text": "@Plamo halo"}, 202)
	f.finish(2)

	mu.Lock()
	defer mu.Unlock()
	if len(systems) == 0 {
		t.Fatal("gateway tidak menerima system prompt")
	}
	joined := strings.Join(systems, "\n")
	for _, want := range []string{
		`<context-fragment source="humans" precedence="10">`,
		"awali jawaban dengan TL;DR",
		"maksimal 149 kata",
		"bukan izin",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("system prompt ke gateway tanpa %q", want)
		}
	}
}
