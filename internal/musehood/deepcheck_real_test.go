package musehood

// Cek mendalam 30 Nov 2026: jalankan SEMUA tool bawaan dengan input nyata
// lewat jalur produksi runTool, TANPA mock jaringan (proxy env dipakai
// transport bawaan). Hasil tiap tool dicatat ke log; tes hanya gagal bila
// ada panic atau hasil kosong. Klasifikasi (bekerja/batas eksternal)
// dilakukan dari log oleh pemeriksa.

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeepCheckRealTools(t *testing.T) {
	if os.Getenv("DEEPCHECK") == "" {
		t.Skip("hanya jalan dengan DEEPCHECK=1")
	}
	f := setup(t, nil)
	oldApproval := approvalTimeout
	approvalTimeout = 200 * time.Millisecond
	defer func() { approvalTimeout = oldApproval }()

	ctx := context.WithValue(context.Background(), toolRunInfoKey{}, toolRunInfo{RoomID: defaultRoomID})
	model := "plain"
	s := seat{Code: "M01", Name: "Plamo", Model: &model}
	f.app.mu.Lock()
	var visualSeat seat
	for _, st := range f.app.data.Seats {
		if st.Code == "M03" {
			visualSeat = st
		}
	}
	f.app.data.Messages = append(f.app.data.Messages, &message{ID: uuid(), CreatedAt: now(), AuthorType: "owner", Text: "pesan awal deepcheck", Status: "completed", RoomID: defaultRoomID, BranchID: "main"})
	f.app.mu.Unlock()

	run := func(name, arg string) string {
		f.app.mu.Lock()
		cfg := f.app.data.Settings
		f.app.mu.Unlock()
		useSeat := s
		if name == "generate_image" || name == "image_caption" {
			useSeat = visualSeat
		}
		if name == "debug_launch" {
			// debug_launch kini wajib persetujuan pemilik.
			done := make(chan string, 1)
			go func() {
				out, _ := f.app.runTool(ctx, cfg, useSeat, name, arg, true)
				done <- out
			}()
			ompApproveNext(t, f, "")
			return <-done
		}
		out, _ := f.app.runTool(ctx, cfg, useSeat, name, arg, true)
		return out
	}

	// Persiapan berkas nyata di sandbox.
	run("write_file", "catatan.txt\nisi catatan deepcheck")
	run("write_file", "data.csv\nnama,umur\nBudi,30\nSari,25")
	run("create_project", "dc-proyek\ngo")
	run("create_project", "dc-debug\ngo")
	run("write_file", "project:dc-proyek\nextra.go\npackage main\n\nfunc Tambah(a, b int) int { return a + b }")
	sandbox := f.app.sandboxDir()
	_ = os.MkdirAll(sandbox, 0700)
	pngRaw, _ := base64.StdEncoding.DecodeString(pixel)
	_ = os.WriteFile(filepath.Join(sandbox, "gambar.png"), pngRaw, 0600)

	cases := []struct{ name, arg string }{
		{"allowlist_shell", "project:dc-proyek\npwd"},
		{"append_file", "catatan.txt\ntambahan deepcheck"},
		{"apply_patch", "project:dc-proyek\n--- a/main.go\n+++ b/main.go\n@@ -3,5 +3,5 @@\n import \"fmt\"\n \n func main() {\n-\tfmt.Println(\"Halo dari dc-proyek\")\n+\tfmt.Println(\"Halo DC\")\n }"},
		{"ask_question", "Pilih warna?\nMerah\nBiru"},
		{"ast_edit", "project:dc-proyek\nfunc main() { $$$ }\nfunc main() { println(\"y\") }\ngo"},
		{"ast_grep", "project:dc-proyek\nfunc $NAME() { $$$ }\ngo"},
		{"browser_capture", "https://example.com"},
		{"browser_click", "https://example.com\nh1"},
		{"browser_links", "https://example.com"},
		{"browser_open", "https://example.com"},
		{"browser_screenshot", "https://example.com"},
		{"browser_snapshot", "https://example.com"},
		{"browser_tabs", "list"},
		{"browser_type", "https://example.com\ninput\nteks dc"},
		{"check_subagent", "id-tidak-ada"},
		{"checkpoint", "titik deepcheck"},
		{"complexity_report", "project:dc-proyek"},
		{"convert_image", "gambar.png\njpg"},
		{"copy_file", "project:dc-proyek\nmain.go\nsalinan.txt"},
		{"create_project", "dc-proyek2\ngo"},
		{"csv_json", "data.csv\ncsv2json"},
		{"currency_convert", "100 USD IDR"},
		{"current_time", ""},
		{"debug_launch", "project:dc-debug\n."},
		{"debug_breakpoint", "project:dc-debug\nmain.go\n6"},
		{"debug_inspect", ""},
		{"debug_step", "continue"},
		{"debug_stop", ""},
		{"delete_file", "salinan-sandbox.txt"},
		{"dependency_graph", "project:dc-proyek"},
		{"download_file", "https://example.com/\nunduhan.html"},
		{"edit_file", "catatan.txt\n<<<OLD>>>\nisi catatan deepcheck\n<<<NEW>>>\nisi diganti dc"},
		{"edit_many", "project:dc-proyek\nfile:main.go\n<<<OLD>>>\npackage main\n<<<NEW>>>\npackage main // dc"},
		{"env_file", "project:dc-proyek\nlist"},
		{"eval", "python\nx = 40 + 2\nprint(x)"},
		{"execute", "console.log(\"halo execute dc\")"},
		{"export_project", "project:dc-proyek"},
		{"fetch_url", "https://example.com"},
		{"file_hash", "catatan.txt"},
		{"find_files", "project:dc-proyek\n**/*.go"},
		{"find_references", "project:dc-proyek\nmain"},
		{"format_code", "project:dc-proyek"},
		{"generate_image", "Peran: Visual. kucing lucu"},
		{"generate_tests", "project:dc-proyek\nextra.go"},
		{"git", "status --short"},
		{"git_branch", "project:dc-proyek\nlist"},
		{"git_commit", "project:dc-proyek\npesan commit dc"},
		{"git_stash", "project:dc-proyek\nlist"},
		{"github_actions", "runs afman42/musehood-go"},
		{"github_push", "project:dc-proyek"},
		{"github_read", "repo afman42/musehood-go"},
		{"github_search", "repos\nmusehood"},
		{"http_post", "https://example.com/api\n{\"halo\":\"dc\"}"},
		{"hub_delegate", "M02\ntugas deepcheck delegasi"},
		{"hub_delegation", ""},
		{"hub_inbox", ""},
		{"hub_message", "M02\nHalo dari deepcheck"},
		{"hub_processes", ""},
		{"hub_stop", "browser"},
		{"image_caption", "gambar.png\nApa isi gambar ini?"},
		{"image_info", "gambar.png"},
		{"import_project", "tidak-ada.zip"},
		{"learn", "Pelajaran deepcheck\nIsi pelajaran deepcheck."},
		{"list_files", ""},
		{"list_tree", "project:dc-proyek"},
		{"lsp_definition", "project:dc-proyek\nmain.go\n5\n6"},
		{"lsp_diagnostics", "project:dc-proyek\nmain.go"},
		{"lsp_references", "project:dc-proyek\nmain.go\n5\n6"},
		{"lsp_rename", "project:dc-proyek\nmain.go\n5\n6\nUtama"},
		{"manage_skill", "list"},
		{"memory_edit", "delete id-aneh"},
		{"memory_recall", "deepcheck"},
		{"memory_reflect", "deepcheck"},
		{"memory_retain", "fakta deepcheck uji\ntagdc"},
		{"memory_save", "fakta penting deepcheck"},
		{"mkdir", "project:dc-proyek\nfolder-dc"},
		{"move_file", "project:dc-proyek\nsalinan.txt\npindahan.txt"},
		{"ocr_image", "gambar.png"},
		{"outline", "project:dc-proyek\nmain.go"},
		{"password_gen", "16"},
		{"pdf_from_markdown", "# Judul DC\n\nIsi dokumen deepcheck."},
		{"pdf_text", "tidak-ada.pdf"},
		{"project_snapshot", "project:dc-proyek\nlist"},
		{"qr_code", "https://example.com"},
		{"read_file", "catatan.txt"},
		{"read_file_lines", "project:dc-proyek\nmain.go\n1\n3"},
		{"resize_image", "gambar.png\n8"},
		{"rewind", "titik deepcheck"},
		{"rss_feed", "https://example.com/feed.xml"},
		{"run_build", "project:dc-proyek"},
		{"run_code", "python\nprint('halo sandbox dc')"},
		{"run_lint", "project:dc-proyek"},
		{"run_server", "project:dc-proyek\nstatus"},
		{"run_shell", "echo halo dc"},
		{"run_tests", "project:dc-proyek"},
		{"screenshot_url", "https://example.com"},
		{"search_code", "project:dc-proyek\npackage"},
		{"security_scan", "project:dc-proyek"},
		{"spawn_subagent", "seat:M01\nHalo subagent deepcheck"},
		{"summarize_url", "https://example.com"},
		{"text_to_speech", "halo dunia deepcheck"},
		{"todo_add", "tugas deepcheck"},
		{"todo_list", ""},
		{"todo_scan", "project:dc-proyek"},
		{"todo_update", "1\ndone"},
		{"tool_info", "ast_grep"},
		{"translate_text", "id>en\nhalo dunia"},
		{"web_search", "berita hari ini"},
		{"worktree_create", "project:dc-proyek\ncabang-dc"},
		{"worktree_list", "project:dc-proyek"},
		{"worktree_remove", "project:dc-proyek\ntidak-ada"},
		{"write_file", "baru-dc.txt\nisi baru dc"},
		{"youtube_transcript", "https://www.youtube.com/watch?v=abc123XYZ09"},
		{"zip_files", "arsip.zip\ncatatan.txt"},
		{"unzip_file", "arsip.zip"},
	}

	if len(cases) != len(builtinToolNames) {
		t.Fatalf("kasus %d, tool bawaan %d", len(cases), len(builtinToolNames))
	}
	for _, c := range cases {
		if !builtinToolNames[c.name] {
			t.Fatalf("tool %s tidak dikenal", c.name)
		}
		start := time.Now()
		out := run(c.name, c.arg)
		ms := time.Since(start).Milliseconds()
		preview := strings.ReplaceAll(out, "\n", " ")
		if len(preview) > 160 {
			preview = preview[:160]
		}
		status := "OK"
		if out == "" {
			status = "KOSONG"
		} else if strings.HasPrefix(out, "Error") || strings.Contains(out, "Error:") {
			status = "ERROR"
		}
		t.Logf("DC|%s|%s|%dms|%s", c.name, status, ms, preview)
		if out == "" {
			t.Errorf("tool %s: hasil kosong", c.name)
		}
	}
}
