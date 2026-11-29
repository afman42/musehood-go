package musehood

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"testing/fstest"
	"time"
)

// newSeatHealthApp membuat App uji dengan dua provider: "baik" (alias bk,
// aktif) dan "buruk" (alias br). Kursi default: MUSE (muse), M10 Opus
// (model bk/model-a), sisanya gateway tanpa model (provider aktif).
func newSeatHealthApp(t *testing.T) *App {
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
		{ID: "p-baik", Name: "Baik", Alias: "bk", BaseURL: "https://baik.example/v1", Protocol: "openai"},
		{ID: "p-buruk", Name: "Buruk", Alias: "br", BaseURL: "https://buruk.example/v1", Protocol: "openai"},
	}
	app.data.Settings.ActiveProviderID = "p-baik"
	for i := range app.data.Seats {
		switch app.data.Seats[i].Code {
		case "M10":
			app.data.Seats[i].Model = ptr("bk/model-a")
		case "M01":
			app.data.Seats[i].Model = ptr("br/model-b")
		case "M02":
			app.data.Seats[i].Model = ptr("model-tanpa-alias")
		}
	}
	app.mu.Unlock()
	return app
}

func findSeatIn(seats []seat, code string) *seat {
	for i := range seats {
		if seats[i].Code == code {
			return &seats[i]
		}
	}
	return nil
}

// TestSeatHealthStates: hijau dari cek OK, merah dari cek error, abu dari
// belum dicek; provider kursi ditentukan alias model / provider aktif.
func TestSeatHealthStates(t *testing.T) {
	app := newSeatHealthApp(t)
	app.healthMu.Lock()
	app.health["p-baik"] = providerHealth{OK: true, LatencyMs: 12, CheckedAt: now()}
	app.health["p-buruk"] = providerHealth{OK: false, LatencyMs: 3, CheckedAt: now(), Error: "koneksi ditolak"}
	app.healthMu.Unlock()

	app.mu.Lock()
	st := app.stateLocked()
	app.mu.Unlock()
	blob, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Seats    []seat `json:"seats"`
		Presence struct {
			Present int `json:"present"`
			Total   int `json:"total"`
		} `json:"presence"`
	}
	if err := json.Unmarshal(blob, &raw); err != nil {
		t.Fatal(err)
	}
	seats := raw.Seats

	opus := findSeatIn(seats, "M10") // bk/model-a -> p-baik OK
	if opus == nil || opus.Health == nil || !opus.Health.OK || !opus.Present {
		t.Fatalf("Opus harus hijau: %+v", opus)
	}
	plamo := findSeatIn(seats, "M01") // br/model-b -> p-buruk error
	if plamo == nil || plamo.Health == nil || plamo.Health.OK || plamo.Present {
		t.Fatalf("Plamo harus merah: %+v", plamo)
	}
	if plamo.Health.Error != "koneksi ditolak" {
		t.Fatalf("error Plamo = %q", plamo.Health.Error)
	}
	glm := findSeatIn(seats, "M02") // tanpa alias -> provider aktif p-baik
	if glm == nil || glm.Health == nil || !glm.Health.OK || !glm.Present {
		t.Fatalf("GLM harus hijau via provider aktif: %+v", glm)
	}
	muse := findSeatIn(seats, "MUSE") // belum pernah poll -> abu
	if muse == nil || muse.Health != nil || muse.Present {
		t.Fatalf("Muse harus abu sebelum poll: %+v", muse)
	}
	// Hadir = pemilik (1) + kursi hijau (M10, M02, dan kursi gateway lain
	// tanpa model yang jatuh ke provider aktif p-baik: M03, M04, M05).
	if raw.Presence.Present != 1+5 || raw.Presence.Total != 1+len(seats) {
		t.Fatalf("presence = %+v, kursi hijau harus 5 + pemilik", raw.Presence)
	}
	// Health tidak boleh bocor ke data tersimpan.
	app.mu.Lock()
	for _, s := range app.data.Seats {
		if s.Health != nil {
			t.Fatalf("Health kursi %s bocor ke data tersimpan", s.Code)
		}
	}
	app.mu.Unlock()
}

// TestSeatHealthCircuitOpen: circuit breaker terbuka membuat kursi merah
// walau cek terakhir OK.
func TestSeatHealthCircuitOpen(t *testing.T) {
	app := newSeatHealthApp(t)
	app.healthMu.Lock()
	app.health["p-baik"] = providerHealth{OK: true, CheckedAt: now()}
	app.healthMu.Unlock()
	key := breakerKeyForURL("https://baik.example/v1")
	app.breakerMu.Lock()
	app.breakers[key] = &circuitBreaker{failures: breakerFailureThreshold, openUntil: time.Now().Add(time.Minute)}
	app.breakerMu.Unlock()

	app.mu.Lock()
	s := findSeatIn(app.data.Seats, "M10")
	h := app.seatHealthLocked(*s)
	app.mu.Unlock()
	if h == nil || h.OK || h.Circuit != "open" {
		t.Fatalf("circuit terbuka harus merah: %+v", h)
	}
}

// TestMuseSeatHealthPoll: kursi Muse hijau saat poll segar, merah saat
// basi, abu saat belum pernah poll.
func TestMuseSeatHealthPoll(t *testing.T) {
	app := newSeatHealthApp(t)
	if h := app.museSeatHealth(); h != nil {
		t.Fatalf("belum poll harus nil, dapat %+v", h)
	}
	app.noteWorkerPoll()
	if h := app.museSeatHealth(); h == nil || !h.OK {
		t.Fatalf("poll segar harus OK: %+v", h)
	}
	app.healthMu.Lock()
	app.workerLastPoll = time.Now().Add(-workerPollFreshFor - time.Minute)
	app.healthMu.Unlock()
	if h := app.museSeatHealth(); h == nil || h.OK || h.Error == "" {
		t.Fatalf("poll basi harus bermasalah: %+v", h)
	}
}

// TestHealthRecheckDedup: cek ulang sesudah kegagalan dibatasi sekali per
// jendela per provider; breakerRecord hanya memicu untuk kegagalan terhitung.
func TestHealthRecheckDedup(t *testing.T) {
	app := newSeatHealthApp(t)
	key := breakerKeyForURL("https://baik.example/v1")
	app.scheduleHealthRecheck(key)
	app.scheduleHealthRecheck(key) // kedua dalam jendela: tidak menjadwalkan lagi
	app.healthMu.Lock()
	at, seen := app.healthRecheckAt["p-baik"]
	app.healthMu.Unlock()
	if !seen || at.IsZero() {
		t.Fatal("healthRecheckAt p-baik harus tercatat")
	}
	// Kegagalan 4xx bukan sinyal kesehatan: breakerRecord tidak memicu recheck.
	app.healthMu.Lock()
	app.healthRecheckAt = map[string]time.Time{}
	app.healthMu.Unlock()
	app.breakerRecord(key, &apiError{status: http.StatusBadRequest, message: "buruk"})
	app.healthMu.Lock()
	_, seen = app.healthRecheckAt["p-baik"]
	app.healthMu.Unlock()
	if seen {
		t.Fatal("error 400 tidak boleh memicu cek ulang")
	}
	// Kegagalan 5xx terhitung: memicu cek ulang.
	app.breakerRecord(key, &apiError{status: http.StatusBadGateway, message: "tumbang"})
	app.healthMu.Lock()
	_, seen = app.healthRecheckAt["p-baik"]
	app.healthMu.Unlock()
	if !seen {
		t.Fatal("error 502 harus memicu cek ulang")
	}
	// Error non-API tidak terhitung.
	if countedGatewayFailure(errors.New("biasa")) {
		t.Fatal("error non-API tidak boleh terhitung")
	}
}

// TestHealthCheckBypassesBreaker: ping cek kesehatan yang sukses tidak
// boleh me-reset hitungan kegagalan circuit breaker chat, dan tidak
// digagalkan cepat oleh breaker yang terbuka.
func TestHealthCheckBypassesBreaker(t *testing.T) {
	app := newSeatHealthApp(t)
	target := "https://baik.example/v1/chat/completions"
	key := breakerKeyForURL(target)
	app.breakerMu.Lock()
	app.breakers[key] = &circuitBreaker{failures: breakerFailureThreshold - 1}
	app.breakerMu.Unlock()
	okAttempt := func() gatewayAttempt { return gatewayAttempt{raw: []byte("{}"), status: 200} }

	hctx := context.WithValue(context.Background(), healthCheckCtxKey{}, true)
	if _, err := app.runGatewayAttempts(hctx, target, okAttempt); err != nil {
		t.Fatal(err)
	}
	app.breakerMu.Lock()
	got := app.breakers[key].failures
	app.breakerMu.Unlock()
	if got != breakerFailureThreshold-1 {
		t.Fatalf("cek kesehatan mengubah breaker: failures=%d", got)
	}

	// Breaker terbuka: panggilan chat gagal cepat, cek kesehatan tetap jalan.
	app.breakerMu.Lock()
	app.breakers[key].failures = breakerFailureThreshold
	app.breakers[key].openUntil = time.Now().Add(time.Minute)
	app.breakerMu.Unlock()
	if _, err := app.runGatewayAttempts(context.Background(), target, okAttempt); err == nil {
		t.Fatal("chat harus gagal cepat saat breaker terbuka")
	}
	if _, err := app.runGatewayAttempts(hctx, target, okAttempt); err != nil {
		t.Fatalf("cek kesehatan harus melewati breaker terbuka: %v", err)
	}
}
