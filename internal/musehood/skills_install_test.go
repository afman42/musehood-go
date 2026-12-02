package musehood

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func serveSkillArchive(t *testing.T, name string, data []byte) string {
	t.Helper()
	old := skillFetchArchive
	skillFetchArchive = func(ctx context.Context, rawURL string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	}
	t.Cleanup(func() { skillFetchArchive = old })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	return server.URL + "/" + name
}

func makeSkillZip(t *testing.T, files map[string]string, symlink string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if symlink != "" {
		header := &zip.FileHeader{Name: symlink, Method: zip.Deflate}
		header.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("/etc/passwd")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeSkillTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const skillZipBody = "---\nname: skill-zip\ndescription: Dari arsip zip\n---\nIsi skill zip untuk tes."
const skillTarBody = "---\nname: skill-tar\ndescription: Dari arsip tar\n---\nIsi skill tar untuk tes."

// TestInstallSkillFromZip: arsip zip dengan subfolder terpasang, file
// pendamping ikut tersalin, skill muncul di katalog, dan tool skill
// bisa memuat badannya.
func TestInstallSkillFromZip(t *testing.T) {
	archive := makeSkillZip(t, map[string]string{
		"paket-zip/SKILL.md":               skillZipBody,
		"paket-zip/references/catatan.txt": "catatan pendamping",
		"lainnya.txt":                      "di luar folder skill",
	}, "")
	url := serveSkillArchive(t, "skill.zip", archive)
	f := setup(t, nil)
	out := f.api("POST", "/api/skills/install", object{"url": url}, 200)
	if out["name"] != "skill-zip" {
		t.Fatalf("nama skill = %v", out)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "skills", "skill-zip", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	note, err := os.ReadFile(filepath.Join(f.dir, "skills", "skill-zip", "references", "catatan.txt"))
	if err != nil || string(note) != "catatan pendamping" {
		t.Fatalf("file pendamping tidak tersalin: %v %q", err, note)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "skills", "skill-zip", "lainnya.txt")); !os.IsNotExist(err) {
		t.Fatal("file di luar folder skill ikut tersalin")
	}
	skills := f.api("GET", "/api/skills", nil, 200)
	found := false
	for _, item := range skills["skills"].([]any) {
		if skill, _ := item.(map[string]any); skill["name"] == "skill-zip" {
			found = true
		}
	}
	if !found {
		t.Fatalf("skill zip tidak muncul di katalog: %v", skills)
	}
	if loaded := f.app.toolSkillLoad("skill-zip"); !strings.Contains(loaded, "Isi skill zip untuk tes.") {
		t.Fatalf("tool skill tidak memuat badan skill zip: %q", loaded)
	}
}

// TestInstallSkillFromTarGz: SKILL.md di root arsip tar.gz terpasang.
func TestInstallSkillFromTarGz(t *testing.T) {
	archive := makeSkillTarGz(t, map[string]string{"SKILL.md": skillTarBody})
	url := serveSkillArchive(t, "skill.tar.gz", archive)
	f := setup(t, nil)
	out := f.api("POST", "/api/skills/install", object{"url": url}, 200)
	if out["name"] != "skill-tar" {
		t.Fatalf("nama skill = %v", out)
	}
	if loaded := f.app.toolSkillLoad("skill-tar"); !strings.Contains(loaded, "Isi skill tar untuk tes.") {
		t.Fatalf("tool skill tidak memuat badan skill tar: %q", loaded)
	}
}

// TestInstallSkillArchiveTraversalRejected: entri ../ ditolak dan tidak
// ada file yang tertulis di luar folder skill.
func TestInstallSkillArchiveTraversalRejected(t *testing.T) {
	archive := makeSkillZip(t, map[string]string{
		"SKILL.md":         skillZipBody,
		"../jahat/evil.md": "jahat",
	}, "")
	url := serveSkillArchive(t, "skill.zip", archive)
	f := setup(t, nil)
	f.api("POST", "/api/skills/install", object{"url": url}, 400)
	if _, err := os.Stat(filepath.Join(f.dir, "jahat", "evil.md")); !os.IsNotExist(err) {
		t.Fatal("path traversal menulis file di luar folder skill")
	}
	if _, err := os.Stat(filepath.Join(f.dir, "skills", "skill-zip", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatal("skill traversal tetap terpasang")
	}
}

// TestInstallSkillArchiveSymlinkRejected: tautan simbolik di arsip ditolak.
func TestInstallSkillArchiveSymlinkRejected(t *testing.T) {
	archive := makeSkillZip(t, map[string]string{"SKILL.md": skillZipBody}, "tautan")
	url := serveSkillArchive(t, "skill.zip", archive)
	f := setup(t, nil)
	f.api("POST", "/api/skills/install", object{"url": url}, 400)
}

// TestInstallSkillArchiveInvalidRejected: arsip rusak dan arsip tanpa
// SKILL.md ditolak.
func TestInstallSkillArchiveInvalidRejected(t *testing.T) {
	f := setup(t, nil)
	url := serveSkillArchive(t, "skill.zip", []byte("ini bukan zip"))
	f.api("POST", "/api/skills/install", object{"url": url}, 400)
	url = serveSkillArchive(t, "skill.zip", makeSkillZip(t, map[string]string{"README.md": "tanpa skill"}, ""))
	f.api("POST", "/api/skills/install", object{"url": url}, 400)
}

// TestInstallSkillArchiveBombRejected: arsip kecil yang mengembang
// besar saat diekstrak (zip bomb) ditolak oleh batas total hasil
// dekompresi, bukan hanya batas per file.
func TestInstallSkillArchiveBombRejected(t *testing.T) {
	files := map[string]string{"SKILL.md": skillZipBody}
	chunk := strings.Repeat("0", 1<<20) // 1 MB per file, terkompresi kecil
	for i := 0; i < 6; i++ {
		files["data"+string(rune('a'+i))+".txt"] = chunk
	}
	archive := makeSkillZip(t, files, "")
	if _, _, _, err := extractSkillArchive(archive, true); err == nil {
		t.Fatal("arsip bom (total >5 MB hasil ekstrak) harus ditolak")
	}
}

// TestSkillGitCloneSSRFRejected: clone repo skill ke alamat privat
// ditolak penjaga SSRF sebelum git dijalankan, sama seperti jalur
// unduh SKILL.md dan arsip.
func TestSkillGitCloneSSRFRejected(t *testing.T) {
	err := skillGitClone(context.Background(), "https://127.0.0.1/repo.git", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "SSRF") {
		t.Fatalf("clone ke alamat privat harus ditolak SSRF, dapat: %v", err)
	}
}
