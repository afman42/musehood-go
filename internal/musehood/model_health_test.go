package musehood

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Kesehatan per model: fetch + tes berkala menandai model mati,
// kursi yang memakainya terlihat tidak sehat, dan fallback melewati
// model yang diketahui mati.

// fakeModelProvider melayani /v1/models dan /v1/chat/completions;
// model "model-mati" selalu gagal 500.
func fakeModelProvider(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = w.Write([]byte(`{"data":[{"id":"model-baik"},{"id":"model-mati"}]}`))
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			var body struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Model == "model-mati" {
				http.Error(w, `{"error":{"message":"model tidak tersedia"}}`, 500)
				return
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func modelHealthApp(t *testing.T, stub *httptest.Server) *App {
	t.Helper()
	app, err := New(Options{
		DataDir:      t.TempDir(),
		Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		PollInterval: 5 * time.Millisecond,
		MuseWait:     150 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	app.mu.Lock()
	app.data.Providers = []gatewayProvider{
		{ID: "p-uji", Name: "Uji", Alias: "uji", BaseURL: stub.URL + "/v1", Protocol: "openai", APIKey: "kunci-uji"},
	}
	app.data.Settings.ActiveProviderID = "p-uji"
	model := "uji/model-mati"
	for i := range app.data.Seats {
		if app.data.Seats[i].Code == "M01" {
			app.data.Seats[i].Model = &model
		}
	}
	app.mu.Unlock()
	return app
}

func TestModelHealthDetectsDeadModel(t *testing.T) {
	stub := fakeModelProvider(t)
	defer stub.Close()
	app := modelHealthApp(t, stub)

	app.checkModelHealthOnce(context.Background())

	good, ok := app.modelHealthOf("p-uji", "model-baik")
	if !ok || !good.OK {
		t.Fatalf("model-baik harus sehat: %+v ok=%v", good, ok)
	}
	dead, ok := app.modelHealthOf("p-uji", "model-mati")
	if !ok || dead.OK {
		t.Fatalf("model-mati harus terdeteksi mati: %+v ok=%v", dead, ok)
	}
	if dead.Error == "" {
		t.Fatal("model mati harus membawa pesan error")
	}

	// Kursi M01 memakai model mati -> kesehatan kursi tidak OK.
	app.mu.Lock()
	var seatM01 seat
	for _, s := range app.data.Seats {
		if s.Code == "M01" {
			seatM01 = s
		}
	}
	h := app.seatHealthLocked(seatM01)
	app.mu.Unlock()
	if h == nil || h.OK {
		t.Fatalf("kursi dengan model mati harus tidak sehat: %+v", h)
	}
	if !strings.Contains(h.Error, "model-mati") {
		t.Fatalf("error kursi harus menyebut model: %q", h.Error)
	}
}

func TestModelHealthIntervalSetting(t *testing.T) {
	app, err := New(Options{DataDir: t.TempDir(), Frontend: fstest.MapFS{"index.html": {Data: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	if got := app.modelHealthInterval(); got != 30*time.Minute {
		t.Fatalf("bawaan harus 30 menit, dapat %v", got)
	}
	zero := 0
	app.mu.Lock()
	app.data.Settings.ModelHealthMinutes = &zero
	app.mu.Unlock()
	if got := app.modelHealthInterval(); got != 0 {
		t.Fatalf("0 berarti mati, dapat %v", got)
	}
	five := 5
	app.mu.Lock()
	app.data.Settings.ModelHealthMinutes = &five
	app.mu.Unlock()
	if got := app.modelHealthInterval(); got != 5*time.Minute {
		t.Fatalf("5 menit harus dihormati, dapat %v", got)
	}
}

// TestSeatHealthDeadModelBeforeProviderCheck: model kursi yang
// ditandai mati oleh cek per model harus terlihat tidak sehat bahkan
// sebelum cek provider pertama mengisi peta kesehatan provider.
func TestSeatHealthDeadModelBeforeProviderCheck(t *testing.T) {
	stub := fakeModelProvider(t)
	defer stub.Close()
	app := modelHealthApp(t, stub)
	app.checkModelHealthOnce(context.Background())
	app.mu.Lock()
	var seatM01 seat
	for _, s := range app.data.Seats {
		if s.Code == "M01" {
			seatM01 = s
		}
	}
	h := app.seatHealthLocked(seatM01)
	app.mu.Unlock()
	if h == nil || h.OK {
		t.Fatalf("kursi dengan model mati harus tidak sehat sebelum cek provider: %+v", h)
	}
	if !strings.Contains(h.Error, "model-mati") {
		t.Fatalf("error kursi harus menyebut model: %q", h.Error)
	}
}
