package musehood

import (
	"encoding/json"
	"testing"
)

// TestOrphanRecovery: pesan typing/waiting dan job processing/waiting yang
// terbaca dari data.json (server dimulai ulang di tengah balasan) harus
// ditandai error saat data dimuat, bukan menggantung selamanya.
func TestOrphanRecovery(t *testing.T) {
	d := defaultData()
	d.Messages = append(d.Messages,
		&message{ID: "m-typing", AuthorType: "seat", Seat: "M01", Status: "typing", StatusText: "Plamo sedang mengetik..."},
		&message{ID: "m-waiting", AuthorType: "seat", Seat: "MUSE", Status: "waiting"},
		&message{ID: "m-ok", AuthorType: "seat", Seat: "M01", Status: "completed", Text: "selesai"},
	)
	d.Jobs = append(d.Jobs, &job{ID: "j-1", Status: "processing", Steps: []step{{Seat: "M01", Kind: "chat"}}})
	d.Task = &activeTask{JobID: "j-1", Status: "processing"}

	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseData(raw)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]*message{}
	for _, m := range loaded.Messages {
		byID[m.ID] = m
	}
	if got := byID["m-typing"]; got == nil || got.Status != "error" || got.Error == "" || got.StatusText != "" {
		t.Fatalf("pesan typing tidak dipulihkan: %#v", got)
	}
	if got := byID["m-waiting"]; got == nil || got.Status != "error" {
		t.Fatalf("pesan waiting tidak dipulihkan: %#v", got)
	}
	if got := byID["m-ok"]; got == nil || got.Status != "completed" || got.Text != "selesai" {
		t.Fatalf("pesan completed ikut berubah: %#v", got)
	}
	if len(loaded.Jobs) != 1 || loaded.Jobs[0].Status != "error" || loaded.Jobs[0].CompletedAt == "" {
		t.Fatalf("job tidak dipulihkan: %#v", loaded.Jobs)
	}
	if loaded.Task != nil {
		t.Fatalf("activeTask yatim tidak dibersihkan: %#v", loaded.Task)
	}
}
