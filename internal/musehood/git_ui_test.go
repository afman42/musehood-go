package musehood

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// gitCommitViaAPI menjalankan POST /api/git/commit di goroutine (handler
// menunggu persetujuan), lalu memutuskan persetujuan yang muncul.
func gitCommitViaAPI(t *testing.T, f fixture, project, message string, approve bool) (int, object) {
	t.Helper()
	type result struct {
		status int
		body   object
	}
	done := make(chan result, 1)
	go func() {
		status, raw := rawRequest(t, f, "POST", "/api/git/commit", mustJSON(object{"project": project, "message": message}), nil)
		var body object
		_ = json.Unmarshal(raw, &body)
		done <- result{status, body}
	}()
	s := f.wait(func(s object) bool { return len(asObjects(s["pendingApprovals"])) == 1 })
	approval := asObjects(s["pendingApprovals"])[0]
	if approval["kind"] != "git" {
		t.Fatalf("jenis persetujuan = %v, mau git", approval["kind"])
	}
	f.api("POST", "/api/approvals/"+approval["id"].(string), object{"approved": approve}, 200)
	got := <-done
	return got.status, got.body
}

func gitFile(t *testing.T, f fixture, project, path string) object {
	t.Helper()
	status := f.api("GET", "/api/git/status?project="+project, nil, 200)
	for _, file := range asObjects(status["files"]) {
		if file["path"] == path {
			return file
		}
	}
	t.Fatalf("file %s tidak ada di status: %v", path, status)
	return nil
}

// TestGitUIFlow: ubah file → status tampil → diff benar → stage →
// commit lewat persetujuan → log tampil. Ini skenario E2E panel Git
// pada lapisan API (UI memakai endpoint yang sama).
func TestGitUIFlow(t *testing.T) {
	f := setup(t, nil)
	dir := filepath.Join(f.dir, "projects", "uji-git")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("halo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Status: file baru belum terlacak.
	file := gitFile(t, f, "uji-git", "a.txt")
	if file["code"] != "??" || file["staged"] != false {
		t.Fatalf("status awal: %v", file)
	}

	// Diff file baru berisi baris tambahannya.
	diff := f.api("GET", "/api/git/diff?project=uji-git&file=a.txt", nil, 200)
	if !strings.Contains(diff["diff"].(string), "+halo") {
		t.Fatalf("diff tidak berisi +halo: %q", diff["diff"])
	}

	// Commit tanpa stage ditolak.
	f.api("POST", "/api/git/commit", object{"project": "uji-git", "message": "awal"}, 400)

	// Stage lalu commit dengan persetujuan.
	f.api("POST", "/api/git/stage", object{"project": "uji-git", "files": []string{"a.txt"}}, 200)
	if file := gitFile(t, f, "uji-git", "a.txt"); file["staged"] != true {
		t.Fatalf("sesudah stage: %v", file)
	}
	status, body := gitCommitViaAPI(t, f, "uji-git", "commit awal", true)
	if status != 200 || body["hash"] == "" {
		t.Fatalf("commit gagal: %d %v", status, body)
	}

	// Log menampilkan commit.
	log := f.api("GET", "/api/git/log?project=uji-git", nil, 200)
	commits := asObjects(log["commits"])
	if len(commits) != 1 || commits[0]["message"] != "commit awal" {
		t.Fatalf("log: %v", commits)
	}

	// Ubah file: status modified, diff menunjukkan perubahan.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("halo dunia\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if file := gitFile(t, f, "uji-git", "a.txt"); file["code"] != " M" {
		t.Fatalf("status sesudah ubah: %v", file)
	}
	diff = f.api("GET", "/api/git/diff?project=uji-git&file=a.txt", nil, 200)
	if !strings.Contains(diff["diff"].(string), "+halo dunia") || !strings.Contains(diff["diff"].(string), "-halo") {
		t.Fatalf("diff perubahan salah: %q", diff["diff"])
	}

	// Commit kedua dengan persetujuan ditolak: tidak ada commit baru.
	f.api("POST", "/api/git/stage", object{"project": "uji-git", "files": []string{"a.txt"}}, 200)
	status, _ = gitCommitViaAPI(t, f, "uji-git", "commit ditolak", false)
	if status != 403 {
		t.Fatalf("commit ditolak status = %d, mau 403", status)
	}
	log = f.api("GET", "/api/git/log?project=uji-git", nil, 200)
	if commits := asObjects(log["commits"]); len(commits) != 1 {
		t.Fatalf("commit ditolak tetap masuk log: %v", commits)
	}
}

// TestGitUIDenyPolicy: kebijakan deny pada git_commit menolak stage dan
// commit dari panel.
func TestGitUIDenyPolicy(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{"toolPolicies": object{"git_commit": "deny"}}}, 200)
	f.api("POST", "/api/git/stage", object{"project": "uji-git", "files": []string{"a.txt"}}, 403)
	f.api("POST", "/api/git/commit", object{"project": "uji-git", "message": "x"}, 403)
}

// TestGitUIInvalidPaths: path file berbahaya dan nama proyek tidak valid
// ditolak; daftar proyek berisi proyek bawaan.
func TestGitUIInvalidPaths(t *testing.T) {
	f := setup(t, nil)
	f.api("GET", "/api/git/diff?project=uji-git&file=../rahasia.txt", nil, 400)
	f.api("GET", "/api/git/diff?project=uji-git&file=/etc/passwd", nil, 400)
	f.api("GET", "/api/git/status?project=..%2Fjahat", nil, 400)
	projects := f.api("GET", "/api/git/projects", nil, 200)
	found := false
	for _, p := range asObjects(projects["projects"]) {
		if p["name"] == "default" {
			found = true
		}
	}
	if !found {
		t.Fatalf("proyek default tidak ada: %v", projects)
	}
}

// TestGitDiffTruncationUTF8: diff panjang berisi rune multibyte
// dipotong pada batas rune, bukan byte, sehingga respons tetap
// UTF-8 valid.
func TestGitDiffTruncationUTF8(t *testing.T) {
	f := setup(t, nil)
	dir := filepath.Join(f.dir, "projects", "uji-diff")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 21.000 rune "é" (2 byte) tanpa commit: diff --no-index terhadap
	// /dev/null memuat seluruh isi file.
	content := strings.Repeat("é", 21000) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "besar.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	out := f.api("GET", "/api/git/diff?project=uji-diff&file=besar.txt", nil, 200)
	diff, _ := out["diff"].(string)
	if diff == "" {
		t.Fatalf("diff kosong: %v", out)
	}
	if !utf8.ValidString(diff) {
		t.Fatal("diff hasil potongan bukan UTF-8 valid")
	}
	if !strings.Contains(diff, "(diff dipotong)") {
		t.Fatalf("diff panjang harus ditandai terpotong: %q", diff[len(diff)-60:])
	}
}
