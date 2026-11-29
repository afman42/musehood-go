package musehood

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"
)

// TestTrustedHostPatterns menguji pencocokan host untuk akses via
// domain+port dan IP+port: entri persis (hostname/IP), pola "*.domain",
// wildcard "*", serta host yang tetap ditolak.
func TestTrustedHostPatterns(t *testing.T) {
	newApp := func(trusted string) *App {
		app, err := New(Options{
			DataDir:      t.TempDir(),
			Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
			PollInterval: 5 * time.Millisecond,
			MuseWait:     150 * time.Millisecond,
			TrustedHosts: trusted,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(app.Close)
		return app
	}
	cases := []struct {
		trusted string
		host    string // header Host permintaan (boleh berisi port)
		want    bool
	}{
		// Bawaan: hanya loopback.
		{"", "127.0.0.1:3001", true},
		{"", "localhost:8080", true},
		{"", "[::1]:3001", true},
		{"", "contoh.com:3001", false},
		{"", "203.0.113.7:3001", false},
		// Hostname persis, port berapa pun.
		{"contoh.com", "contoh.com:3001", true},
		{"contoh.com", "contoh.com:9999", true},
		{"contoh.com:3001", "contoh.com:8080", true}, // port entri diabaikan
		{"contoh.com", "sub.contoh.com:3001", false},
		{"contoh.com", "jahat.com:3001", false},
		// IP literal v4/v6.
		{"203.0.113.7", "203.0.113.7:3001", true},
		{"203.0.113.7", "203.0.113.8:3001", false},
		{"2001:db8::1", "[2001:db8::1]:3001", true},
		{"[2001:db8::1]", "[2001:db8::1]:8080", true},
		// FQDN dengan titik di akhir adalah host yang sama.
		{"contoh.com", "contoh.com.:3001", true},
		{"203.0.113.7", "203.0.113.7.:3001", true},
		{"*.contoh.com", "chat.contoh.com.:3001", true},
		{"contoh.com.", "contoh.com:3001", true}, // titik di entri juga dinormalkan
		// Pola subdomain.
		{"*.contoh.com", "chat.contoh.com:3001", true},
		{"*.contoh.com", "a.b.contoh.com:3001", true},
		{"*.contoh.com", "contoh.com:3001", false}, // domain telanjang tidak ikut
		{"*.contoh.com", "contoh.com.evil.com:3001", false},
		{"*.contoh.com", "bukancontoh.com:3001", false},
		// Wildcard semua host.
		{"*", "apa-saja.example.org:1234", true},
		{"*", "198.51.100.9:3001", true},
		// Kombinasi daftar.
		{"tunnel.example.net, *.contoh.com, 203.0.113.7", "tunnel.example.net:3001", true},
		{"tunnel.example.net, *.contoh.com, 203.0.113.7", "x.contoh.com:3001", true},
		{"tunnel.example.net, *.contoh.com, 203.0.113.7", "203.0.113.7:3001", true},
		{"tunnel.example.net, *.contoh.com, 203.0.113.7", "lain.example.net:3001", false},
	}
	apps := map[string]*App{}
	for _, tc := range cases {
		app, ok := apps[tc.trusted]
		if !ok {
			app = newApp(tc.trusted)
			apps[tc.trusted] = app
		}
		req := httptest.NewRequest(http.MethodGet, "http://placeholder/api/tools", nil)
		req.Host = tc.host
		err := app.validateHost(req)
		if tc.want && err != nil {
			t.Errorf("TRUSTED_HOSTS=%q host=%q: ingin diterima, ditolak: %v", tc.trusted, tc.host, err)
		}
		if !tc.want && err == nil {
			t.Errorf("TRUSTED_HOSTS=%q host=%q: ingin ditolak, diterima", tc.trusted, tc.host)
		}
	}
}

// TestTrustedHostOriginTetapKetat memastikan pola wildcard tidak
// melonggarkan cek Origin: Origin harus tetap sama dengan Host.
func TestTrustedHostOriginTetapKetat(t *testing.T) {
	app, err := New(Options{
		DataDir:      t.TempDir(),
		Frontend:     fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		PollInterval: 5 * time.Millisecond,
		MuseWait:     150 * time.Millisecond,
		TrustedHosts: "*",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)

	sama := httptest.NewRequest(http.MethodPost, "http://placeholder/api/message", nil)
	sama.Host = "contoh.com:3001"
	sama.Header.Set("Origin", "http://contoh.com:3001")
	if err := app.validateHost(sama); err != nil {
		t.Errorf("origin sama dengan host ditolak: %v", err)
	}

	beda := httptest.NewRequest(http.MethodPost, "http://placeholder/api/message", nil)
	beda.Host = "contoh.com:3001"
	beda.Header.Set("Origin", "http://jahat.example.net")
	if err := app.validateHost(beda); err == nil {
		t.Error("origin berbeda diterima padahal harus ditolak")
	}
}
