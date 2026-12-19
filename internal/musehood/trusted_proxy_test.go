package musehood

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// Tes proxy tepercaya: X-Forwarded-For/Proto hanya dipercaya bila
// alamat remote ada di daftar proxy tepercaya. Bawaan: loopback saja.

func proxyTestApp(t *testing.T, trusted string) *App {
	t.Helper()
	app, err := New(Options{
		DataDir:        t.TempDir(),
		Frontend:       fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Musehood")}},
		TrustedHosts:   "muse.test",
		TrustedProxies: trusted,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app
}

func proxyRequest(remote, xff, xfp string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "http://muse.test/", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	if xfp != "" {
		r.Header.Set("X-Forwarded-Proto", xfp)
	}
	return r
}

func TestClientIPTrustedProxy(t *testing.T) {
	app := proxyTestApp(t, "") // bawaan: loopback saja
	cases := []struct {
		name   string
		remote string
		xff    string
		want   string
	}{
		{"loopback dipercaya", "127.0.0.1:5000", "203.0.113.7", "203.0.113.7"},
		{"loopback v6 dipercaya", "[::1]:5000", "203.0.113.7", "203.0.113.7"},
		{"spoof dari IP asing diabaikan", "198.51.100.9:5000", "203.0.113.7", "198.51.100.9"},
		{"tanpa header pakai remote", "198.51.100.9:5000", "", "198.51.100.9"},
		{"hop terakhir yang dipakai", "127.0.0.1:5000", "203.0.113.7, 10.0.0.1", "10.0.0.1"},
		{"nilai palsu klien di depan diabaikan", "127.0.0.1:5000", "198.51.100.1, 203.0.113.9", "203.0.113.9"},
	}
	for _, tc := range cases {
		if got := app.clientIP(proxyRequest(tc.remote, tc.xff, "")); got != tc.want {
			t.Errorf("%s: clientIP = %q, mau %q", tc.name, got, tc.want)
		}
	}
}

func TestClientIPCustomProxyList(t *testing.T) {
	app := proxyTestApp(t, "10.0.0.0/8, 192.0.2.1")
	cases := []struct {
		name   string
		remote string
		xff    string
		want   string
	}{
		{"CIDR tepercaya", "10.1.2.3:5000", "203.0.113.7", "203.0.113.7"},
		{"IP tunggal tepercaya", "192.0.2.1:5000", "203.0.113.7", "203.0.113.7"},
		{"loopback tidak lagi tepercaya", "127.0.0.1:5000", "203.0.113.7", "127.0.0.1"},
		{"di luar CIDR diabaikan", "172.16.0.1:5000", "203.0.113.7", "172.16.0.1"},
	}
	for _, tc := range cases {
		if got := app.clientIP(proxyRequest(tc.remote, tc.xff, "")); got != tc.want {
			t.Errorf("%s: clientIP = %q, mau %q", tc.name, got, tc.want)
		}
	}
}

func TestRequestIsHTTPSTrustedProxy(t *testing.T) {
	app := proxyTestApp(t, "")
	if !app.requestIsHTTPS(proxyRequest("127.0.0.1:5000", "", "https")) {
		t.Error("X-Forwarded-Proto https dari loopback harus dipercaya")
	}
	if app.requestIsHTTPS(proxyRequest("198.51.100.9:5000", "", "https")) {
		t.Error("X-Forwarded-Proto https dari IP asing harus diabaikan")
	}
	if app.requestIsHTTPS(proxyRequest("127.0.0.1:5000", "", "http")) {
		t.Error("proto http bukan https")
	}
}

// TestLoginRateLimitViaTrustedProxy: E2E login lewat proxy tepercaya —
// kegagalan dari X-Forwarded-For yang sama mengunci IP itu (429),
// sedangkan spoof XFF dari remote yang tidak tepercaya tidak bisa
// menghindari kunci IP aslinya.
func TestLoginRateLimitViaTrustedProxy(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	// httptest server: RemoteAddr loopback = proxy tepercaya bawaan,
	// jadi XFF dipercaya dan menjadi kunci rate-limit.
	spoof := map[string]string{"X-Forwarded-For": "203.0.113.77"}
	for i := 0; i < 5; i++ {
		if status, _, _ := doRaw(t, "POST", base+"/api/login", object{"pin": "salah"}, spoof); status != 401 {
			t.Fatalf("login salah ke-%d = %d", i+1, status)
		}
	}
	if status, _, _ := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, spoof); status != 429 {
		t.Fatalf("IP XFF yang sama harus terkunci 429, dapat %d", status)
	}
	// IP XFF lain tidak ikut terkunci.
	other := map[string]string{"X-Forwarded-For": "203.0.113.78"}
	if status, _, _ := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, other); status != 200 {
		t.Fatalf("login IP XFF lain = %d", status)
	}
}
