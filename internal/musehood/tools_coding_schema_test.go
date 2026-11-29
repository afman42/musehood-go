package musehood

// Tes pola tool koding OpenCode/oh-my-pi (30 Nov 2026): skema JSON
// terstruktur untuk jalur native, normalisasi argumen JSON/alias nama
// tool, pesan error yang mengarahkan, file tool sadar-proyek, dan
// edit unik + fuzzy + replaceAll.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeCodingToolJSON(t *testing.T) {
	cases := []struct {
		name, arg, wantName, wantArg, wantErrSub string
	}{
		{"edit_file", `{"path":"main.py","oldString":"a","newString":"b"}`, "edit_file", "main.py\n<<<OLD>>>\na\n<<<NEW>>>\nb", ""},
		{"edit", `{"filePath":"main.py","oldText":"a","newText":"b","replaceAll":true}`, "edit_file", "main.py\n<<<REPLACE_ALL>>>\n<<<OLD>>>\na\n<<<NEW>>>\nb", ""},
		{"read", `{"filePath":"src/main.py","offset":5,"limit":10}`, "read_file", "src/main.py\n5\n14", ""},
		{"write", `{"path":"a.txt","content":"halo","project":"demo"}`, "write_file", "project:demo\na.txt\nhalo", ""},
		{"grep", `{"pattern":"func main","include":"**/*.go","limit":5}`, "search_code", "func main\ninclude:**/*.go\nlimit:5", ""},
		{"bash", `{"command":"ls -la","description":"daftar"}`, "run_shell", "ls -la", ""},
		{"run_code", `{"language":"python","code":"print(1)"}`, "run_code", "python\nprint(1)", ""},
		{"edit_file", `{"path":"main.py","newString":"b"}`, "edit_file", "", "oldString"},
		{"write_file", `{"path":"a.txt"}`, "write_file", "", "content"},
		{"edit_file", "```json\n{\"path\":\"a.py\",\"oldString\":\"x\",\"newString\":\"y\",}\n```", "edit_file", "a.py\n<<<OLD>>>\nx\n<<<NEW>>>\ny", ""},
		{"web_search", `{"arg":"berita hari ini"}`, "web_search", "berita hari ini", ""},
		{"web_search", "berita hari ini", "web_search", "berita hari ini", ""},
		{"edit_many", `{"path":"a.py","edits":[{"oldString":"x","newString":"y"}]}`, "edit_many", "file:a.py\n<<<OLD>>>\nx\n<<<NEW>>>\ny", ""},
	}
	for _, c := range cases {
		name, arg, errMsg := normalizeToolCall(c.name, c.arg)
		if name != c.wantName {
			t.Errorf("%s: nama = %q, mau %q", c.name, name, c.wantName)
		}
		if c.wantErrSub != "" {
			if !strings.Contains(errMsg, c.wantErrSub) || !strings.Contains(errMsg, "Contoh benar") {
				t.Errorf("%s: error harus menyebut %q + contoh, dapat %q", c.name, c.wantErrSub, errMsg)
			}
			continue
		}
		if errMsg != "" {
			t.Errorf("%s: error tak terduga %q", c.name, errMsg)
		}
		if arg != c.wantArg {
			t.Errorf("%s: arg = %q, mau %q", c.name, arg, c.wantArg)
		}
	}
}

func TestNativeCodingToolSchemas(t *testing.T) {
	defs := nativeToolDefinitions(toolInstructions + codeToolInstruction)
	byName := map[string]map[string]any{}
	for _, d := range defs {
		fn, _ := d["function"].(map[string]any)
		byName[fn["name"].(string)] = fn
	}
	edit, ok := byName["edit_file"]
	if !ok {
		t.Fatal("edit_file tidak ada di definisi native")
	}
	params, _ := edit["parameters"].(map[string]any)
	props, _ := params["properties"].(map[string]any)
	for _, field := range []string{"path", "oldString", "newString", "replaceAll"} {
		if _, ok := props[field]; !ok {
			t.Fatalf("skema edit_file kehilangan field %q: %v", field, props)
		}
	}
	if _, hasArg := props["arg"]; hasArg {
		t.Fatal("skema edit_file tidak boleh memakai field generik arg")
	}
	search, ok := byName["search_code"]
	if !ok {
		t.Fatal("search_code tidak ada di definisi native")
	}
	sprops, _ := search["parameters"].(map[string]any)["properties"].(map[string]any)
	if _, ok := sprops["pattern"]; !ok {
		t.Fatalf("skema search_code kehilangan pattern: %v", sprops)
	}
	// Tool non-koding tetap generik.
	ws, ok := byName["web_search"]
	if !ok {
		t.Fatal("web_search tidak ada di definisi native")
	}
	wprops, _ := ws["parameters"].(map[string]any)["properties"].(map[string]any)
	if _, ok := wprops["arg"]; !ok {
		t.Fatal("web_search harus tetap memakai field arg")
	}
}

func TestProjectFileToolsViaJSON(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	model := "plain"
	s := seat{Code: "M04", Name: "Deepseek", Model: &model}
	cfg := toolCfg(f)

	out, _ := f.app.runTool(ctx, cfg, s, "write", `{"project":"uji-json","path":"src/hitung.py","content":"def tambah(a, b):\n    return a + b\n"}`, true)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("write JSON proyek = %q", out)
	}
	dir, _ := f.app.ensureProject("uji-json")
	raw, err := os.ReadFile(filepath.Join(dir, "src", "hitung.py"))
	if err != nil || !strings.Contains(string(raw), "def tambah") {
		t.Fatalf("file proyek tidak tertulis: %v %q", err, raw)
	}

	out, _ = f.app.runTool(ctx, cfg, s, "read", `{"project":"uji-json","path":"src/hitung.py"}`, true)
	if !strings.Contains(out, "1: def tambah") || !strings.Contains(out, "baris 1-") {
		t.Fatalf("read JSON proyek harus bernomor baris: %q", out)
	}

	out, _ = f.app.runTool(ctx, cfg, s, "edit", `{"project":"uji-json","path":"src/hitung.py","oldString":"return a + b","newString":"return a + b  # jumlah"}`, true)
	if !strings.Contains(out, "1 penggantian") {
		t.Fatalf("edit JSON proyek = %q", out)
	}

	out, _ = f.app.runTool(ctx, cfg, s, "grep", `{"project":"uji-json","pattern":"tambah","include":"**/*.py"}`, true)
	if !strings.Contains(out, "hitung.py") {
		t.Fatalf("grep JSON = %q", out)
	}
}

func TestEditUniqueFuzzyReplaceAll(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	model := "plain"
	s := seat{Code: "M04", Name: "Deepseek", Model: &model}
	cfg := toolCfg(f)

	out, _ := f.app.runTool(ctx, cfg, s, "write_file", "ganda.txt\nx = 1\nx = 1\n", true)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("write awal = %q", out)
	}
	// Ambigu tanpa replaceAll → error mengarahkan.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_file", `{"path":"ganda.txt","oldString":"x = 1","newString":"x = 2"}`, true)
	if !strings.Contains(out, "ambigu") || !strings.Contains(out, "replaceAll") {
		t.Fatalf("edit ambigu harus mengarahkan: %q", out)
	}
	// replaceAll mengganti keduanya.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_file", `{"path":"ganda.txt","oldString":"x = 1","newString":"x = 2","replaceAll":true}`, true)
	if !strings.Contains(out, "2 penggantian") {
		t.Fatalf("edit replaceAll = %q", out)
	}
	// Fuzzy: spasi akhir baris + kutip melengkung dinormalkan.
	out, _ = f.app.runTool(ctx, cfg, s, "write_file", "fuzzy.txt\nprint(\"halo\")   \n", true)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("write fuzzy = %q", out)
	}
	out, _ = f.app.runTool(ctx, cfg, s, "edit_file", "{\"path\":\"fuzzy.txt\",\"oldString\":\"print(“halo”)\",\"newString\":\"print('halo dunia')\"}", true)
	if !strings.Contains(out, "1 penggantian") {
		t.Fatalf("edit fuzzy = %q", out)
	}
	// Tidak ditemukan → error menyuruh membaca file dulu.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_file", `{"path":"fuzzy.txt","oldString":"tidak ada","newString":"x"}`, true)
	if !strings.Contains(out, "read_file") {
		t.Fatalf("edit tidak ditemukan harus menyuruh read_file: %q", out)
	}
}

func TestReadFileLinesDefaultsAndSearchDirectives(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	model := "plain"
	s := seat{Code: "M01", Name: "Plamo", Model: &model}
	cfg := toolCfg(f)

	out, _ := f.app.runTool(ctx, cfg, s, "write", `{"project":"uji-baris","path":"main.go","content":"package main\n\nfunc main() {}\n"}`, true)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("write = %q", out)
	}
	// Tanpa rentang: bawaan 1..500 dengan header.
	out, _ = f.app.runTool(ctx, cfg, s, "read_file_lines", "project:uji-baris\nmain.go", true)
	if !strings.Contains(out, "baris 1-") || !strings.Contains(out, "1: package main") {
		t.Fatalf("read_file_lines bawaan = %q", out)
	}
	// Direktif search: literal + include.
	out, _ = f.app.runTool(ctx, cfg, s, "search_code", "project:uji-baris\nfunc main()\nliteral:true\ninclude:**/*.go", true)
	if !strings.Contains(out, "main.go") {
		t.Fatalf("search literal+include = %q", out)
	}
	out, _ = f.app.runTool(ctx, cfg, s, "search_code", "project:uji-baris\nfunc main()\ninclude:**/*.py", true)
	if !strings.Contains(out, "Tidak ada hasil") {
		t.Fatalf("search include py harus kosong: %q", out)
	}
	// Argumen JSON tidak lengkap → error dengan contoh, tool tidak jalan.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_file", `{"path":"main.go"}`, true)
	if !strings.Contains(out, "oldString") || !strings.Contains(out, "Contoh benar") {
		t.Fatalf("error field hilang harus mengarahkan: %q", out)
	}
}
