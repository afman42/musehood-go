package musehood

// Tes penyelarasan tool koding dengan kode referensi OpenCode
// (anomalyco/opencode) dan oh-my-pi (can1357/oh-my-pi), 30 Nov 2026:
// selektor baris inline di path read, batas 2000 baris, baca
// direktori, edit mempertahankan CRLF + petunjuk baris terdekat,
// grep skip/case/batas baris, glob hidden + catatan pemotongan,
// shell timeout/workdir, patch amplop "*** Begin Patch", dan
// deskripsi skema native.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInlineLineSelectorConversion(t *testing.T) {
	cases := []struct {
		name, arg, wantName, wantArg string
	}{
		{"read", `{"path":"main.py:5-8"}`, "read_file", "main.py\n5\n8"},
		{"read", `{"path":"main.py:7"}`, "read_file", "main.py\n7\n7"},
		{"read", `{"path":"main.py:-3"}`, "read_file", "main.py\n-3\n-1"},
		{"read", `{"path":"main.py:5+2"}`, "read_file", "main.py\n5\n6"},
		{"read", `{"path":"main.py:5-"}`, "read_file", "main.py\n5\n-1"},
		{"read", `{"path":"main.py:5-8:raw"}`, "read_file", "main.py\n5\n8"},
		{"read", `{"path":"main.py:5-8","offset":2,"limit":3}`, "read_file", "main.py\n2\n4"},
		{"read_file_lines", `{"path":"main.py:5-8"}`, "read_file_lines", "main.py\n5\n8"},
		{"read_file_lines", `{"path":"main.py:-2"}`, "read_file_lines", "main.py\n-2\n-1"},
		{"read", `{"path":"src/main.py"}`, "read_file", "src/main.py"},
		{"grep", `{"pattern":"TARGET","case":false,"skip":3}`, "search_code", "TARGET\ncaseSensitive:false\nskip:3"},
		{"glob", `{"path":"**/*.txt","hidden":true}`, "find_files", "**/*.txt\nhidden:true"},
		{"bash", `{"command":"ls -la","timeout":30,"workdir":"sub"}`, "run_shell", "timeout:30\nworkdir:sub\nls -la"},
		{"patch", `{"input":"*** Begin Patch\n*** End Patch"}`, "apply_patch", "*** Begin Patch\n*** End Patch"},
	}
	for _, c := range cases {
		name, arg, errMsg := normalizeToolCall(c.name, c.arg)
		if errMsg != "" {
			t.Errorf("%s %s: error tak terduga %q", c.name, c.arg, errMsg)
			continue
		}
		if name != c.wantName || arg != c.wantArg {
			t.Errorf("%s %s: dapat (%q, %q), mau (%q, %q)", c.name, c.arg, name, arg, c.wantName, c.wantArg)
		}
	}
	if _, _, _, ok := splitInlineLineSelector("plain.py"); ok {
		t.Error("path tanpa selektor tidak boleh terdeteksi")
	}
	if _, _, _, ok := splitInlineLineSelector("a:b"); ok {
		t.Error("sufiks non-angka tidak boleh terdeteksi sebagai selektor")
	}
}

func TestReadCap2000TailAndDirectory(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()

	var b strings.Builder
	for i := 1; i <= 2100; i++ {
		fmt.Fprintf(&b, "baris %d\n", i)
	}
	content := strings.TrimSuffix(b.String(), "\n")
	// Tulis langsung ke disk proyek (isi > batas argumen tool tidak masalah di sini).
	dir, err := f.app.ensureProject("uji-cap")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "besar.txt"), []byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "src", "a.py"), []byte("x=1\n")); err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "src", "b.py"), []byte("y=2\n")); err != nil {
		t.Fatal(err)
	}

	out := ompRun(t, f, ctx, "read", `{"project":"uji-cap","path":"besar.txt"}`)
	if !strings.Contains(out, "baris 1-2000 dari 2100") {
		t.Fatalf("read bawaan harus dibatasi 2000 baris: %.120q", out)
	}
	out = ompRun(t, f, ctx, "read", `{"project":"uji-cap","path":"besar.txt:-3"}`)
	if !strings.Contains(out, "baris 2098-2100 dari 2100") || !strings.Contains(out, "2098: baris 2098") {
		t.Fatalf("selektor ekor :-3 salah: %.200q", out)
	}
	out = ompRun(t, f, ctx, "read", `{"project":"uji-cap","path":"src"}`)
	if !strings.Contains(out, "Direktori src") || !strings.Contains(out, "a.py") || !strings.Contains(out, "b.py") {
		t.Fatalf("baca direktori harus mendaftar entri: %q", out)
	}
	out = ompRun(t, f, ctx, "read_file_lines", "project:uji-cap\nbesar.txt\n2099\n2100")
	if !strings.Contains(out, "2099: baris 2099") || !strings.Contains(out, "2100: baris 2100") {
		t.Fatalf("read_file_lines rentang akhir salah: %.200q", out)
	}
}

func TestEditCRLFPreservedAndHints(t *testing.T) {
	updated, count, errMsg := applyTextEdit("a\r\nb\r\nc\r\n", "b", "B", false)
	if errMsg != "" || count != 1 || updated != "a\r\nB\r\nc\r\n" {
		t.Fatalf("edit CRLF persis: %q %d %q", updated, count, errMsg)
	}
	// Fuzzy pada file CRLF: hasil tetap CRLF semua.
	updated, _, errMsg = applyTextEdit("x = 1  \r\ny = 2\r\n", "x = 1\ny = 2", "x = 10\ny = 2", false)
	if errMsg != "" {
		t.Fatalf("edit CRLF fuzzy gagal: %q", errMsg)
	}
	if strings.Contains(strings.ReplaceAll(updated, "\r\n", ""), "\n") {
		t.Fatalf("hasil edit CRLF mengandung LF telanjang: %q", updated)
	}
	if !strings.Contains(updated, "x = 10\r\n") {
		t.Fatalf("hasil edit CRLF salah: %q", updated)
	}
	// Petunjuk baris terdekat.
	_, _, errMsg = applyTextEdit("def hitung(a):\n    return a + 1\n", "def hitung(b):", "x", false)
	if !strings.Contains(errMsg, "Baris terdekat") || !strings.Contains(errMsg, "1: def hitung(a):") {
		t.Fatalf("petunjuk baris terdekat hilang: %q", errMsg)
	}
	if !strings.Contains(errMsg, "read_file") {
		t.Fatalf("error tidak ditemukan harus tetap menyuruh read_file: %q", errMsg)
	}
	// Petunjuk sudah diterapkan.
	_, _, errMsg = applyTextEdit("print('baru')\n", "print('lama')", "print('baru')", false)
	if !strings.Contains(errMsg, "sudah ada di file") {
		t.Fatalf("petunjuk sudah-diterapkan hilang: %q", errMsg)
	}
}

func TestSearchSkipCaseLineCapAndTruncationNote(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	dir, err := f.app.ensureProject("uji-grep")
	if err != nil {
		t.Fatal(err)
	}
	longLine := strings.Repeat("x", 2500) + " target"
	content := "target satu\ntarget dua\ntarget tiga\n" + longLine + "\n"
	if err := writeProjectFile(filepath.Join(dir, "cari.txt"), []byte(content)); err != nil {
		t.Fatal(err)
	}

	out := ompRun(t, f, ctx, "grep", `{"project":"uji-grep","pattern":"target","limit":2}`)
	if !strings.Contains(out, "2 hasil") || !strings.Contains(out, "Hasil dipotong") {
		t.Fatalf("grep limit+catatan potong salah: %.200q", out)
	}
	out = ompRun(t, f, ctx, "grep", `{"project":"uji-grep","pattern":"target","skip":2,"limit":10}`)
	if !strings.Contains(out, "> cari.txt:3: target tiga") || strings.Contains(out, "> cari.txt:1:") || strings.Contains(out, "> cari.txt:2:") {
		t.Fatalf("grep skip salah: %.300q", out)
	}
	out = ompRun(t, f, ctx, "grep", `{"project":"uji-grep","pattern":"TARGET","case":false}`)
	if !strings.Contains(out, "target satu") {
		t.Fatalf("grep alias case:false harus tidak peka huruf: %.200q", out)
	}
	out = ompRun(t, f, ctx, "grep", `{"project":"uji-grep","pattern":"target","limit":10}`)
	if strings.Contains(out, strings.Repeat("x", 2400)) {
		t.Fatal("pratinjau baris grep harus dibatasi 2000 karakter")
	}
}

func TestFindFilesHiddenTruncationAndGlobInPath(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	dir, err := f.app.ensureProject("uji-glob")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"biasa.txt", ".rahasia.txt", ".config/app.txt", "satu.txt", "dua.txt", "tiga.txt"} {
		if err := writeProjectFile(filepath.Join(dir, rel), []byte("isi\n")); err != nil {
			t.Fatal(err)
		}
	}

	out := ompRun(t, f, ctx, "glob", `{"project":"uji-glob","pattern":"**/*.txt"}`)
	if !strings.Contains(out, "biasa.txt") || strings.Contains(out, "rahasia") || strings.Contains(out, "app.txt") {
		t.Fatalf("glob bawaan harus melewati file tersembunyi: %q", out)
	}
	out = ompRun(t, f, ctx, "glob", `{"project":"uji-glob","pattern":"**/*.txt","hidden":true}`)
	if !strings.Contains(out, ".rahasia.txt") || !strings.Contains(out, ".config/app.txt") {
		t.Fatalf("glob hidden:true harus menyertakan file tersembunyi: %q", out)
	}
	out = ompRun(t, f, ctx, "glob", `{"project":"uji-glob","pattern":"*.txt","limit":2}`)
	if !strings.Contains(out, "Hasil dipotong: menampilkan 2 dari 4") {
		t.Fatalf("glob catatan pemotongan salah: %q", out)
	}
	// Gaya oh-my-pi: glob ditulis di path.
	out = ompRun(t, f, ctx, "glob", `{"project":"uji-glob","path":"*.txt"}`)
	if !strings.Contains(out, "biasa.txt") {
		t.Fatalf("glob-di-path harus bekerja: %q", out)
	}
}

func TestShellDirectivesTimeoutWorkdir(t *testing.T) {
	command, timeoutSec, workdir := parseShellDirectives("project:demo\ntimeout:30\nworkdir:sub/dir\necho halo\npwd")
	if command != "echo halo\npwd" || timeoutSec != 30 || workdir != "sub/dir" {
		t.Fatalf("parseShellDirectives = (%q, %d, %q)", command, timeoutSec, workdir)
	}
	command, timeoutSec, workdir = parseShellDirectives("echo biasa")
	if command != "echo biasa" || timeoutSec != 120 || workdir != "" {
		t.Fatalf("parseShellDirectives bawaan = (%q, %d, %q)", command, timeoutSec, workdir)
	}
	if clampShellTimeout(0) != 120*time.Second || clampShellTimeout(9999) != 600*time.Second || clampShellTimeout(5) != 5*time.Second {
		t.Fatal("clampShellTimeout salah")
	}
	if _, err := cleanShellWorkdir("../keluar"); err == nil {
		t.Fatal("workdir ../ harus ditolak")
	}
	if _, err := cleanShellWorkdir("/absolut"); err == nil {
		t.Fatal("workdir absolut harus ditolak")
	}
	if got, err := cleanShellWorkdir("a/./b"); err != nil || got != filepath.Join("a", "b") {
		t.Fatalf("cleanShellWorkdir a/./b = (%q, %v)", got, err)
	}

	f := setup(t, nil)
	ctx := context.Background()
	out := f.app.executeCodeStdinOpts(ctx, "sh", "sh", "pwd\n", "", 10*time.Second, "sub-uji")
	if !strings.Contains(out, "sub-uji") {
		t.Fatalf("workdir shell tidak dipakai: %q", out)
	}
	out = f.app.executeCodeStdinOpts(ctx, "sh", "sh", "sleep 3\n", "", 1*time.Second, "")
	if !strings.Contains(out, "error") {
		t.Fatalf("timeout shell harus menghentikan perintah: %q", out)
	}

	// End-to-end lewat run_shell dengan persetujuan pemilik.
	done := make(chan string, 1)
	go func() {
		done <- ompRun(t, f, ctx, "bash", `{"command":"echo halo-shell","timeout":10,"workdir":"sub-uji"}`)
	}()
	ompApproveNext(t, f, "shell")
	select {
	case out := <-done:
		if !strings.Contains(out, "halo-shell") {
			t.Fatalf("run_shell JSON timeout/workdir = %q", out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("run_shell tidak selesai")
	}
}

func TestEnvelopePatch(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	dir, err := f.app.ensureProject("uji-patch")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "lama.py"), []byte("print('halo')\nprint('dunia')\n")); err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "hapus.txt"), []byte("buang\n")); err != nil {
		t.Fatal(err)
	}

	patch := "*** Begin Patch\n" +
		"*** Add File: baru.py\n" +
		"+print('baru')\n" +
		"*** Update File: lama.py\n" +
		"@@\n" +
		"-print('halo')\n" +
		"+print('halo dunia')\n" +
		" print('dunia')\n" +
		"*** Delete File: hapus.txt\n" +
		"*** End Patch"
	out := ompRun(t, f, ctx, "patch", `{"project":"uji-patch","patchText":`+jsonString(patch)+`}`)
	if !strings.Contains(out, "Patch diterapkan") || !strings.Contains(out, "tambah baru.py") {
		t.Fatalf("patch amplop = %q", out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "lama.py"))
	if err != nil || string(raw) != "print('halo dunia')\nprint('dunia')\n" {
		t.Fatalf("lama.py sesudah patch = %q (%v)", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hapus.txt")); !os.IsNotExist(err) {
		t.Fatal("hapus.txt harus terhapus")
	}
	raw, err = os.ReadFile(filepath.Join(dir, "baru.py"))
	if err != nil || string(raw) != "print('baru')" {
		t.Fatalf("baru.py = %q (%v)", raw, err)
	}

	// Move to: ganti nama sambil mengubah.
	patch = "*** Begin Patch\n*** Update File: baru.py\n*** Move to: pindah.py\n@@\n-print('baru')\n+print('pindah')\n*** End Patch"
	out = ompRun(t, f, ctx, "apply_patch", "project:uji-patch\n"+patch)
	if !strings.Contains(out, "Patch diterapkan") {
		t.Fatalf("patch move = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "baru.py")); !os.IsNotExist(err) {
		t.Fatal("baru.py harus pindah")
	}
	raw, err = os.ReadFile(filepath.Join(dir, "pindah.py"))
	if err != nil || string(raw) != "print('pindah')" {
		t.Fatalf("pindah.py = %q (%v)", raw, err)
	}

	// Kegagalan atomik: konteks tidak cocok → tidak ada file berubah.
	before, _ := os.ReadFile(filepath.Join(dir, "lama.py"))
	patch = "*** Begin Patch\n*** Update File: lama.py\n@@\n-tidak ada baris ini\n+pengganti\n*** Add File: jangan.py\n+x\n*** End Patch"
	out = ompRun(t, f, ctx, "apply_patch", "project:uji-patch\n"+patch)
	if !strings.Contains(out, "Tidak ada file yang berubah") {
		t.Fatalf("patch gagal harus atomik: %q", out)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "lama.py"))
	if string(before) != string(after) {
		t.Fatal("file berubah walau patch gagal")
	}
	if _, err := os.Stat(filepath.Join(dir, "jangan.py")); !os.IsNotExist(err) {
		t.Fatal("jangan.py tidak boleh dibuat saat patch gagal")
	}

	// Urai gagal: tanpa End Patch.
	out = ompRun(t, f, ctx, "apply_patch", "project:uji-patch\n*** Begin Patch\n*** Add File: x.py\n+x")
	if !strings.Contains(out, "gagal mengurai patch") {
		t.Fatalf("patch tanpa End Patch harus gagal urai: %q", out)
	}

	// Tingkatan pencocokan: spasi akhir baris diabaikan.
	updated, err := applyEnvelopeHunks("satu   \ndua\n", [][]string{{"-satu", "+SATU", " dua"}})
	if err != nil || updated != "SATU\ndua\n" {
		t.Fatalf("applyEnvelopeHunks fuzzy spasi = %q (%v)", updated, err)
	}
}

func TestSchemaDescriptionsAligned(t *testing.T) {
	defs := nativeToolDefinitions(toolInstructions + codeToolInstruction)
	byName := map[string]map[string]any{}
	for _, d := range defs {
		fn, _ := d["function"].(map[string]any)
		byName[fn["name"].(string)] = fn
	}
	desc := func(tool, field string) string {
		t.Helper()
		fn, ok := byName[tool]
		if !ok {
			t.Fatalf("tool %s tidak ada di definisi native", tool)
		}
		props, _ := fn["parameters"].(map[string]any)["properties"].(map[string]any)
		prop, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("skema %s kehilangan field %q", tool, field)
		}
		s, _ := prop["description"].(string)
		return s
	}
	if got := desc("edit_file", "oldString"); !strings.Contains(got, "Exact text to find and replace") {
		t.Fatalf("deskripsi oldString = %q", got)
	}
	if got := desc("edit_file", "replaceAll"); !strings.Contains(got, "must match exactly once") {
		t.Fatalf("deskripsi replaceAll = %q", got)
	}
	if got := desc("read_file", "limit"); !strings.Contains(got, "capped at 2000") {
		t.Fatalf("deskripsi limit read = %q", got)
	}
	if got := desc("write_file", "content"); !strings.Contains(got, "Content to write to the file") {
		t.Fatalf("deskripsi content = %q", got)
	}
	_ = desc("search_code", "skip")
	_ = desc("find_files", "hidden")
	if got := desc("run_shell", "timeout"); !strings.Contains(got, "120") {
		t.Fatalf("deskripsi timeout shell = %q", got)
	}
	if got := desc("apply_patch", "patchText"); !strings.Contains(got, "*** Begin Patch") {
		t.Fatalf("deskripsi patchText = %q", got)
	}
	// Instruksi teks menyebut alias gaya referensi.
	if !strings.Contains(toolInstructions, "bash/shell (=run_shell)") {
		t.Fatal("instruksi tool harus menyebut alias gaya OpenCode/oh-my-pi")
	}
}

// jsonString mengutip s sebagai string JSON untuk argumen tool uji.
func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
