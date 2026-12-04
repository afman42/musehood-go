package musehood

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestStaleCDPDirs(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	entries := []cdpDirEntry{
		{name: "musehood-cdp-111", modTime: now.Add(-3 * time.Hour)},
		{name: "musehood-cdp-222", modTime: now.Add(-30 * time.Minute)},
		{name: "musehood-cdp-333", modTime: now.Add(-5 * time.Hour)},
		{name: "lainnya-444", modTime: now.Add(-9 * time.Hour)},
		{name: "musehood-cdp-555", modTime: now.Add(-4 * time.Hour)},
	}
	got := staleCDPDirs(entries, now, 2*time.Hour, "musehood-cdp-555")
	want := map[string]bool{"musehood-cdp-111": true, "musehood-cdp-333": true}
	if len(got) != len(want) {
		t.Fatalf("staleCDPDirs = %v, mau %v", got, want)
	}
	for _, name := range got {
		if !want[name] {
			t.Fatalf("staleCDPDirs memuat %q yang tidak basi/dikecualikan: %v", name, got)
		}
	}
}

func TestCleanupStaleCDPDirs(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	mk := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "isi.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		old := now.Add(-age)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		return path
	}
	stale := mk("musehood-cdp-111", 3*time.Hour)
	fresh := mk("musehood-cdp-222", 10*time.Minute)
	other := mk("folder-lain", 9*time.Hour)
	keep := mk("musehood-cdp-333", 8*time.Hour)

	removed := cleanupStaleCDPDirs(dir, now, 2*time.Hour, keep)
	if removed != 1 {
		t.Fatalf("cleanupStaleCDPDirs menghapus %d, mau 1", removed)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("direktori basi harus terhapus: %v", err)
	}
	for _, path := range []string{fresh, other, keep} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("direktori %s tidak boleh terhapus: %v", path, err)
		}
	}
}

// TestActiveTarget memakai server CDP palsu lokal untuk /json/list:
// tab aktif yang cocok dikembalikan, tab hilang jatuh ke tab pertama,
// dan daftar kosong menghasilkan error jelas.
func TestActiveTarget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":"tab-1","type":"page","title":"Satu","url":"https://example.com/1","webSocketDebuggerUrl":"ws://127.0.0.1/devtools/page/tab-1"},
			{"id":"tab-2","type":"page","title":"Dua","url":"https://example.com/2","webSocketDebuggerUrl":"ws://127.0.0.1/devtools/page/tab-2"},
			{"id":"bg-1","type":"background_page","title":"BG","url":"","webSocketDebuggerUrl":"ws://127.0.0.1/devtools/page/bg-1"}
		]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	b := &cdpBrowser{port: port, activeTab: "tab-2"}
	got, err := b.activeTarget()
	if err != nil || got.ID != "tab-2" {
		t.Fatalf("activeTarget tab-2 = %+v, %v", got, err)
	}
	b.activeTab = "tab-hilang"
	got, err = b.activeTarget()
	if err != nil || got.ID != "tab-1" || b.activeTab != "tab-1" {
		t.Fatalf("activeTarget fallback = %+v activeTab=%q, %v", got, b.activeTab, err)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer empty.Close()
	u2, _ := url.Parse(empty.URL)
	port2, _ := strconv.Atoi(u2.Port())
	b2 := &cdpBrowser{port: port2}
	if _, err := b2.activeTarget(); err == nil {
		t.Fatal("activeTarget tanpa tab harus error")
	}
}
