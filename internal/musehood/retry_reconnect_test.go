package musehood

// Tes reconnect provider (2 Des 2026): retry dengan backoff naik untuk
// 429/5xx/transport, Retry-After dihormati (detik + tanggal HTTP),
// error permanen tidak diulang, dan stream diulang hanya sebelum
// baris pertama terkirim.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryDelaysDefault(t *testing.T) {
	want := []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second}
	if len(retryDelays) != len(want) {
		t.Fatal("jumlah retry bawaan berubah:", retryDelays)
	}
	for i := range want {
		if retryDelays[i] != want[i] {
			t.Fatal("jeda retry bawaan berubah:", retryDelays)
		}
	}
}

func TestParseRetryAfterForms(t *testing.T) {
	mk := func(value string) *http.Response {
		return &http.Response{Header: http.Header{"Retry-After": []string{value}}}
	}
	if got := parseRetryAfter(mk("30")); got != 30*time.Second {
		t.Fatal("bentuk detik:", got)
	}
	if got := parseRetryAfter(mk("3600")); got != retryAfterCap {
		t.Fatal("batas atas detik:", got)
	}
	date := time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(mk(date)); got < 15*time.Second || got > 21*time.Second {
		t.Fatal("bentuk tanggal HTTP:", got)
	}
	past := time.Now().Add(-time.Minute).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(mk(past)); got != 0 {
		t.Fatal("tanggal lampau harus 0:", got)
	}
	if got := parseRetryAfter(mk("bukan-angka")); got != 0 {
		t.Fatal("nilai rusak harus 0:", got)
	}
	if got := parseRetryAfter(mk("")); got != 0 {
		t.Fatal("kosong harus 0:", got)
	}
	if got := parseRetryAfter(nil); got != 0 {
		t.Fatal("nil harus 0:", got)
	}
}

func TestRetryDelayNeverShorterThanRetryAfter(t *testing.T) {
	old := retryDelays
	retryDelays = []time.Duration{2 * time.Second, 5 * time.Second}
	t.Cleanup(func() { retryDelays = old })
	if got := retryDelay(1, 0); got != 2*time.Second {
		t.Fatal("tanpa Retry-After pakai backoff:", got)
	}
	if got := retryDelay(1, 20*time.Second); got != 20*time.Second {
		t.Fatal("Retry-After lebih panjang menang:", got)
	}
	if got := retryDelay(2, time.Second); got != 5*time.Second {
		t.Fatal("Retry-After pendek tidak memendekkan backoff:", got)
	}
}

func TestGateway429ReconnectThenSuccess(t *testing.T) {
	fastRetry(t)
	var hits atomic.Int32
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"limited"}]}`)
			return
		}
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			io.WriteString(w, `{"error":{"message":"rate limit exceeded"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"lolos sesudah reconnect"}}]}`)
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"toolsEnabled": false, "nativeToolsEnabled": false}}, 200)
	f.api("POST", "/api/settings", object{"seats": []object{{"code": "M01", "model": "limited"}}}, 200)
	start := time.Now()
	f.api("POST", "/api/message", object{"text": "@M01 coba"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "lolos sesudah reconnect" {
		t.Fatal(msgs[1])
	}
	if hits.Load() != 2 {
		t.Fatal("429 harus di-reconnect tepat sekali di sini:", hits.Load())
	}
	// Retry-After 1 detik mengalahkan backoff tes 1 ms.
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatal("Retry-After tidak dihormati, jeda hanya", elapsed)
	}
}

func TestGateway500ExhaustsRetriesKeepsProviderMessage(t *testing.T) {
	fastRetry(t) // 2 jeda -> 3 percobaan
	var hits atomic.Int32
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"down"}]}`)
			return
		}
		hits.Add(1)
		w.WriteHeader(503)
		io.WriteString(w, `{"error":{"message":"upstream sibuk, coba lagi"}}`)
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"toolsEnabled": false, "nativeToolsEnabled": false}}, 200)
	f.api("POST", "/api/settings", object{"seats": []object{{"code": "M01", "model": "down"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 coba"}, 202)
	msgs := f.finish(2)
	errText, _ := msgs[1]["error"].(string)
	if !strings.Contains(errText, "503") || !strings.Contains(errText, "upstream sibuk, coba lagi") {
		t.Fatal("pesan provider harus diteruskan apa adanya:", msgs[1])
	}
	if hits.Load() != 3 {
		t.Fatal("percobaan harus berhenti di batas retry:", hits.Load())
	}
}

func TestStreamReconnectBeforeFirstLine(t *testing.T) {
	fastRetry(t)
	f := setup(t, nil)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(500)
			io.WriteString(w, "sementara")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"halo\"}}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	var lines []string
	err := f.app.gatewayStream(context.Background(), srv.URL+"/v1/chat/completions", map[string]any{"model": "m", "stream": true}, nil, func(line string) {
		lines = append(lines, line)
	})
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatal("stream 500 sebelum baris pertama harus di-reconnect:", hits.Load())
	}
	if len(lines) != 2 || !strings.Contains(lines[0], "halo") {
		t.Fatal("baris stream tidak utuh:", lines)
	}
}

func TestStreamPermanentErrorNotRetried(t *testing.T) {
	fastRetry(t)
	f := setup(t, nil)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(400)
		io.WriteString(w, "permintaan buruk")
	}))
	t.Cleanup(srv.Close)
	err := f.app.gatewayStream(context.Background(), srv.URL+"/v1/chat/completions", map[string]any{"model": "m", "stream": true}, nil, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatal("error 400 stream harus diteruskan:", err)
	}
	if hits.Load() != 1 {
		t.Fatal("400 tidak boleh di-reconnect:", hits.Load())
	}
}
