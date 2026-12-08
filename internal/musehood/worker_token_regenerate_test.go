package musehood

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWorkerTokenRegenerate: token pekerja lama harus langsung tidak
// berlaku sesudah regenerasi, token baru diterima, dan worker-token.txt
// berisi token baru. Endpoint mengikuti pola external-token/regenerate.
func TestWorkerTokenRegenerate(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	// PIN aktif agar endpoint antrean butuh token pekerja dan endpoint
	// regenerasi butuh sesi pemilik.
	status, pinHeader, pinRaw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, pinRaw)
	}
	auth := sessionHeaders(t, pinHeader, pinRaw)

	readTokenFile := func() string {
		raw, err := os.ReadFile(filepath.Join(f.dir, "worker-token.txt"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(raw))
	}
	oldToken := readTokenFile()
	if len(oldToken) != 64 {
		t.Fatalf("token awal tidak valid: %q", oldToken)
	}

	// Tanpa sesi pemilik: regenerasi ditolak.
	if status, _, _ := doRaw(t, "POST", base+"/api/worker-token/regenerate", object{}, nil); status != 401 {
		t.Fatalf("regenerasi tanpa auth harus 401, dapat %d", status)
	}

	// Regenerasi dengan sesi pemilik.
	status, _, raw := doRaw(t, "POST", base+"/api/worker-token/regenerate", object{}, auth)
	if status != 200 {
		t.Fatalf("regenerasi = %d %s", status, raw)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Token) != 64 {
		t.Fatalf("token baru tidak valid: %s", raw)
	}
	if out.Token == oldToken {
		t.Fatal("token baru sama dengan token lama")
	}

	// Token lama langsung tidak berlaku; token baru diterima.
	worker := func(token string) map[string]string {
		return map[string]string{"X-Worker-Token": token}
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/queue/muse", nil, worker(oldToken)); status != 401 {
		t.Fatalf("token lama sesudah regenerasi harus 401, dapat %d", status)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/queue/muse", nil, worker(out.Token)); status != 200 {
		t.Fatalf("token baru harus 200, dapat %d", status)
	}

	// worker-token.txt diperbarui ke token baru.
	if got := readTokenFile(); got != out.Token {
		t.Fatalf("worker-token.txt tidak berisi token baru")
	}

	// Regenerasi kedua: token pertama hasil regenerasi ikut gugur.
	status, _, raw = doRaw(t, "POST", base+"/api/worker-token/regenerate", object{}, auth)
	if status != 200 {
		t.Fatalf("regenerasi kedua = %d %s", status, raw)
	}
	var out2 struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out2); err != nil || len(out2.Token) != 64 {
		t.Fatalf("token kedua tidak valid: %s", raw)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/queue/muse", nil, worker(out.Token)); status != 401 {
		t.Fatalf("token hasil regenerasi pertama harus 401 sesudah regenerasi kedua, dapat %d", status)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/queue/muse", nil, worker(out2.Token)); status != 200 {
		t.Fatalf("token hasil regenerasi kedua harus 200, dapat %d", status)
	}
	if got := readTokenFile(); got != out2.Token {
		t.Fatalf("worker-token.txt tidak berisi token kedua")
	}
}
