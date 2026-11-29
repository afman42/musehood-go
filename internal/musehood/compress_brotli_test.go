package musehood

import (
	"bytes"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

// Tes pendalaman kompresi: negosiasi brotli/gzip (termasuk q),
// brotli untuk API JSON + aset statis (ETag/304 tetap jalan), dan
// HTTP/2 cleartext (h2c) di atas handler aplikasi.

func unbrotli(t *testing.T, body []byte) []byte {
	t.Helper()
	raw, err := io.ReadAll(brotli.NewReader(bytes.NewReader(body)))
	if err != nil {
		t.Fatalf("brotli decode: %v", err)
	}
	return raw
}

func TestNegotiateEncoding(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", ""},
		{"gzip", "gzip"},
		{"br", "br"},
		{"gzip, br", "br"},
		{"br;q=0.5, gzip", "gzip"},
		{"br;q=0, gzip", "gzip"},
		{"gzip;q=0, br;q=0", ""},
		{"*", "br"},
		{"deflate", ""},
		{"gzip;q=0", ""},
		{"br;q=0.8, gzip;q=0.9", "gzip"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			req.Header.Set("Accept-Encoding", tc.header)
		}
		if got := negotiateEncoding(req); got != tc.want {
			t.Errorf("Accept-Encoding %q -> %q, mau %q", tc.header, got, tc.want)
		}
	}
}

func TestAPIJSONBrotliCompression(t *testing.T) {
	app := staticApp(t)
	rec := httptest.NewRecorder()
	app.writeJSON(rec, apiJSONRequest(map[string]string{"Accept-Encoding": "gzip, deflate, br"}), 200, bigJSONValue, nil)
	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding %q, mau br", got)
	}
	body := rec.Body.Bytes()
	want := append(append([]byte{}, bigJSONValue...), '\n')
	if got := unbrotli(t, body); string(got) != string(want) {
		t.Fatal("hasil brotli tidak sama dengan badan asli")
	}
	// Brotli harus tidak lebih besar dari gzip untuk badan yang sama.
	recGz := httptest.NewRecorder()
	app.writeJSON(recGz, apiJSONRequest(map[string]string{"Accept-Encoding": "gzip"}), 200, bigJSONValue, nil)
	t.Logf("ukuran badan %d byte: brotli %d byte, gzip %d byte", len(want), len(body), recGz.Body.Len())
	if len(body) > recGz.Body.Len() {
		t.Fatalf("brotli %d byte lebih besar dari gzip %d byte", len(body), recGz.Body.Len())
	}
}

func TestAPIJSONBrotliQZeroFallsBackGzip(t *testing.T) {
	app := staticApp(t)
	rec := httptest.NewRecorder()
	app.writeJSON(rec, apiJSONRequest(map[string]string{"Accept-Encoding": "br;q=0, gzip"}), 200, bigJSONValue, nil)
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding %q, mau gzip (br q=0)", got)
	}
}

func TestStaticAssetBrotliAndETag(t *testing.T) {
	app := staticApp(t)
	raw := []byte(strings.Repeat("body { color: #123456; } /* musehood */\n", 80))
	req := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	req.Header.Set("Accept-Encoding", "br, gzip")
	rec := httptest.NewRecorder()
	app.serveEmbedded(rec, req, "style.css", raw)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding %q, mau br", got)
	}
	if got := unbrotli(t, rec.Body.Bytes()); string(got) != string(raw) {
		t.Fatal("aset brotli tidak sama dengan asli")
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("ETag kosong")
	}
	// Revalidasi: If-None-Match yang sama -> 304 tanpa badan.
	req2 := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	req2.Header.Set("Accept-Encoding", "br, gzip")
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	app.serveEmbedded(rec2, req2, "style.css", raw)
	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Fatalf("revalidasi = %d (%d byte), mau 304 kosong", rec2.Code, rec2.Body.Len())
	}
	// Klien gzip-saja tetap dapat gzip dengan ETag berbeda.
	req3 := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	req3.Header.Set("Accept-Encoding", "gzip")
	rec3 := httptest.NewRecorder()
	app.serveEmbedded(rec3, req3, "style.css", raw)
	if got := rec3.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding %q, mau gzip", got)
	}
	gz, err := gzip.NewReader(bytes.NewReader(rec3.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(gz)
	if string(plain) != string(raw) {
		t.Fatal("aset gzip tidak sama dengan asli")
	}
	if rec3.Header().Get("ETag") == etag {
		t.Fatal("ETag brotli dan gzip tidak boleh sama")
	}
	t.Logf("aset %d byte: brotli %d byte, gzip %d byte", len(raw), rec.Body.Len(), rec3.Body.Len())
}

// TestH2CServer: handler aplikasi dengan Protocols unencrypted
// HTTP/2 (stdlib) menjawab HTTP/2 prior-knowledge dan HTTP/1.1 biasa.
func TestH2CServer(t *testing.T) {
	app := staticApp(t)
	protocols := &http.Protocols{}
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{Handler: app, Protocols: protocols}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	addr := listener.Addr().String()

	h2Protocols := &http.Protocols{}
	h2Protocols.SetUnencryptedHTTP2(true)
	h2 := &http.Client{Transport: &http.Transport{Protocols: h2Protocols}}
	resp, err := h2.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("h2c GET: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.ProtoMajor != 2 {
		t.Fatalf("proto = %s, mau HTTP/2", resp.Proto)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status h2c %d", resp.StatusCode)
	}

	resp1, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("http1 GET: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp1.Body)
	resp1.Body.Close()
	if resp1.ProtoMajor != 1 || resp1.StatusCode != 200 {
		t.Fatalf("http1 = %s %d", resp1.Proto, resp1.StatusCode)
	}
}
