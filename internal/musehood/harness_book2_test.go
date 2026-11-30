package musehood

// Tes regresi Book 2: penanda fragmen konteks, hook siklus hidup,
// tool wait_subagent, dan fingerprint skill. Lihat docs/harness-book2.md.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBook2FragmentMarkers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	writeSkill(t, app, "gaya-singkat", "---\nname: gaya-singkat\ndescription: Jawab singkat\n---\nSelalu jawab maksimal dua kalimat.")
	s := seat{identity: identity{"Plamo", ""}, Code: "M01", Role: "Pelaksana", Skills: []string{"gaya-singkat"}, Memory: "Pemilik suka jawaban pendek."}
	d := data{Group: identity{"G", ""}, Owner: owner{identity{"Arman", ""}, true}}

	prompt := app.systemPrompt(s, d)
	for _, want := range []string{
		`<context-fragment source="memory" precedence="3">`,
		`<context-fragment source="skills" precedence="4">`,
		"Pemilik suka jawaban pendek.",
		"dua kalimat",
		"</context-fragment>",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("systemPrompt tidak memuat %q: %q", want, prompt)
		}
	}

	msgs := app.gatewayMessages(s, d, &job{Prompt: "halo"})
	if len(msgs) == 0 || msgs[0].Role != "system" {
		t.Fatalf("gatewayMessages tanpa pesan sistem: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Content, `<context-fragment source="tools" precedence="7">`) {
		t.Fatalf("instruksi tool tanpa penanda fragmen: %q", msgs[0].Content)
	}
	if !strings.Contains(msgs[0].Content, `<context-fragment source="skill-catalog" precedence="8">`) {
		t.Fatalf("katalog skill tanpa penanda fragmen: %q", msgs[0].Content)
	}
}

func TestBook2WaitSubagent(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	childRoom := room{ID: "room-anak-uji", Name: "Subagent uji"}
	f.app.data.Rooms = append(f.app.data.Rooms, childRoom)
	doneJob := &job{ID: "job-anak-selesai", RoomID: childRoom.ID, Status: "completed"}
	runJob := &job{ID: "job-anak-jalan", RoomID: "room-anak-jalan", Status: "processing", Steps: []step{{Seat: "M01", Kind: "chat", Status: "pending", QueueID: "123e4567-e89b-12d3-a456-426614174000"}}}
	f.app.data.Rooms = append(f.app.data.Rooms, room{ID: "room-anak-jalan", Name: "Subagent jalan"})
	f.app.data.Jobs = append(f.app.data.Jobs, doneJob, runJob)
	f.app.data.Messages = append(f.app.data.Messages, &message{ID: "msg-anak", AuthorType: "seat", JobID: doneJob.ID, Status: "completed", Text: "hasil anak 42", RoomID: childRoom.ID})
	f.app.mu.Unlock()

	out := f.app.toolWaitSubagent(context.Background(), childRoom.ID)
	if !strings.Contains(out, "hasil anak 42") {
		t.Fatalf("wait_subagent tidak mengembalikan hasil anak: %q", out)
	}

	start := time.Now()
	out = f.app.toolWaitSubagent(context.Background(), `{"id":"room-anak-jalan","timeoutSeconds":5}`)
	if !strings.Contains(out, "Timeout 5 detik") {
		t.Fatalf("wait_subagent harus timeout jujur: %q", out)
	}
	if time.Since(start) < 4*time.Second {
		t.Fatalf("wait_subagent kembali terlalu cepat: %v", time.Since(start))
	}

	if got := f.app.toolWaitSubagent(context.Background(), ""); !strings.HasPrefix(got, "Error:") {
		t.Fatalf("wait_subagent tanpa id harus error: %q", got)
	}
}

func TestBook2SkillFingerprint(t *testing.T) {
	a := parseSkill("uji", "---\nname: uji\n---\nBadan skill versi satu.")
	b := parseSkill("uji", "---\nname: uji\n---\nBadan skill versi satu.")
	c := parseSkill("uji", "---\nname: uji\n---\nBadan skill versi dua.")
	if len(a.Fingerprint) != 12 {
		t.Fatalf("fingerprint harus 12 hex: %q", a.Fingerprint)
	}
	if a.Fingerprint != b.Fingerprint {
		t.Fatalf("isi sama harus fingerprint sama: %q vs %q", a.Fingerprint, b.Fingerprint)
	}
	if a.Fingerprint == c.Fingerprint {
		t.Fatalf("isi beda harus fingerprint beda: %q", a.Fingerprint)
	}
}

func TestBook2LifecycleHookSubmit(t *testing.T) {
	events := make(chan string, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		events <- fmt.Sprint(payload["event"])
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{"webhookUrl": srv.URL, "webhookEnabled": true}}, 200)
	f.api("POST", "/api/message", object{"text": "halo uji hook"}, 202)
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e := <-events:
			if e == "message.submit" {
				return
			}
		case <-deadline:
			t.Fatal("peristiwa message.submit tidak diterima")
		}
	}
}
