package musehood

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (a *App) toolListFiles() string {
	entries, err := os.ReadDir(a.sandboxDir())
	if err != nil {
		return "Folder kerja kosong."
	}
	var lines []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s (%d byte)", entry.Name(), info.Size()))
	}
	if len(lines) == 0 {
		return "Folder kerja kosong."
	}
	slices.Sort(lines)
	return truncateToolResult(strings.Join(lines, "\n"))
}

// fileToolTarget menentukan apakah argumen file tool menunjuk file
// proyek (awalan "project:<nama>" atau path mengandung "/") atau file
// folder kerja (nama file saja, perilaku lama).
func fileToolTarget(arg string) (project string, isProject bool, rest string) {
	project, rest = parseProjectArg(arg)
	if strings.HasPrefix(strings.TrimSpace(arg), "project:") {
		return project, true, rest
	}
	first, _, _ := strings.Cut(rest, "\n")
	if strings.Contains(strings.TrimSpace(first), "/") {
		return project, true, rest
	}
	return project, false, rest
}

func (a *App) toolReadFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	lines := splitArgLines(rest)
	if len(lines) == 0 {
		return "Error: path file kosong. Contoh benar: {\"path\":\"main.py\"} atau nama file saja untuk folder kerja."
	}
	if !isProject {
		full, err := a.sandboxPath(lines[0])
		if err != nil {
			return "Error: " + err.Error()
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return fmt.Sprintf("Error: file %q tidak ditemukan di folder kerja. Daftar isi folder dengan list_files, atau baca file proyek dengan awalan project:<nama>.", lines[0])
		}
		return truncateToolResult(string(raw))
	}
	// Mode proyek: keluaran bernomor baris dengan offset/limit
	// (pola read OpenCode/oh-my-pi), maks 2000 baris per panggilan.
	// Direktori dibaca sebagai daftar entri (pola read OpenCode).
	full, err := a.projectPath(project, lines[0])
	if err != nil {
		return "Error: " + err.Error()
	}
	start, end := 1, 2000
	if len(lines) >= 2 {
		if n, err := strconv.Atoi(lines[1]); err == nil && n != 0 {
			start = n
		}
	}
	if len(lines) >= 3 {
		if n, err := strconv.Atoi(lines[2]); err == nil && (n == -1 || n >= start) {
			end = n
		}
	}
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			return fmt.Sprintf("Error: direktori %q tidak dapat dibaca.", lines[0])
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		slices.Sort(names)
		if len(names) == 0 {
			return fmt.Sprintf("Direktori %s (proyek %q) kosong.", lines[0], project)
		}
		lo, hi := windowRange(start, end, len(names))
		header := fmt.Sprintf("Direktori %s (proyek %q) entri %d-%d dari %d:", lines[0], project, lo, hi, len(names))
		result := header + "\n" + strings.Join(names[max(0, lo-1):hi], "\n")
		if hi < len(names) {
			result += fmt.Sprintf("\n…(lanjutkan dengan offset=%d untuk entri berikutnya)", hi+1)
		}
		return truncateToolResult(result)
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return fmt.Sprintf("Error: file %q tidak ditemukan di proyek %q. Lihat pohon proyek dengan list_tree atau cari file dengan find_files.", lines[0], project)
	}
	if isBinaryContent(raw) {
		return fmt.Sprintf("Error: file %q biner; read_file hanya untuk teks.", lines[0])
	}
	all := strings.Split(string(raw), "\n")
	if start < 0 {
		start = len(all) + start + 1
	}
	if start < 1 {
		start = 1
	}
	if start > len(all) {
		return fmt.Sprintf("Error: offset %d melebihi jumlah baris file (%d).", start, len(all))
	}
	if end == -1 || end > len(all) {
		end = len(all)
	}
	if end-start+1 > 2000 {
		end = start + 1999
	}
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

func (a *App) toolWriteFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, content, _ := strings.Cut(rest, "\n")
	name = strings.TrimSpace(name)
	if isProject {
		if len(content) > maxProjectFileBytes {
			return "Error: isi file terlalu besar (maks 1 MB per file proyek)."
		}
		full, err := a.projectPath(project, name)
		if err != nil {
			return "Error: " + err.Error()
		}
		if _, err := a.ensureProject(project); err != nil {
			return "Error: " + err.Error()
		}
		if err := writeProjectFile(full, []byte(content)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("File %s tersimpan di proyek %q (%d byte).", name, project, len(content))
	}
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: " + err.Error()
	}
	if len(content) > maxSandboxFileBytes {
		return "Error: isi file terlalu besar (maks 100 KB)."
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("File %s tersimpan (%d byte).", filepath.Base(full), len(content))
}

func (a *App) toolAppendFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, content, _ := strings.Cut(rest, "\n")
	name = strings.TrimSpace(name)
	if isProject {
		full, err := a.projectPath(project, name)
		if err != nil {
			return "Error: " + err.Error()
		}
		if _, err := a.ensureProject(project); err != nil {
			return "Error: " + err.Error()
		}
		existing, _ := os.ReadFile(full)
		if len(existing)+len(content) > maxProjectFileBytes {
			return "Error: isi file akan melebihi batas 1 MB per file proyek."
		}
		if err := writeProjectFile(full, append(existing, content...)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("Teks ditambahkan ke %s di proyek %q (sekarang %d byte).", name, project, len(existing)+len(content))
	}
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: " + err.Error()
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	existing, _ := os.ReadFile(full)
	if len(existing)+len(content) > maxSandboxFileBytes {
		return "Error: isi file akan melebihi batas 100 KB."
	}
	file, err := os.OpenFile(full, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "Error: gagal membuka file."
	}
	defer file.Close()
	if _, err := file.WriteString(content); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("Teks ditambahkan ke %s (sekarang %d byte).", filepath.Base(full), len(existing)+len(content))
}

// editLineReplacer menormalkan kutip melengkung, tanda hubung, dan
// spasi Unicode ke bentuk ASCII untuk pencocokan fuzzy edit_file
// (pola Pi/oh-my-pi). Dibangun sekali di level paket: applyTextEdit
// memanggilnya per baris.
var editLineReplacer = strings.NewReplacer(
	"\u201c", "\"", "\u201d", "\"", "\u2018", "'", "\u2019", "'",
	"\u2013", "-", "\u2014", "-", "\u2212", "-",
	"\u00a0", " ", "\u2009", " ", "\u202f", " ",
)

// normalizeEditLine menormalkan satu baris untuk pencocokan fuzzy
// edit: spasi akhir baris dibuang, tanda kutip melengkung dan dash
// Unicode disamakan dengan ASCII.
func normalizeEditLine(line string) string {
	return editLineReplacer.Replace(strings.TrimRight(line, " \t\r"))
}

// applyTextEdit mengganti oldText dengan newText di content mengikuti
// pola edit OpenCode/Pi: cocok persis lebih dulu; bila tidak ada, coba
// pencocokan per baris yang dinormalkan; oldText harus unik kecuali
// replaceAll. Mengembalikan isi baru, jumlah penggantian, dan pesan
// error yang mengarahkan perbaikan (kosong = sukses).
//
// Akhir baris file dipertahankan (pola OpenCode): bila file memakai
// CRLF, pencocokan dilakukan pada tampilan LF lalu hasil dikembalikan
// ke CRLF. Bila oldText tidak ditemukan, pesan error menyertakan
// petunjuk "sudah diterapkan" (newText sudah ada di file) atau baris
// terdekat di file agar model bisa memperbaiki oldString-nya.
func applyTextEdit(content, oldText, newText string, replaceAll bool) (string, int, string) {
	crlf := strings.Contains(content, "\r\n") && !strings.Contains(oldText, "\r\n")
	work := content
	if crlf {
		work = strings.ReplaceAll(content, "\r\n", "\n")
	}
	updated, count, errMsg := applyTextEditLF(work, oldText, newText, replaceAll)
	if errMsg != "" {
		if strings.Contains(errMsg, "tidak ditemukan") {
			errMsg += editNotFoundHint(work, oldText, newText)
		}
		return "", 0, errMsg
	}
	if crlf {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	return updated, count, ""
}

// editNotFoundHint menyusun petunjuk tambahan untuk edit yang gagal
// karena oldString tidak ditemukan (pola OpenCode): bila newString
// sudah ada di file, edit mungkin sudah diterapkan; selain itu
// tampilkan baris-baris terdekat dengan baris pertama oldString.
func editNotFoundHint(content, oldText, newText string) string {
	if newText != "" && strings.Contains(content, newText) {
		return " newString sudah ada di file, jadi edit ini mungkin sudah diterapkan."
	}
	firstOld := normalizeEditLine(strings.Split(strings.Trim(oldText, "\n"), "\n")[0])
	if firstOld == "" {
		return ""
	}
	lines := strings.Split(content, "\n")
	best, bestScore := -1, 0.0
	for i, line := range lines {
		norm := normalizeEditLine(line)
		if norm == "" {
			continue
		}
		// Skor: rasio awalan bersama terhadap baris terpanjang.
		common := 0
		for common < len(norm) && common < len(firstOld) && norm[common] == firstOld[common] {
			common++
		}
		score := float64(common) / float64(max(len(norm), len(firstOld)))
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 || bestScore < 0.4 {
		return ""
	}
	start := max(0, best-2)
	end := min(len(lines), best+10)
	var shown []string
	for i := start; i < end && len(shown) < 12; i++ {
		shown = append(shown, fmt.Sprintf("%d: %s", i+1, truncateRunes(lines[i], 200)))
	}
	return " Baris terdekat di file:\n" + strings.Join(shown, "\n")
}

func applyTextEditLF(content, oldText, newText string, replaceAll bool) (string, int, string) {
	if oldText == "" {
		return "", 0, "teks lama (oldString) kosong"
	}
	if oldText == newText {
		return "", 0, "oldString dan newString sama; tidak ada perubahan"
	}
	count := strings.Count(content, oldText)
	if count > 0 {
		if count > 1 && !replaceAll {
			return "", 0, fmt.Sprintf("oldString ditemukan %d kali sehingga ambigu; tambahkan konteks unik di sekitarnya agar cocok tepat satu kali, atau kirim replaceAll:true untuk mengganti semuanya", count)
		}
		if replaceAll {
			return strings.ReplaceAll(content, oldText, newText), count, ""
		}
		return strings.Replace(content, oldText, newText, 1), 1, ""
	}
	// Pencocokan fuzzy per baris.
	contentLines := strings.Split(content, "\n")
	oldLines := strings.Split(strings.Trim(oldText, "\n"), "\n")
	normOld := make([]string, len(oldLines))
	for i, l := range oldLines {
		normOld[i] = normalizeEditLine(l)
	}
	var starts []int
	for i := 0; i+len(normOld) <= len(contentLines); i++ {
		match := true
		for j := range normOld {
			if normalizeEditLine(contentLines[i+j]) != normOld[j] {
				match = false
				break
			}
		}
		if match {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return "", 0, "oldString tidak ditemukan di file; baca dulu isi file dengan read_file lalu salin teks persisnya (termasuk indentasi) sebagai oldString"
	}
	if len(starts) > 1 && !replaceAll {
		return "", 0, fmt.Sprintf("oldString cocok di %d tempat (sesudah normalisasi spasi/kutip) sehingga ambigu; tambahkan konteks unik atau kirim replaceAll:true", len(starts))
	}
	newLines := strings.Split(newText, "\n")
	// Terapkan dari belakang agar indeks awal tidak bergeser.
	for k := len(starts) - 1; k >= 0; k-- {
		s := starts[k]
		merged := make([]string, 0, len(contentLines)-len(normOld)+len(newLines))
		merged = append(merged, contentLines[:s]...)
		merged = append(merged, newLines...)
		merged = append(merged, contentLines[s+len(normOld):]...)
		contentLines = merged
	}
	return strings.Join(contentLines, "\n"), len(starts), ""
}

func (a *App) toolEditFile(arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name, body, found := strings.Cut(rest, "\n")
	if !found {
		return "Error: format edit_file tidak lengkap. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}. Bentuk posisional: baris pertama path, lalu <<<OLD>>>, teks lama, <<<NEW>>>, teks baru."
	}
	name = strings.TrimSpace(name)
	replaceAll := false
	if strings.HasPrefix(strings.TrimSpace(body), "<<<REPLACE_ALL>>>") {
		replaceAll = true
		body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "<<<REPLACE_ALL>>>"))
	}
	oldPart, newPart, found := strings.Cut(body, "<<<NEW>>>")
	if !found {
		return "Error: penanda <<<NEW>>> tidak ditemukan. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}."
	}
	oldText := strings.TrimPrefix(strings.TrimSpace(oldPart), "<<<OLD>>>")
	oldText = strings.Trim(oldText, "\n")
	newText := strings.Trim(newPart, "\n")
	if oldText == "" {
		return "Error: teks lama (oldString) kosong. Contoh benar (JSON): {\"path\":\"main.py\",\"oldString\":\"teks lama\",\"newString\":\"teks baru\"}."
	}
	var full string
	var err error
	limit := maxSandboxFileBytes
	if isProject {
		full, err = a.projectPath(project, name)
		limit = maxProjectFileBytes
	} else {
		full, err = a.sandboxPath(name)
	}
	if err != nil {
		return "Error: " + err.Error()
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		if isProject {
			return fmt.Sprintf("Error: file %q tidak ditemukan di proyek %q. Lihat pohon proyek dengan list_tree.", name, project)
		}
		return fmt.Sprintf("Error: file %q tidak ditemukan di folder kerja. Daftar isi folder dengan list_files.", name)
	}
	updated, count, errMsg := applyTextEdit(string(raw), oldText, newText, replaceAll)
	if errMsg != "" {
		return "Error: " + errMsg + "."
	}
	if len(updated) > limit {
		return fmt.Sprintf("Error: isi file akan melebihi batas %d KB.", limit/1024)
	}
	if isProject {
		if err := writeProjectFile(full, []byte(updated)); err != nil {
			return "Error: gagal menulis file proyek."
		}
		return fmt.Sprintf("File %s di proyek %q diubah (%d penggantian, sekarang %d byte).", name, project, count, len(updated))
	}
	if err := os.WriteFile(full, []byte(updated), 0o644); err != nil {
		return "Error: gagal menulis file."
	}
	return fmt.Sprintf("File %s diubah (%d penggantian, sekarang %d byte).", filepath.Base(full), count, len(updated))
}

func (a *App) toolDeleteFile(ctx context.Context, s seat, arg string) string {
	project, isProject, rest := fileToolTarget(arg)
	name := strings.TrimSpace(rest)
	var full string
	var err error
	if isProject {
		full, err = a.projectPath(project, name)
	} else {
		full, err = a.sandboxPath(name)
	}
	if err != nil {
		return "Error: " + err.Error()
	}
	info, err := os.Stat(full)
	if err != nil {
		return "Error: file tidak ditemukan."
	}
	if info.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			return "Error: gagal membaca folder."
		}
		if len(entries) > 0 {
			return fmt.Sprintf("Error: folder %s tidak kosong (%d entri); hapus isinya dulu, baru foldernya.", filepath.Base(full), len(entries))
		}
	}
	if !a.requestApproval(ctx, s, "delete", "", filepath.Base(full)) {
		return fmt.Sprintf("File TIDAK dihapus: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
	}
	if err := os.Remove(full); err != nil {
		return "Error: gagal menghapus file."
	}
	if isProject {
		return fmt.Sprintf("File %s terhapus dari proyek %q.", name, project)
	}
	return fmt.Sprintf("File %s terhapus.", filepath.Base(full))
}
