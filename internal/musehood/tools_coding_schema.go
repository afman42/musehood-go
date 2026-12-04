package musehood

// Skema + normalisasi argumen tool koding mengikuti pola yang dipakai
// OpenCode (anomalyco/opencode) dan oh-my-pi (can1357/oh-my-pi):
// argumen terstruktur JSON dengan nama field yang sama seperti yang
// dikenal model dari kedua harness itu (path/filePath, content,
// oldString/oldText, newString/newText, replaceAll, offset, limit,
// pattern, include, command, timeout, workdir). Model boleh mengirim
// argumen sebagai JSON (jalur native tool_calls maupun blok teks);
// server menerjemahkannya ke format posisional lama yang dipakai
// implementasi tool, sehingga keamanan (persetujuan, sandbox,
// allowlist) tidak berubah. Argumen posisional lama tetap diterima.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// codingToolAliases memetakan nama tool gaya referensi ke nama tool
// Musehood Go. Model yang terbiasa dengan OpenCode/oh-my-pi sering
// memanggil "read"/"edit"/"bash"/"grep"/"glob"; tanpa alias panggilan
// itu gagal sebagai tool tidak dikenal.
var codingToolAliases = map[string]string{
	"read":       "read_file",
	"view":       "read_file",
	"write":      "write_file",
	"edit":       "edit_file",
	"bash":       "run_shell",
	"shell":      "run_shell",
	"grep":       "search_code",
	"glob":       "find_files",
	"ls":         "list_tree",
	"patch":      "apply_patch",
	"multiedit":  "edit_many",
	"multi_edit": "edit_many",
	"multiEdit":  "edit_many",
}

// codingToolSchemas adalah skema JSON (format OpenAI tools[]) untuk
// tool koding inti. Nama field mengikuti OpenCode/oh-my-pi agar model
// apa pun bisa mengisinya tanpa menebak format posisional.
var codingToolSchemas = map[string]map[string]any{
	"read_file": schemaObj(map[string]any{
		"path":    strProp("File or directory to read. Path relatif terhadap proyek (atau nama file di folder kerja); rentang baris boleh inline di path, mis. \"main.py:10-20\", \"main.py:7\", \"main.py:-5\". Alias: filePath."),
		"project": strProp("Nama proyek (opsional; bawaan \"default\")."),
		"offset":  intProp("The line or directory entry to start reading from (1-based)"),
		"limit":   intProp("The maximum number of lines or directory entries to read (defaults to and capped at 2000)"),
	}, "path"),
	"read_file_lines": schemaObj(map[string]any{
		"path":    strProp("File or directory to read. Path relatif terhadap proyek; rentang baris boleh inline di path, mis. \"main.py:10-20\"."),
		"project": strProp("Nama proyek (opsional)."),
		"offset":  intProp("The line or directory entry to start reading from (1-based)"),
		"limit":   intProp("The maximum number of lines or directory entries to read (defaults to and capped at 2000)"),
		"start":   intProp("Alias offset: baris awal."),
		"end":     intProp("Baris akhir (opsional)."),
	}, "path"),
	"write_file": schemaObj(map[string]any{
		"path":    strProp("Path to the file to write to. Relatif terhadap proyek bila project diisi atau path mengandung \"/\"; selain itu nama file di folder kerja."),
		"content": strProp("Content to write to the file"),
		"project": strProp("Nama proyek (opsional)."),
	}, "path", "content"),
	"append_file": schemaObj(map[string]any{
		"path":    strProp("Path file tujuan."),
		"content": strProp("Teks yang ditambahkan ke akhir file."),
		"project": strProp("Nama proyek (opsional)."),
	}, "path", "content"),
	"edit_file": schemaObj(map[string]any{
		"path":       strProp("File to edit. Baca file dulu sebelum mengedit."),
		"oldString":  strProp("Exact text to find and replace. Alias: oldText, old_string."),
		"newString":  strProp("Text to replace oldString with (must differ from oldString). Alias: newText, new_string."),
		"replaceAll": boolProp("Whether to replace every occurrence of oldString. When false, oldString must match exactly once. Defaults to false."),
		"project":    strProp("Nama proyek (opsional)."),
	}, "path", "oldString", "newString"),
	"delete_file": schemaObj(map[string]any{
		"path":    strProp("Nama file di folder kerja yang dihapus (persetujuan pemilik). Folder kosong juga bisa dihapus; folder tidak kosong ditolak."),
		"project": strProp("Nama proyek (opsional). Bila diisi, path relatif terhadap folder proyek."),
	}, "path"),
	"list_tree": schemaObj(map[string]any{
		"path":    strProp("Subfolder proyek yang didaftar (opsional)."),
		"project": strProp("Nama proyek (opsional)."),
		"limit":   intProp("Jumlah entri maksimum (opsional)."),
	}),
	"search_code": schemaObj(map[string]any{
		"pattern":       strProp("Regular expression or literal text to match in file contents."),
		"path":          strProp("File or directory to search. Defaults to the current working directory."),
		"include":       strProp("Glob pattern to filter files (for example, \"*.js\" or \"*.{ts,tsx}\"). Alias: glob."),
		"literal":       boolProp("Treat `pattern` as exact text instead of a regular expression (default: false)."),
		"caseSensitive": boolProp("Use case-sensitive matching (default: true). Alias: case."),
		"limit":         intProp("Jumlah hasil maksimum (bawaan 100)."),
		"skip":          intProp("Lewati N hasil pertama (pagination; bawaan 0)."),
		"project":       strProp("Nama proyek (opsional)."),
	}, "pattern"),
	"find_files": schemaObj(map[string]any{
		"pattern": strProp("Glob pattern to match files against, mis. \"**/*.go\". Boleh juga ditulis di path (gaya oh-my-pi)."),
		"path":    strProp("Directory to search. Defaults to the current working directory."),
		"hidden":  boolProp("Include hidden files and directories (default: false)."),
		"limit":   intProp("Jumlah hasil maksimum (bawaan 200)."),
		"project": strProp("Nama proyek (opsional)."),
	}, "pattern"),
	"apply_patch": schemaObj(map[string]any{
		"patchText": strProp("The full patch text describing add, update, and delete operations. Format amplop \"*** Begin Patch\" (OpenCode/oh-my-pi) atau unified diff git. Alias: patch, diff, input."),
		"project":   strProp("Nama proyek (opsional)."),
	}, "patchText"),
	"edit_many": schemaObj(map[string]any{
		"path":    strProp("Path file (untuk bentuk satu file dengan edits)."),
		"edits":   map[string]any{"type": "array", "description": "Daftar edit {path?, oldString, newString, replaceAll?}; diterapkan berurutan, atomik per file.", "items": map[string]any{"type": "object"}},
		"project": strProp("Nama proyek (opsional)."),
	}, "edits"),
	"run_code": schemaObj(map[string]any{
		"language": strProp("Bahasa: python atau javascript."),
		"code":     strProp("Kode yang dijalankan di sandbox."),
	}, "language", "code"),
	"eval": schemaObj(map[string]any{
		"language": strProp("Bahasa: python atau javascript."),
		"code":     strProp("Kode untuk kernel persisten (\"reset\" untuk mengosongkan state)."),
	}, "language", "code"),
	"execute": schemaObj(map[string]any{
		"code": strProp("Kode JavaScript dengan fungsi tool(nama, argumen)."),
	}, "code"),
	"run_shell": schemaObj(map[string]any{
		"command":     strProp("Shell command string to execute (persetujuan pemilik)."),
		"description": strProp("Penjelasan singkat perintah (opsional)."),
		"timeout":     intProp("Batas waktu detik (bawaan 120, dibatasi 1-600; 0 = bawaan)."),
		"workdir":     strProp("Working directory to execute the command in. Subfolder di dalam folder kerja sandbox (opsional)."),
	}, "command"),
	"allowlist_shell": schemaObj(map[string]any{
		"command": strProp("Perintah aman tanpa metakarakter shell (ls, cat, grep, find, git status/log/diff, --version)."),
		"project": strProp("Nama proyek (opsional)."),
	}, "command"),
	"run_build":   schemaObj(map[string]any{"project": strProp("Nama proyek (opsional).")}),
	"run_tests":   schemaObj(map[string]any{"project": strProp("Nama proyek (opsional).")}),
	"run_lint":    schemaObj(map[string]any{"project": strProp("Nama proyek (opsional).")}),
	"format_code": schemaObj(map[string]any{"project": strProp("Nama proyek (opsional).")}),
	"run_server":  schemaObj(map[string]any{"command": strProp("Perintah server, atau \"status\"/\"stop\"."), "project": strProp("Nama proyek (opsional).")}, "command"),
	"http_test":   schemaObj(map[string]any{"method": strProp("Metode HTTP (bawaan GET)."), "path": strProp("Path yang diuji, diawali / (bawaan /)."), "body": strProp("Isi body permintaan (opsional)."), "project": strProp("Nama proyek (opsional).")}),
	"create_project": schemaObj(map[string]any{
		"name":     strProp("Nama proyek (huruf kecil, angka, -, _)."),
		"template": strProp("Template: go, node, python, atau web."),
	}, "name", "template"),
	"move_file": schemaObj(map[string]any{
		"source":      strProp("Path sumber. Alias: from, oldPath, path."),
		"destination": strProp("Path tujuan. Alias: to, newPath."),
		"project":     strProp("Nama proyek (opsional)."),
	}, "source", "destination"),
	"copy_file": schemaObj(map[string]any{
		"source":      strProp("Path sumber. Alias: from, oldPath, path."),
		"destination": strProp("Path tujuan. Alias: to, newPath."),
		"project":     strProp("Nama proyek (opsional)."),
	}, "source", "destination"),
	"mkdir": schemaObj(map[string]any{
		"path":    strProp("Path folder yang dibuat."),
		"project": strProp("Nama proyek (opsional)."),
	}, "path"),
	"outline": schemaObj(map[string]any{
		"path":    strProp("Path file sumber."),
		"project": strProp("Nama proyek (opsional)."),
	}, "path"),
	"find_references": schemaObj(map[string]any{
		"symbol":  strProp("Nama simbol yang dicari pemakaiannya. Alias: pattern, name."),
		"project": strProp("Nama proyek (opsional)."),
	}, "symbol"),
	"ast_grep": schemaObj(map[string]any{
		"pattern":  strProp("Pola sintaks ast-grep, mis. \"func $NAME() { $$$ }\"."),
		"language": strProp("Bahasa (opsional): go, python, javascript, typescript, rust, java, c, cpp."),
		"glob":     strProp("Glob file (opsional)."),
		"project":  strProp("Nama proyek (opsional)."),
	}, "pattern"),
	"ast_edit": schemaObj(map[string]any{
		"pattern":  strProp("Pola lama ast-grep."),
		"rewrite":  strProp("Pola baru. Alias: replacement, newPattern."),
		"language": strProp("Bahasa (opsional)."),
		"apply":    boolProp("Terapkan perubahan (bawaan false = pratinjau; apply perlu persetujuan)."),
		"project":  strProp("Nama proyek (opsional)."),
	}, "pattern", "rewrite"),
	"lsp_definition":   lspSchema(false),
	"lsp_references":   lspSchema(false),
	"lsp_rename":       lspSchema(true),
	"lsp_diagnostics":  schemaObj(map[string]any{"path": strProp("Path file."), "project": strProp("Nama proyek (opsional).")}, "path"),
	"debug_launch":     schemaObj(map[string]any{"path": strProp("Path program Go, mis. \".\"."), "args": strProp("Argumen program (opsional)."), "project": strProp("Nama proyek (opsional).")}, "path"),
	"debug_breakpoint": schemaObj(map[string]any{"path": strProp("Path file."), "line": intProp("Nomor baris (1-based)."), "condition": strProp("Kondisi breakpoint (opsional)."), "project": strProp("Nama proyek (opsional).")}, "path", "line"),
	"debug_step":       schemaObj(map[string]any{"action": strProp("continue, next, stepIn, atau stepOut.")}, "action"),
	"security_scan":    schemaObj(map[string]any{"project": strProp("Nama proyek (opsional).")}),
	"skill":            schemaObj(map[string]any{"name": strProp("The name of an available skill from the available_skills catalog, or a skill explicitly referenced by the user")}, "name"),
}

func schemaObj(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func lspSchema(rename bool) map[string]any {
	props := map[string]any{
		"path":    strProp("Path file."),
		"line":    intProp("Baris (1-based)."),
		"column":  intProp("Kolom (1-based). Alias: character."),
		"project": strProp("Nama proyek (opsional)."),
	}
	req := []string{"path", "line", "column"}
	if rename {
		props["newName"] = strProp("Nama simbol baru.")
		req = append(req, "newName")
	}
	return schemaObj(props, req...)
}

// codingToolExamples adalah contoh argumen JSON yang benar per tool,
// dipakai pada pesan error agar model bisa memperbaiki panggilannya.
var codingToolExamples = map[string]string{
	"read_file":       `{"path":"main.py"}`,
	"read_file_lines": `{"path":"main.py","offset":1,"limit":100}`,
	"write_file":      `{"path":"main.py","content":"print('halo')\n"}`,
	"append_file":     `{"path":"catatan.txt","content":"baris baru\n"}`,
	"edit_file":       `{"path":"main.py","oldString":"print('halo')","newString":"print('halo dunia')"}`,
	"search_code":     `{"pattern":"func main","include":"**/*.go"}`,
	"find_files":      `{"pattern":"**/*.py"}`,
	"list_tree":       `{"project":"default"}`,
	"apply_patch":     `{"patchText":"--- a/main.py\n+++ b/main.py\n@@ -1 +1 @@\n-print('halo')\n+print('halo dunia')\n"}`,
	"edit_many":       `{"path":"main.py","edits":[{"oldString":"a","newString":"b"}]}`,
	"run_code":        `{"language":"python","code":"print(1+1)"}`,
	"eval":            `{"language":"python","code":"print(1+1)"}`,
	"execute":         `{"code":"console.log(await tool('current_time',''))"}`,
	"run_shell":       `{"command":"ls -la","description":"daftar file"}`,
	"http_test":       `{"method":"GET","path":"/"}`,
	"allowlist_shell": `{"command":"ls -la"}`,
	"create_project":  `{"name":"proyekku","template":"python"}`,
	"move_file":       `{"source":"lama.py","destination":"baru.py"}`,
	"copy_file":       `{"source":"a.py","destination":"b.py"}`,
	"mkdir":           `{"path":"src/lib"}`,
	"ast_grep":        `{"pattern":"func $NAME() { $$$ }","language":"go"}`,
	"ast_edit":        `{"pattern":"fmt.Println($A)","rewrite":"log.Println($A)","language":"go"}`,
}

// normalizeToolCall menerjemahkan panggilan tool (nama + argumen mentah)
// ke bentuk kanonis Musehood Go. Mengembalikan nama kanonis, argumen
// posisional yang siap dijalankan implementasi lama, dan pesan error
// siap-kirim ke model bila argumen JSON tidak lengkap (kosong = ok).
func normalizeToolCall(name, arg string) (string, string, string) {
	// Tool MCP menerima argumen JSON mentah sesuai skema servernya;
	// jangan diutak-atik.
	if strings.HasPrefix(name, "mcp_") {
		return name, arg, ""
	}
	if canonical, ok := codingToolAliases[name]; ok {
		name = canonical
	}
	trimmed := strings.TrimSpace(arg)
	// Blok teks kadang diawali baris "project:<nama>" lalu JSON.
	projectPrefix := ""
	if strings.HasPrefix(trimmed, "project:") {
		first, rest, found := strings.Cut(trimmed, "\n")
		if found && strings.HasPrefix(strings.TrimSpace(rest), "{") {
			projectPrefix = strings.TrimSpace(first)
			trimmed = strings.TrimSpace(rest)
		}
	}
	obj, isJSON := parseToolArgJSON(trimmed)
	if !isJSON {
		return name, arg, ""
	}
	// Bentuk {"arg": "..."} dari skema generik lama.
	if v, ok := obj["arg"].(string); ok && len(obj) == 1 {
		return name, v, ""
	}
	if inner, ok := obj["arguments"].(map[string]any); ok {
		obj = inner
	} else if inner, ok := obj["input"].(map[string]any); ok {
		obj = inner
	}
	if projectPrefix != "" {
		if _, has := obj["project"]; !has {
			obj["project"] = strings.TrimSpace(strings.TrimPrefix(projectPrefix, "project:"))
		}
	}
	converted, errMsg := convertCodingArgs(name, obj)
	if errMsg != "" {
		return name, arg, errMsg
	}
	if converted != "" {
		return name, converted, ""
	}
	// Tool bawaan non-koding dengan satu field string: pakai nilainya.
	// Tool kustom dibiarkan apa adanya (format argumennya bebas).
	if len(obj) == 1 && builtinToolNames[name] {
		for _, v := range obj {
			if s, ok := v.(string); ok {
				return name, s, ""
			}
		}
	}
	return name, arg, ""
}

// parseToolArgJSON mengurai argumen JSON secara toleran: pagar kode
// ```json, koma gantung, literal Python, dan kunci tanpa tanda kutip
// diperbaiki sebisa mungkin. Mengembalikan false bila bukan objek JSON.
func parseToolArgJSON(s string) (map[string]any, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
		s = strings.TrimSpace(s)
	}
	if !strings.HasPrefix(s, "{") {
		return nil, false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(s), &obj) == nil {
		return obj, true
	}
	repaired := repairLooseJSON(s)
	if json.Unmarshal([]byte(repaired), &obj) == nil {
		return obj, true
	}
	return nil, false
}

var (
	trailingCommaPattern = regexp.MustCompile(`,(\s*[}\]])`)
	unquotedKeyPattern   = regexp.MustCompile(`([{,]\s*)([A-Za-z_][A-Za-z0-9_]*)(\s*:)`)
	pythonLiteralPattern = regexp.MustCompile(`\b(True|False|None)\b`)
)

func repairLooseJSON(s string) string {
	// Perbaikan hanya diterapkan di LUAR literal string: isi string
	// (mis. kode pada argumen write_file/run_code) tidak boleh diubah
	// oleh regex koma gantung/kunci tanpa kutip/literal Python.
	var out strings.Builder
	out.Grow(len(s))
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		out.WriteString(repairLooseJSONSegment(s[start:i]))
		// Salin literal string apa adanya sampai kutip penutup.
		j := i + 1
		for j < len(s) {
			if s[j] == '\\' {
				j += 2
				continue
			}
			if s[j] == '"' {
				break
			}
			j++
		}
		if j >= len(s) {
			// String tidak tertutup: sisanya dibiarkan apa adanya.
			out.WriteString(s[i:])
			return out.String()
		}
		out.WriteString(s[i : j+1])
		i = j
		start = j + 1
	}
	out.WriteString(repairLooseJSONSegment(s[start:]))
	return out.String()
}

func repairLooseJSONSegment(s string) string {
	s = trailingCommaPattern.ReplaceAllString(s, "$1")
	s = unquotedKeyPattern.ReplaceAllString(s, `$1"$2"$3`)
	s = pythonLiteralPattern.ReplaceAllStringFunc(s, func(m string) string {
		switch m {
		case "True":
			return "true"
		case "False":
			return "false"
		default:
			return "null"
		}
	})
	return s
}

func argString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok {
			return v
		}
	}
	return ""
}

func argInt(obj map[string]any, keys ...string) (int, bool) {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			return int(v), true
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

func argBool(obj map[string]any, keys ...string) bool {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case bool:
			return v
		case string:
			if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
				return b
			}
		}
	}
	return false
}

func projectLine(obj map[string]any) string {
	if p := strings.TrimSpace(argString(obj, "project")); p != "" {
		return "project:" + p + "\n"
	}
	return ""
}

func missingFieldError(tool, field string) string {
	example := codingToolExamples[tool]
	hint := ""
	if example != "" {
		hint = fmt.Sprintf(" Contoh benar: %s.", example)
	}
	return fmt.Sprintf("Error: argumen tool %s tidak lengkap: field wajib %q kosong atau tidak ada.%s Kirim ulang panggilan tool dengan field itu terisi; jangan menebak format lain.", tool, field, hint)
}

// splitInlineLineSelector memisahkan selektor rentang baris inline gaya
// oh-my-pi dari akhir path ("main.py:10-20", ":7", ":7-", ":-5",
// ":7+10", boleh diakhiri ":raw"). Mengembalikan path bersih, baris
// awal (negatif = dari akhir file), baris akhir (-1 = sampai akhir),
// dan ok=false bila tidak ada selektor.
var inlineLineSelectorPattern = regexp.MustCompile(`^(.*?):(-?\d+)(?:-(\d*)|\+(\d+))?(?::raw)?$`)

func splitInlineLineSelector(path string) (string, int, int, bool) {
	clean := strings.TrimSuffix(path, ":raw")
	m := inlineLineSelectorPattern.FindStringSubmatch(clean)
	if m == nil || m[1] == "" {
		return path, 0, 0, false
	}
	first, err := strconv.Atoi(m[2])
	if err != nil {
		return path, 0, 0, false
	}
	base := m[1]
	if first < 0 {
		// ":-N" = N baris terakhir.
		return base, first, -1, true
	}
	if first == 0 {
		return path, 0, 0, false
	}
	switch {
	case m[4] != "": // ":N+M" = M baris mulai dari N
		count, _ := strconv.Atoi(m[4])
		if count < 1 {
			return path, 0, 0, false
		}
		return base, first, first + count - 1, true
	case m[3] != "": // ":N-M"
		end, _ := strconv.Atoi(m[3])
		if end < first {
			return path, 0, 0, false
		}
		return base, first, end, true
	case strings.Contains(clean[len(base):], "-"): // ":N-" sampai akhir
		return base, first, -1, true
	default: // ":N" satu baris
		return base, first, first, true
	}
}

// convertCodingArgs menerjemahkan objek JSON ke argumen posisional lama
// per tool koding. String kosong = tidak ada konversi (argumen mentah
// dipakai apa adanya).
func convertCodingArgs(name string, obj map[string]any) (string, string) {
	path := argString(obj, "path", "filePath", "file_path", "filepath", "filename", "file", "name")
	switch name {
	case "read_file":
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		// Selektor inline gaya oh-my-pi ("main.py:10-20") diterjemahkan
		// ke offset/end; field offset/limit eksplisit menang bila ada.
		selStart, selEnd, hasSel := 0, 0, false
		if clean, s, e, ok := splitInlineLineSelector(path); ok {
			path, selStart, selEnd, hasSel = clean, s, e, true
		}
		out := projectLine(obj) + path
		if off, ok := argInt(obj, "offset", "start", "startLine"); ok {
			limit, _ := argInt(obj, "limit")
			end := off + 1999
			if limit > 0 {
				end = off + limit - 1
			}
			if e, ok := argInt(obj, "end", "endLine"); ok {
				end = e
			}
			out += fmt.Sprintf("\n%d\n%d", off, end)
		} else if limit, ok := argInt(obj, "limit"); ok && limit > 0 {
			out += fmt.Sprintf("\n1\n%d", limit)
		} else if hasSel {
			out += fmt.Sprintf("\n%d\n%d", selStart, selEnd)
		}
		return out, ""
	case "read_file_lines":
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		selStart, selEnd, hasSel := 0, 0, false
		if clean, s, e, ok := splitInlineLineSelector(path); ok {
			path, selStart, selEnd, hasSel = clean, s, e, true
		}
		start, hasStart := argInt(obj, "offset", "start", "startLine")
		if !hasStart && hasSel {
			start = selStart
		}
		if start == 0 {
			start = 1
		}
		end := start + 1999
		if hasSel && !hasStart {
			end = selEnd
		}
		if limit, ok := argInt(obj, "limit"); ok && limit > 0 {
			end = start + limit - 1
		}
		if e, ok := argInt(obj, "end", "endLine"); ok && e >= start {
			end = e
		}
		return fmt.Sprintf("%s%s\n%d\n%d", projectLine(obj), path, start, end), ""
	case "write_file", "append_file":
		content, has := obj["content"].(string)
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		if !has {
			return "", missingFieldError(name, "content")
		}
		return projectLine(obj) + path + "\n" + content, ""
	case "edit_file":
		oldText := argString(obj, "oldString", "oldText", "old_string", "old_text", "old")
		newText, hasNew := "", false
		for _, k := range []string{"newString", "newText", "new_string", "new_text", "new"} {
			if v, ok := obj[k].(string); ok {
				newText, hasNew = v, true
				break
			}
		}
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		if oldText == "" {
			return "", missingFieldError(name, "oldString")
		}
		if !hasNew {
			return "", missingFieldError(name, "newString")
		}
		out := projectLine(obj) + path + "\n"
		if argBool(obj, "replaceAll", "replace_all") {
			out += "<<<REPLACE_ALL>>>\n"
		}
		out += "<<<OLD>>>\n" + oldText + "\n<<<NEW>>>\n" + newText
		return out, ""
	case "delete_file":
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		return projectLine(obj) + path, ""
	case "list_tree":
		out := projectLine(obj)
		if path != "" {
			out += path + "\n"
		}
		if limit, ok := argInt(obj, "limit"); ok && limit > 0 {
			out += fmt.Sprintf("limit:%d\n", limit)
		}
		return strings.TrimSpace(out), ""
	case "search_code":
		pattern := argString(obj, "pattern", "query", "regex", "text")
		if pattern == "" {
			return "", missingFieldError(name, "pattern")
		}
		out := projectLine(obj) + pattern
		if p := argString(obj, "path", "dir", "directory"); p != "" {
			out += "\npath:" + p
		}
		if inc := argString(obj, "include", "glob", "filePattern"); inc != "" {
			out += "\ninclude:" + inc
		}
		if argBool(obj, "literal") {
			out += "\nliteral:true"
		}
		// caseSensitive (OpenCode) dan case (oh-my-pi) sama-sama
		// berarti peka huruf bila true; bawaan true.
		if _, has := obj["caseSensitive"]; has && !argBool(obj, "caseSensitive") {
			out += "\ncaseSensitive:false"
		} else if _, has := obj["case"]; has && !argBool(obj, "case") {
			out += "\ncaseSensitive:false"
		}
		if limit, ok := argInt(obj, "limit", "maxResults"); ok && limit > 0 {
			out += fmt.Sprintf("\nlimit:%d", limit)
		}
		if skip, ok := argInt(obj, "skip"); ok && skip > 0 {
			out += fmt.Sprintf("\nskip:%d", skip)
		}
		return out, ""
	case "find_files":
		pattern := argString(obj, "pattern", "glob", "query")
		dirPath := argString(obj, "path", "dir", "directory")
		// Gaya oh-my-pi: glob ditulis di path bila pattern kosong.
		if pattern == "" && strings.ContainsAny(dirPath, "*?[") {
			pattern, dirPath = dirPath, ""
		}
		if pattern == "" {
			return "", missingFieldError(name, "pattern")
		}
		out := projectLine(obj) + pattern
		if dirPath != "" {
			out += "\npath:" + dirPath
		}
		if argBool(obj, "hidden") {
			out += "\nhidden:true"
		}
		if limit, ok := argInt(obj, "limit", "maxResults"); ok && limit > 0 {
			out += fmt.Sprintf("\nlimit:%d", limit)
		}
		return out, ""
	case "apply_patch":
		patch := argString(obj, "patchText", "patch", "diff", "content", "input")
		if strings.TrimSpace(patch) == "" {
			return "", missingFieldError(name, "patchText")
		}
		return projectLine(obj) + patch, ""
	case "edit_many":
		return convertEditMany(obj)
	case "run_code", "eval":
		language := argString(obj, "language", "lang")
		code, has := obj["code"].(string)
		if language == "" {
			return "", missingFieldError(name, "language")
		}
		if !has || strings.TrimSpace(code) == "" {
			return "", missingFieldError(name, "code")
		}
		return language + "\n" + code, ""
	case "execute":
		code, has := obj["code"].(string)
		if !has || strings.TrimSpace(code) == "" {
			return "", missingFieldError(name, "code")
		}
		return code, ""
	case "run_shell", "allowlist_shell":
		command := argString(obj, "command", "cmd", "script")
		if strings.TrimSpace(command) == "" {
			return "", missingFieldError(name, "command")
		}
		out := projectLine(obj)
		// Direktif timeout/workdir (gaya shell OpenCode / bash
		// oh-my-pi) diteruskan sebagai baris awalan; implementasi
		// run_shell mengurainya sebelum menjalankan perintah.
		if name == "run_shell" {
			if timeout, ok := argInt(obj, "timeout"); ok && timeout > 0 {
				out += fmt.Sprintf("timeout:%d\n", timeout)
			}
			if workdir := strings.TrimSpace(argString(obj, "workdir", "cwd")); workdir != "" {
				out += "workdir:" + workdir + "\n"
			}
		}
		return out + command, ""
	case "run_build", "run_tests", "run_lint", "format_code", "security_scan":
		return strings.TrimSpace(projectLine(obj)), ""
	case "run_server":
		command := argString(obj, "command", "cmd")
		if strings.TrimSpace(command) == "" {
			return "", missingFieldError(name, "command")
		}
		return projectLine(obj) + command, ""
	case "http_test":
		method := strings.ToUpper(strings.TrimSpace(argString(obj, "method")))
		if method == "" {
			method = "GET"
		}
		path := strings.TrimSpace(argString(obj, "path", "url"))
		if path == "" {
			path = "/"
		}
		out := projectLine(obj) + method + " " + path
		if body := argString(obj, "body", "data"); body != "" {
			out += "\n" + body
		}
		return out, ""
	case "create_project":
		projName := argString(obj, "name", "project")
		template := argString(obj, "template")
		if projName == "" {
			return "", missingFieldError(name, "name")
		}
		if template == "" {
			return "", missingFieldError(name, "template")
		}
		return projName + "\n" + template, ""
	case "move_file", "copy_file":
		src := argString(obj, "source", "from", "oldPath", "path", "src")
		dst := argString(obj, "destination", "to", "newPath", "dest", "dst")
		if src == "" {
			return "", missingFieldError(name, "source")
		}
		if dst == "" {
			return "", missingFieldError(name, "destination")
		}
		return projectLine(obj) + src + "\n" + dst, ""
	case "mkdir", "outline":
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		return projectLine(obj) + path, ""
	case "find_references":
		symbol := argString(obj, "symbol", "pattern", "name", "query")
		if symbol == "" {
			return "", missingFieldError(name, "symbol")
		}
		return projectLine(obj) + symbol, ""
	case "ast_grep":
		pattern := argString(obj, "pattern", "query")
		if pattern == "" {
			return "", missingFieldError(name, "pattern")
		}
		out := projectLine(obj) + pattern
		if lang := argString(obj, "language", "lang"); lang != "" {
			out += "\n" + lang
		}
		if glob := argString(obj, "glob", "include"); glob != "" {
			out += "\n" + glob
		}
		return out, ""
	case "ast_edit":
		pattern := argString(obj, "pattern", "oldPattern")
		rewrite := argString(obj, "rewrite", "replacement", "newPattern", "newString")
		if pattern == "" {
			return "", missingFieldError(name, "pattern")
		}
		if rewrite == "" {
			return "", missingFieldError(name, "rewrite")
		}
		out := projectLine(obj) + pattern + "\n" + rewrite
		if lang := argString(obj, "language", "lang"); lang != "" {
			out += "\n" + lang
		}
		if argBool(obj, "apply") {
			out += "\napply"
		}
		return out, ""
	case "lsp_definition", "lsp_references", "lsp_rename":
		line, _ := argInt(obj, "line")
		col, _ := argInt(obj, "column", "character", "col")
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		if line < 1 {
			return "", missingFieldError(name, "line")
		}
		if col < 1 {
			return "", missingFieldError(name, "column")
		}
		out := fmt.Sprintf("%s%s\n%d\n%d", projectLine(obj), path, line, col)
		if name == "lsp_rename" {
			newName := argString(obj, "newName", "new_name")
			if newName == "" {
				return "", missingFieldError(name, "newName")
			}
			out += "\n" + newName
		}
		return out, ""
	case "lsp_diagnostics":
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		return projectLine(obj) + path, ""
	case "debug_launch":
		if path == "" {
			path = "."
		}
		out := projectLine(obj) + path
		if args := argString(obj, "args", "arguments"); args != "" {
			out += "\n" + args
		}
		return out, ""
	case "debug_breakpoint":
		line, _ := argInt(obj, "line")
		if path == "" {
			return "", missingFieldError(name, "path")
		}
		if line < 1 {
			return "", missingFieldError(name, "line")
		}
		out := fmt.Sprintf("%s%s\n%d", projectLine(obj), path, line)
		if cond := argString(obj, "condition", "if"); cond != "" {
			out += "\nif " + cond
		}
		return out, ""
	case "debug_step":
		action := argString(obj, "action", "command", "step")
		if action == "" {
			return "", missingFieldError(name, "action")
		}
		return action, ""
	}
	return "", ""
}

// convertEditMany menerjemahkan bentuk JSON edit_many (satu file dengan
// edits, atau banyak file dengan path per edit) ke format blok lama.
func convertEditMany(obj map[string]any) (string, string) {
	rawEdits, _ := obj["edits"].([]any)
	if len(rawEdits) == 0 {
		return "", missingFieldError("edit_many", "edits")
	}
	defaultPath := argString(obj, "path", "filePath", "file_path")
	var b strings.Builder
	b.WriteString(projectLine(obj))
	currentPath := ""
	for i, raw := range rawEdits {
		edit, _ := raw.(map[string]any)
		if edit == nil {
			return "", fmt.Sprintf("Error: edits[%d] bukan objek {oldString,newString}. Contoh benar: %s.", i, codingToolExamples["edit_many"])
		}
		p := argString(edit, "path", "filePath", "file_path")
		if p == "" {
			p = defaultPath
		}
		if p == "" {
			return "", missingFieldError("edit_many", "path")
		}
		oldText := argString(edit, "oldString", "oldText", "old_string", "old")
		newText := argString(edit, "newString", "newText", "new_string", "new")
		if oldText == "" {
			return "", missingFieldError("edit_many", "oldString")
		}
		if p != currentPath {
			b.WriteString("file:")
			b.WriteString(p)
			b.WriteString("\n")
			currentPath = p
		}
		if argBool(edit, "replaceAll", "replace_all") {
			b.WriteString("<<<REPLACE_ALL>>>\n")
		}
		b.WriteString("<<<OLD>>>\n")
		b.WriteString(oldText)
		b.WriteString("\n<<<NEW>>>\n")
		b.WriteString(newText)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()), ""
}
