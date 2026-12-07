package musehood

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// waitFor menunggu sampai cond benar, memeriksa berkala sampai batas
// 15 detik. Dipakai tes sebagai pengganti time.Sleep tetap: tes
// lanjut begitu keadaan tercapai, dan gagal jelas bila tidak.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	waitForTimeout(t, what, 15*time.Second, cond)
}

// waitForTimeout sama seperti waitFor dengan batas waktu sendiri.
func waitForTimeout(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout menunggu: %s", what)
}

// chainGatewayHandler adalah mock gateway generik (nama lama dari
// tes rantai yang sudah dihapus): menjawab POST /v1/chat/completions
// dengan teks dari fn atas pesan user terakhir.
func chainGatewayHandler(t *testing.T, fn func(userText string) (string, int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		text, status := fn(last)
		if status != 200 {
			http.Error(w, text, status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": text}}}})
	}
}
