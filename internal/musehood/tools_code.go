package musehood

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Tool proyek coding: proyek bernama di <dataDir>/projects/<nama>/.
// Semua tool proyek menerima baris pertama opsional "project:<nama>";
// tanpa itu dipakai proyek "default". Path di dalam proyek selalu
// relatif dan tidak boleh keluar dari folder proyek.
var projectNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,40}$`)

const defaultProjectName = "default"
const maxProjectFileBytes = 1024 * 1024

// projectIgnoreDirs adalah folder yang diabaikan saat berjalan menyusuri
// proyek (daftar, pencarian, snapshot, ekspor).
var projectIgnoreDirs = map[string]bool{
	"node_modules": true, ".git": true, "vendor": true, "dist": true,
	".gocache": true, ".gomodcache": true, "__pycache__": true,
}

func (a *App) projectsDir() string {
	return filepath.Join(a.dir, "projects")
}

func (a *App) projectDir(name string) string {
	return filepath.Join(a.projectsDir(), name)
}

// parseProjectArg memisahkan baris pertama "project:<nama>" (opsional)
// dari argumen tool proyek. Mengembalikan nama proyek dan sisa argumen.
func parseProjectArg(arg string) (string, string) {
	first, rest, found := strings.Cut(arg, "\n")
	trimmed := strings.TrimSpace(first)
	if strings.HasPrefix(trimmed, "project:") {
		name := strings.TrimSpace(strings.TrimPrefix(trimmed, "project:"))
		if name == "" {
			name = defaultProjectName
		}
		if !found {
			return name, ""
		}
		return name, rest
	}
	return defaultProjectName, arg
}

func (a *App) ensureProject(name string) (string, error) {
	if !projectNamePattern.MatchString(name) {
		return "", fmt.Errorf("nama proyek tidak valid (huruf kecil, angka, - dan _, maks 41 karakter)")
	}
	dir := a.projectDir(name)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "", fmt.Errorf("gagal membuat folder proyek")
	}
	_ = os.Chmod(dir, 0o777)
	return dir, nil
}

// resolvePath menyelesaikan symlink pada leluhur terdalam yang sudah ada
// dari p, lalu menyambung sisa path yang belum ada. Dipakai untuk
// memastikan path akhir tetap di dalam folder yang diizinkan walau ada
// symlink di tengah jalan (pemeriksaan leksikal saja tidak cukup:
// symlink di dalam proyek bisa menunjuk ke berkas host mana pun, dan
// tool file dijalankan proses server).
func resolvePath(p string) string {
	existing := p
	var rest []string
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return p
		}
		rest = append([]string{filepath.Base(existing)}, rest...)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return p
	}
	if len(rest) == 0 {
		return resolved
	}
	return filepath.Join(append([]string{resolved}, rest...)...)
}

// withinDir melaporkan apakah full, sesudah symlink diselesaikan, tetap
// berada di dalam dir (atau sama dengan dir).
func withinDir(dir, full string) bool {
	realDir := resolvePath(dir)
	realFull := resolvePath(full)
	return realFull == realDir || strings.HasPrefix(realFull, realDir+string(os.PathSeparator))
}

// projectPath memvalidasi path relatif agar tetap di dalam folder proyek.
func (a *App) projectPath(project, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", fmt.Errorf("path kosong")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return "", fmt.Errorf("path harus relatif terhadap folder proyek")
	}
	// Folder .git tidak boleh disentuh tool file: config dan hooks
	// di sana dieksekusi git sebagai user server pada perintah git
	// berikutnya.
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == ".git" {
			return "", fmt.Errorf("path di dalam folder .git tidak diizinkan")
		}
	}
	dir := a.projectDir(project)
	full := filepath.Join(dir, rel)
	if full != dir && !strings.HasPrefix(full, dir+string(os.PathSeparator)) {
		return "", fmt.Errorf("path keluar dari folder proyek")
	}
	if !withinDir(dir, full) {
		return "", fmt.Errorf("path keluar dari folder proyek")
	}
	return full, nil
}

// writeProjectFile menulis file proyek dengan izin yang bisa ditulis
// ulang oleh proses sandbox (user nobody).
func writeProjectFile(full string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(full), 0o777); err != nil {
		return err
	}
	_ = os.Chmod(filepath.Dir(full), 0o777)
	if err := os.WriteFile(full, content, 0o666); err != nil {
		return err
	}
	return os.Chmod(full, 0o666)
}

func mkdirProject(full string) error {
	if err := os.MkdirAll(full, 0o777); err != nil {
		return err
	}
	return os.Chmod(full, 0o777)
}

// projectRel mengembalikan path relatif (pemisah "/") dari folder proyek.
func projectRel(dir, full string) string {
	rel, err := filepath.Rel(dir, full)
	if err != nil {
		return full
	}
	return filepath.ToSlash(rel)
}

// walkProject menyusuri file proyek (melewati folder abaian) dan
// memanggil fn untuk tiap file; berhenti bila fn mengembalikan false
// atau batas entri tercapai.
func walkProject(dir string, maxEntries int, fn func(rel, full string, info os.FileInfo) bool) {
	count := 0
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != dir && projectIgnoreDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		// Symlink tidak diserahkan ke pemanggil: membaca lewat symlink
		// bisa keluar dari folder proyek (ekspor, snapshot, pindai).
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		count++
		if count > maxEntries {
			return filepath.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if !fn(projectRel(dir, path), path, info) {
			return filepath.SkipAll
		}
		return nil
	})
}

func isBinaryContent(raw []byte) bool {
	n := len(raw)
	if n > 512 {
		n = 512
	}
	return bytes.IndexByte(raw[:n], 0) >= 0
}

// --- Grup A: file & proyek ---

func (a *App) toolCreateProject(arg string) string {
	lines := splitArgLines(arg)
	if len(lines) < 2 {
		return "Error: format create_project — baris pertama nama proyek, baris kedua template (go, node, python, web)."
	}
	name := strings.ToLower(lines[0])
	template := strings.ToLower(lines[1])
	if !projectNamePattern.MatchString(name) {
		return "Error: nama proyek tidak valid (huruf kecil, angka, - dan _, maks 41 karakter)."
	}
	dir := a.projectDir(name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Sprintf("Error: proyek %q sudah ada.", name)
	}
	files := map[string]string{}
	switch template {
	case "go":
		files["go.mod"] = "module " + name + "\n\ngo 1.22\n"
		files["main.go"] = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"Halo dari " + name + "\")\n}\n"
		files["main_test.go"] = "package main\n\nimport \"testing\"\n\nfunc TestMain(t *testing.T) {\n\t// Tes awal: pastikan paket terkompilasi.\n}\n"
	case "node":
		files["package.json"] = "{\n  \"name\": \"" + name + "\",\n  \"version\": \"1.0.0\",\n  \"scripts\": {\n    \"start\": \"node index.js\",\n    \"test\": \"node --test\"\n  }\n}\n"
		files["index.js"] = "console.log('Halo dari " + name + "');\n"
		files["index.test.js"] = "const { test } = require('node:test');\nconst assert = require('node:assert');\n\ntest('awal', () => {\n  assert.strictEqual(1 + 1, 2);\n});\n"
	case "python":
		files["main.py"] = "def main():\n    print(\"Halo dari " + name + "\")\n\n\nif __name__ == \"__main__\":\n    main()\n"
		files["test_main.py"] = "import unittest\n\n\nclass TestAwal(unittest.TestCase):\n    def test_awal(self):\n        self.assertEqual(1 + 1, 2)\n\n\nif __name__ == \"__main__\":\n    unittest.main()\n"
	case "web":
		files["index.html"] = "<!doctype html>\n<html lang=\"id\">\n<head><meta charset=\"utf-8\"><title>" + name + "</title></head>\n<body><h1>Halo dari " + name + "</h1></body>\n</html>\n"
	default:
		return "Error: template harus go, node, python, atau web."
	}
	if _, err := a.ensureProject(name); err != nil {
		return "Error: " + err.Error()
	}
	var written []string
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := writeProjectFile(full, []byte(content)); err != nil {
			return "Error: gagal menulis file awal proyek."
		}
		written = append(written, rel)
	}
	slices.Sort(written)
	return fmt.Sprintf("Proyek %q dibuat dari template %s: %s. Pakai awalan \"project:%s\" pada tool proyek lain untuk bekerja di proyek ini.", name, template, strings.Join(written, ", "), name)
}

func (a *App) toolListTree(arg string) string {
	project, rest := parseProjectArg(arg)
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	// Baris opsional sesudah awalan proyek: subpath, lalu "limit:<n>".
	maxEntries := 500
	for _, line := range splitArgLines(rest) {
		if strings.HasPrefix(line, "limit:") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "limit:"))); err == nil && n > 0 {
				maxEntries = min(n, 2000)
			}
			continue
		}
		sub, err := a.projectPath(project, line)
		if err != nil {
			return "Error: " + err.Error()
		}
		dir = sub
	}
	var lines []string
	count := 0
	var walk func(path string, depth int)
	walk = func(path string, depth int) {
		if depth > 6 || count >= maxEntries {
			return
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		slices.SortFunc(entries, func(a, b os.DirEntry) int { return cmp.Compare(a.Name(), b.Name()) })
		for _, entry := range entries {
			if count >= maxEntries {
				return
			}
			count++
			indent := strings.Repeat("  ", depth)
			if entry.IsDir() {
				if projectIgnoreDirs[entry.Name()] {
					lines = append(lines, indent+entry.Name()+"/ (diabaikan)")
					continue
				}
				lines = append(lines, indent+entry.Name()+"/")
				walk(filepath.Join(path, entry.Name()), depth+1)
				continue
			}
			info, err := entry.Info()
			size := int64(0)
			if err == nil {
				size = info.Size()
			}
			lines = append(lines, fmt.Sprintf("%s%s (%d byte)", indent, entry.Name(), size))
		}
	}
	walk(dir, 0)
	if len(lines) == 0 {
		return fmt.Sprintf("Proyek %q kosong.", project)
	}
	header := fmt.Sprintf("Pohon proyek %q (%d entri):", project, count)
	return truncateToolResult(header + "\n" + strings.Join(lines, "\n"))
}

func (a *App) toolReadFileLines(arg string) string {
	project, rest := parseProjectArg(arg)
	lines := splitArgLines(rest)
	if len(lines) < 1 {
		return "Error: path file kosong. Contoh benar (JSON): {\"path\":\"main.py\",\"offset\":1,\"limit\":100}. Bentuk posisional: baris pertama path, baris kedua (opsional) baris awal, baris ketiga (opsional) baris akhir."
	}
	full, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	start, end := 1, 2000
	if len(lines) >= 2 {
		n, err := strconv.Atoi(lines[1])
		if err != nil || n == 0 {
			return fmt.Sprintf("Error: baris awal %q tidak valid; gunakan angka >= 1, mis. {\"path\":\"main.py\",\"offset\":1,\"limit\":100}.", lines[1])
		}
		start = n
		if start > 0 {
			end = start + 1999
		} else {
			end = -1
		}
	}
	if len(lines) >= 3 {
		n, err := strconv.Atoi(lines[2])
		if err != nil || (n != -1 && n < start) {
			return fmt.Sprintf("Error: baris akhir %q tidak valid; harus angka >= baris awal (%d).", lines[2], start)
		}
		end = n
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return fmt.Sprintf("Error: file %q tidak ditemukan di proyek %q. Lihat pohon proyek dengan list_tree atau cari file dengan find_files.", lines[0], project)
	}
	if isBinaryContent(raw) {
		return fmt.Sprintf("Error: file %q biner; read_file_lines hanya untuk teks.", lines[0])
	}
	all := strings.Split(string(raw), "\n")
	if start > len(all) {
		return fmt.Sprintf("Error: baris awal %d melebihi jumlah baris file (%d).", start, len(all))
	}
	start, end = windowRange(start, end, len(all))
	var out []string
	for i := start; i <= end; i++ {
		out = append(out, fmt.Sprintf("%d: %s", i, all[i-1]))
	}
	header := fmt.Sprintf("File %s (proyek %q) baris %d-%d dari %d:", lines[0], project, start, end, len(all))
	result := header + "\n" + strings.Join(out, "\n")
	if end < len(all) {
		result += fmt.Sprintf("\n…(lanjutkan dengan offset=%d untuk baris berikutnya)", end+1)
	}
	return truncateToolResult(result)
}

func (a *App) toolMoveFile(arg string) string {
	project, rest := parseProjectArg(arg)
	lines := splitArgLines(rest)
	if len(lines) < 2 {
		return "Error: format move_file — baris pertama path sumber, baris kedua path tujuan."
	}
	src, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	dst, err := a.projectPath(project, lines[1])
	if err != nil {
		return "Error: " + err.Error()
	}
	if _, err := os.Stat(src); err != nil {
		return "Error: file sumber tidak ditemukan."
	}
	if _, err := os.Stat(dst); err == nil {
		return "Error: file tujuan sudah ada; move_file tidak menimpa."
	}
	if err := mkdirProject(filepath.Dir(dst)); err != nil {
		return "Error: gagal membuat folder tujuan."
	}
	if err := os.Rename(src, dst); err != nil {
		return "Error: gagal memindahkan file."
	}
	return fmt.Sprintf("File dipindahkan: %s → %s.", lines[0], lines[1])
}

func (a *App) toolCopyFile(arg string) string {
	project, rest := parseProjectArg(arg)
	lines := splitArgLines(rest)
	if len(lines) < 2 {
		return "Error: format copy_file — baris pertama path sumber, baris kedua path tujuan."
	}
	src, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	dst, err := a.projectPath(project, lines[1])
	if err != nil {
		return "Error: " + err.Error()
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return "Error: file sumber tidak ditemukan."
	}
	if len(raw) > maxProjectFileBytes {
		return "Error: file sumber melebihi batas 1 MB."
	}
	if _, err := os.Stat(dst); err == nil {
		return "Error: file tujuan sudah ada; copy_file tidak menimpa."
	}
	if err := writeProjectFile(dst, raw); err != nil {
		return "Error: gagal menyalin file."
	}
	return fmt.Sprintf("File disalin: %s → %s (%d byte).", lines[0], lines[1], len(raw))
}

func (a *App) toolMkdir(arg string) string {
	project, rest := parseProjectArg(arg)
	lines := splitArgLines(rest)
	if len(lines) < 1 {
		return "Error: format mkdir — argumen: path folder."
	}
	full, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	if _, err := a.ensureProject(project); err != nil {
		return "Error: " + err.Error()
	}
	if err := mkdirProject(full); err != nil {
		return "Error: gagal membuat folder."
	}
	return fmt.Sprintf("Folder %s dibuat di proyek %q.", lines[0], project)
}

// parseSearchDirectives memisahkan pola pencarian (baris pertama) dari
// baris direktif opsional gaya OpenCode: "path:", "include:",
// "literal:true", "caseSensitive:false" (alias "case:false" gaya
// oh-my-pi), "limit:<n>", "skip:<n>".
func parseSearchDirectives(rest string) (pattern, pathFilter, include string, literal, caseInsensitive bool, limit, skip int) {
	limit = 100
	lines := strings.Split(rest, "\n")
	if len(lines) == 0 {
		return "", "", "", false, false, limit, 0
	}
	pattern = strings.TrimSpace(lines[0])
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "path:"):
			pathFilter = strings.TrimSpace(strings.TrimPrefix(line, "path:"))
		case strings.HasPrefix(line, "include:"):
			include = strings.TrimSpace(strings.TrimPrefix(line, "include:"))
		case line == "literal:true":
			literal = true
		case line == "caseSensitive:false" || line == "case:false":
			caseInsensitive = true
		case strings.HasPrefix(line, "limit:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "limit:"))); err == nil && n > 0 {
				limit = n
			}
		case strings.HasPrefix(line, "skip:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "skip:"))); err == nil && n > 0 {
				skip = n
			}
		}
	}
	if limit > 500 {
		limit = 500
	}
	return pattern, pathFilter, include, literal, caseInsensitive, limit, skip
}

func (a *App) toolSearchCode(arg string) string {
	project, rest := parseProjectArg(arg)
	pattern, pathFilter, include, literal, caseInsensitive, limit, skip := parseSearchDirectives(rest)
	if pattern == "" {
		return "Error: pola pencarian kosong. Contoh benar (JSON): {\"pattern\":\"func main\",\"include\":\"**/*.go\"}."
	}
	expr := pattern
	if literal {
		expr = regexp.QuoteMeta(pattern)
	}
	if caseInsensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return fmt.Sprintf("Error: pola regex %q tidak valid: %s. Perbaiki polanya, atau kirim literal:true untuk pencarian teks persis.", pattern, err.Error())
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	var out []string
	matches := 0
	seen := 0
	truncated := false
	walkProject(dir, 5000, func(rel, full string, info os.FileInfo) bool {
		if matches >= limit {
			return false
		}
		if pathFilter != "" && rel != pathFilter && !strings.HasPrefix(rel, strings.TrimSuffix(pathFilter, "/")+"/") {
			return true
		}
		if include != "" && !matchGlob(include, rel) {
			return true
		}
		if info.Size() > maxProjectFileBytes {
			return true
		}
		raw, err := os.ReadFile(full)
		if err != nil || isBinaryContent(raw) {
			return true
		}
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			if !re.MatchString(line) {
				continue
			}
			seen++
			if seen <= skip {
				continue
			}
			if matches >= limit {
				truncated = true
				break
			}
			matches++
			for c := i - 2; c <= i+2; c++ {
				if c < 0 || c >= len(lines) {
					continue
				}
				marker := " "
				if c == i {
					marker = ">"
				}
				// Pratinjau baris dibatasi 2000 karakter (pola
				// MAX_LINE_CHARS OpenCode).
				out = append(out, fmt.Sprintf("%s %s:%d: %s", marker, rel, c+1, truncateRunes(lines[c], 2000)))
			}
			out = append(out, "--")
		}
		return !truncated
	})
	if matches == 0 {
		return fmt.Sprintf("Tidak ada hasil untuk %q di proyek %q. Coba pola yang lebih longgar, literal:true untuk teks persis, atau periksa daftar file dengan find_files.", pattern, project)
	}
	result := fmt.Sprintf("%d hasil untuk %q di proyek %q:\n%s", matches, pattern, project, strings.Join(out, "\n"))
	if truncated {
		result += fmt.Sprintf("\n(Hasil dipotong: menampilkan %d hasil pertama. Gunakan path atau pola yang lebih spesifik, atau skip untuk halaman berikutnya.)", matches)
	}
	return truncateToolResult(result)
}

// matchGlob mencocokkan pola glob dengan dukungan segmen "**".
func matchGlob(pattern, name string) bool {
	patSegs := strings.Split(pattern, "/")
	nameSegs := strings.Split(name, "/")
	var match func(pi, ni int) bool
	match = func(pi, ni int) bool {
		for pi < len(patSegs) {
			if patSegs[pi] == "**" {
				if pi == len(patSegs)-1 {
					return true
				}
				for skip := ni; skip <= len(nameSegs); skip++ {
					if match(pi+1, skip) {
						return true
					}
				}
				return false
			}
			if ni >= len(nameSegs) {
				return false
			}
			ok, err := filepath.Match(patSegs[pi], nameSegs[ni])
			if err != nil || !ok {
				return false
			}
			pi++
			ni++
		}
		return ni == len(nameSegs)
	}
	return match(0, 0)
}

func (a *App) toolFindFiles(arg string) string {
	project, rest := parseProjectArg(arg)
	// Baris pertama pola glob; baris direktif opsional "path:"/"limit:".
	lines := strings.Split(rest, "\n")
	pattern := ""
	if len(lines) > 0 {
		pattern = strings.TrimSpace(lines[0])
	}
	if pattern == "" {
		return "Error: pola glob kosong. Contoh benar (JSON): {\"pattern\":\"**/*.py\"}."
	}
	pathFilter := ""
	limit := 200
	hidden := false
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "path:"):
			pathFilter = strings.TrimSpace(strings.TrimPrefix(line, "path:"))
		case line == "hidden:true":
			hidden = true
		case strings.HasPrefix(line, "limit:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "limit:"))); err == nil && n > 0 {
				limit = n
			}
		}
	}
	if limit > 1000 {
		limit = 1000
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	// File tersembunyi (segmen path berawalan ".") dilewati kecuali
	// hidden:true atau pola sendiri menyebut segmen tersembunyi
	// (pola glob OpenCode; oh-my-pi memakai bawaan true — di sini
	// dipilih bawaan false yang lebih aman).
	patternHasHidden := false
	for _, seg := range strings.Split(pattern, "/") {
		if strings.HasPrefix(seg, ".") && seg != "." && seg != ".." {
			patternHasHidden = true
		}
	}
	var found []string
	total := 0
	walkProject(dir, 5000, func(rel, full string, info os.FileInfo) bool {
		if pathFilter != "" && !strings.HasPrefix(rel, strings.TrimSuffix(pathFilter, "/")+"/") {
			return true
		}
		if !hidden && !patternHasHidden {
			for _, seg := range strings.Split(rel, "/") {
				if strings.HasPrefix(seg, ".") {
					return true
				}
			}
		}
		if matchGlob(pattern, rel) {
			total++
			if len(found) < limit {
				found = append(found, rel)
			}
		}
		return true
	})
	if len(found) == 0 {
		return fmt.Sprintf("Tidak ada file cocok dengan %q di proyek %q. Coba pola lebih longgar, mis. \"**/*\", atau lihat list_tree.", pattern, project)
	}
	slices.Sort(found)
	result := fmt.Sprintf("%d file cocok dengan %q di proyek %q:\n%s", len(found), pattern, project, strings.Join(found, "\n"))
	if total > len(found) {
		result += fmt.Sprintf("\n(Hasil dipotong: menampilkan %d dari %d hasil. Gunakan pola atau path yang lebih spesifik.)", len(found), total)
	}
	return truncateToolResult(result)
}
