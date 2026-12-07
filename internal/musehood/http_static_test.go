package musehood

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// Tes regresi Fix 1: berkas konten pengguna (uploads/exports/avatars/
// images di direktori data) tidak lagi publik bila PIN aktif — butuh
// cookie sesi + sesi halaman (header, atau ?ps= untuk <img>). Tanpa
// PIN, bebas seperti lama. SPA dan avatar bawaan (aset tertanam
// frontend) tetap publik.
func TestStaticUserContentRequiresPIN(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	// Unggah satu berkas lewat API (tanpa PIN).
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", "catatan.txt")
	part.Write([]byte("isi rahasia"))
	w.Close()
	res, err := http.Post(base+"/api/upload-file", w.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	var out object
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	uploadURL, _ := out["url"].(string)
	if !strings.HasPrefix(uploadURL, "/uploads/") {
		t.Fatalf("url unggahan = %q", uploadURL)
	}
	// Avatar kustom + ekspor ditulis langsung ke direktori data.
	if err := os.MkdirAll(filepath.Join(f.dir, "avatars"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "avatars", "custom-uji.png"), []byte("\x89PNG\r\n\x1a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.dir, "exports"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "exports", "ekspor-uji.zip"), []byte("PK\x03\x04"), 0o600); err != nil {
		t.Fatal(err)
	}

	get := func(url string, headers map[string]string) int {
		status, _, _ := doRaw(t, "GET", base+url, nil, headers)
		return status
	}
	// Tanpa PIN: semua bebas. Avatar bawaan tidak ada di frontend
	// fixture (hanya index.html), jadi yang diuji di sini 404-nya
	// tetap 404, bukan 401.
	for _, url := range []string{uploadURL, "/avatars/custom-uji.png", "/exports/ekspor-uji.zip", "/"} {
		if status := get(url, nil); status != 200 {
			t.Fatalf("tanpa PIN %s = %d, mau 200", url, status)
		}
	}
	if status := get("/avatars/tidak-ada.png", nil); status != 404 {
		t.Fatalf("tanpa PIN berkas tak ada = %d, mau 404", status)
	}

	// Pasang PIN, lalu login.
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	status, header, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("login = %d %s", status, raw)
	}
	auth := sessionHeaders(t, header, raw)
	cookieOnly := map[string]string{"Cookie": auth["Cookie"]}
	ps := auth[pageSessionHeader]

	// Konten pengguna tanpa auth: 401; cookie saja: 401.
	for _, url := range []string{uploadURL, "/avatars/custom-uji.png", "/exports/ekspor-uji.zip"} {
		if status := get(url, nil); status != 401 {
			t.Fatalf("dengan PIN tanpa auth %s = %d, mau 401", url, status)
		}
		if status := get(url, cookieOnly); status != 401 {
			t.Fatalf("dengan PIN cookie saja %s = %d, mau 401", url, status)
		}
		// Cookie + ?ps= (jalur <img>): terbuka.
		if status := get(url+"?ps="+ps, cookieOnly); status != 200 {
			t.Fatalf("dengan PIN cookie+ps %s = %d, mau 200", url, status)
		}
		// Cookie + header X-Page-Session: terbuka.
		if status := get(url, auth); status != 200 {
			t.Fatalf("dengan PIN cookie+header %s = %d, mau 200", url, status)
		}
	}
	// SPA tetap publik sesudah PIN dipasang; berkas tak ada tetap 404.
	for _, url := range []string{"/"} {
		if status := get(url, nil); status != 200 {
			t.Fatalf("dengan PIN %s = %d, mau tetap 200", url, status)
		}
	}
	if status := get("/avatars/tidak-ada.png", nil); status != 404 {
		t.Fatalf("dengan PIN berkas tak ada = %d, mau 404", status)
	}
}

// TestStaticEmbeddedAvatarStaysPublic: avatar bawaan yang berasal dari
// aset tertanam frontend tetap publik sesudah PIN dipasang — yang
// dilindungi hanya berkas di direktori data.
func TestStaticEmbeddedAvatarStaysPublic(t *testing.T) {
	dir := t.TempDir()
	app, err := New(Options{DataDir: dir, Frontend: fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html>Musehood")},
		"avatars/group.svg": {Data: []byte("<svg></svg>")},
	}, TrustedHosts: "muse.test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	base := server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	if status, _, _ := doRaw(t, "GET", base+"/avatars/group.svg", nil, nil); status != 200 {
		t.Fatalf("avatar bawaan dengan PIN = %d, mau tetap 200", status)
	}
}
