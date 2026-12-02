package musehood

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Tes pendalaman hub: antrean pesan persisten (tahan restart),
// hub_inbox menandai terkirim, delegasi antar-kursi selesai dengan
// hasil, dan delegasi gagal dilaporkan.

func TestHubQueuePersistsAcrossRestart(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "hub_message", "M02\npesan antrean untuk GLM")
	if !strings.Contains(out, "terkirim") {
		t.Fatalf("hub_message = %q", out)
	}
	// Restart: tutup app, buka app baru di direktori data yang sama.
	dir := f.dir
	f.app.Close()
	app2, err := New(Options{DataDir: dir, Frontend: f.app.frontend, PollInterval: 5 * time.Millisecond, MuseWait: 150 * time.Millisecond, TrustedHosts: "muse.test"})
	if err != nil {
		t.Fatal(err)
	}
	defer app2.Close()
	app2.mu.Lock()
	found := false
	for _, m := range app2.data.HubMessages {
		if m.ToSeat == "M02" && strings.Contains(m.Text, "pesan antrean") && !m.Delivered {
			found = true
		}
	}
	app2.mu.Unlock()
	if !found {
		t.Fatal("pesan antrean hub tidak bertahan sesudah restart")
	}
	// Kursi tujuan membaca inbox: terkirim sekali, kedua kosong.
	inbox := app2.toolHubInbox(seat{Code: "M02", Name: "GLM"})
	if !strings.Contains(inbox, "pesan antrean untuk GLM") {
		t.Fatalf("hub_inbox = %q", inbox)
	}
	inbox = app2.toolHubInbox(seat{Code: "M02", Name: "GLM"})
	if !strings.Contains(inbox, "Tidak ada pesan hub baru") {
		t.Fatalf("hub_inbox kedua = %q", inbox)
	}
	// Kursi lain tidak menerima pesan itu.
	inbox = app2.toolHubInbox(seat{Code: "M01", Name: "Plamo"})
	if strings.Contains(inbox, "pesan antrean") {
		t.Fatalf("pesan hub bocor ke kursi lain: %q", inbox)
	}
}

func TestHubDelegationCompletes(t *testing.T) {
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path != "POST /v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []struct {
				Role    string
				Content string
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		last := ""
		for _, m := range body.Messages {
			if m.Role == "user" {
				last = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": "HASIL-DELEGASI[" + last + "]"}}}})
	})
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "hub_delegate", "M02\nringkas topik kucing oren")
	if !strings.Contains(out, "Delegasi") || !strings.Contains(out, "hub_delegation") {
		t.Fatalf("hub_delegate = %q", out)
	}
	// Ambil id delegasi dari data.
	f.app.mu.Lock()
	if len(f.app.data.Delegations) != 1 {
		f.app.mu.Unlock()
		t.Fatalf("delegasi = %+v", f.app.data.Delegations)
	}
	id := f.app.data.Delegations[0].ID
	f.app.mu.Unlock()
	// Tunggu selesai.
	deadline := time.Now().Add(15 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		status = ompRun(t, f, ctx, "hub_delegation", id)
		if strings.Contains(status, "selesai") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(status, "HASIL-DELEGASI") || !strings.Contains(status, "kucing oren") {
		t.Fatalf("hub_delegation = %q", status)
	}
	// Hasil juga diposting sebagai pesan ruang dari kursi tujuan.
	s := f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if text, _ := m["text"].(string); strings.Contains(text, "[delegasi untuk M01]") {
				return true
			}
		}
		return false
	})
	_ = s
}

func TestHubDelegationFailureReported(t *testing.T) {
	// Gateway selalu 500: tanpa fastRetry, backoff reconnect
	// (2+5+15+30 dtk) melewati batas tunggu tes ini.
	fastRetry(t)
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path == "POST /v1/chat/completions" {
			http.Error(w, "gateway meledak", 500)
			return
		}
		http.NotFound(w, r)
	})
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "hub_delegate", "M02\ntugas yang akan gagal")
	if !strings.Contains(out, "Delegasi") {
		t.Fatalf("hub_delegate = %q", out)
	}
	f.app.mu.Lock()
	id := f.app.data.Delegations[0].ID
	f.app.mu.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		status = ompRun(t, f, ctx, "hub_delegation", id)
		if strings.Contains(status, "gagal") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(status, "gagal") {
		t.Fatalf("delegasi gagal tidak dilaporkan: %q", status)
	}
	// Daftar delegasi (argumen kosong) memuat status failed.
	list := ompRun(t, f, ctx, "hub_delegation", "")
	if !strings.Contains(list, "[failed]") {
		t.Fatalf("daftar delegasi = %q", list)
	}
}
