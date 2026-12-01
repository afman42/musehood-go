package musehood

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// TestHealthzPublic memeriksa endpoint /healthz untuk monitoring eksternal:
// bisa diakses tanpa PIN/sesi, hanya mengembalikan status + versi, dan
// menolak method selain GET/HEAD.
func TestHealthzPublic(t *testing.T) {
	f := setup(t, nil)

	res, err := http.Get(f.server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("GET /healthz = %d, mau 200: %s", res.StatusCode, raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("GET /healthz bukan JSON: %v (%s)", err, raw)
	}
	if out["status"] != "ok" {
		t.Fatalf("status healthz = %v, mau ok", out["status"])
	}
	if _, ok := out["version"]; !ok {
		t.Fatalf("healthz tanpa field version: %v", out)
	}
	if len(out) != 2 {
		t.Fatalf("healthz membocorkan field lain: %v", out)
	}

	// PIN aktif pun /healthz tetap publik (tanpa cookie sesi).
	f.api("POST", "/api/pin", object{"pin": "1234"}, 200)
	res, err = http.Get(f.server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("GET /healthz dengan PIN aktif = %d, mau 200: %s", res.StatusCode, raw)
	}

	// Method selain GET/HEAD ditolak.
	res, err = http.Post(f.server.URL+"/healthz", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz = %d, mau 405", res.StatusCode)
	}
}
