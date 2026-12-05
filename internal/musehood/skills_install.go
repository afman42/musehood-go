package musehood

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Pemasangan skill dari URL (fitur 23). Tiga jalur:
//   - URL https ke file SKILL.md langsung (maks 200 KB, penjaga SSRF).
//   - URL repo git https: clone dangkal ke folder sementara, cari
//     SKILL.md di root atau satu subfolder, salin ke folder skill lokal.
//   - URL arsip .zip/.tar/.tar.gz/.tgz https (maks 5 MB): ekstrak dengan
//     penolakan path traversal dan tautan simbolik, cari SKILL.md di root
//     atau satu subfolder, salin SKILL.md + file pendamping di foldernya.
//
// Kedua fungsi di bawah adalah variabel agar tes bisa mengarahkannya ke
// server lokal; jalur produksi selalu https + penjaga SSRF.

var skillFetchURL = func(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return nil, problem(400, "URL skill harus berupa URL HTTPS yang valid.")
	}
	if err := checkPublicURL(ctx, rawURL); err != nil {
		return nil, problem(400, "URL skill ditolak penjaga SSRF.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "musehood-go/1.0")
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: checkRedirectPublic}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, problem(502, "Server skill menjawab HTTP "+resp.Status+".")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 200*1024+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 200*1024 {
		return nil, problem(400, "File SKILL.md melebihi batas 200 KB.")
	}
	return raw, nil
}

const maxSkillArchiveBytes = 5 << 20 // 5 MB
const maxSkillArchiveFiles = 200

// skillFetchArchive mengambil arsip skill lewat HTTPS dengan penjaga SSRF
// yang sama seperti skillFetchURL. Var agar tes bisa menukarnya.
var skillFetchArchive = func(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return nil, problem(400, "URL arsip skill harus berupa URL HTTPS yang valid.")
	}
	if err := checkPublicURL(ctx, rawURL); err != nil {
		return nil, problem(400, "URL arsip skill ditolak penjaga SSRF.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "musehood-go/1.0")
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: checkRedirectPublic}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, problem(502, "Server arsip skill menjawab HTTP "+resp.Status+".")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSkillArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxSkillArchiveBytes {
		return nil, problem(400, "Arsip skill melebihi batas 5 MB.")
	}
	return raw, nil
}

var skillGitClone = func(ctx context.Context, rawURL, dir string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return problem(400, "URL repo skill harus berupa URL HTTPS yang valid.")
	}
	if err := checkPublicURL(ctx, rawURL); err != nil {
		return problem(400, "URL repo skill ditolak penjaga SSRF.")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append(append([]string{}, gitHardeningArgs()...), "clone", "--depth", "1", rawURL, dir)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if err := cmd.Run(); err != nil {
		return problem(502, "git clone repo skill gagal.")
	}
	return nil
}

var skillNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// installSkill memasang skill dari URL dan mengembalikan namanya.
func (a *App) installSkill(ctx context.Context, rawURL string, overwrite bool) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", problem(400, "URL skill wajib diisi.")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return "", problem(400, "URL skill tidak valid.")
	}

	var content []byte
	var extraFiles map[string][]byte
	fallback := ""
	lowerPath := strings.ToLower(u.Path)
	isZip := strings.HasSuffix(lowerPath, ".zip")
	isTar := strings.HasSuffix(lowerPath, ".tar") || strings.HasSuffix(lowerPath, ".tar.gz") || strings.HasSuffix(lowerPath, ".tgz")
	if isZip || isTar {
		raw, err := skillFetchArchive(ctx, rawURL)
		if err != nil {
			return "", err
		}
		content, extraFiles, fallback, err = extractSkillArchive(raw, isZip)
		if err != nil {
			return "", err
		}
		if len(content) > 200*1024 {
			return "", problem(400, "File SKILL.md melebihi batas 200 KB.")
		}
	} else if strings.HasSuffix(lowerPath, ".md") {
		raw, err := skillFetchURL(ctx, rawURL)
		if err != nil {
			return "", err
		}
		content = raw
		fallback = strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	} else {
		tmp, err := os.MkdirTemp(a.dir, "skill-clone-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		if err := skillGitClone(ctx, rawURL, tmp); err != nil {
			return "", err
		}
		found := findSkillFile(tmp)
		if found == "" {
			return "", problem(400, "SKILL.md tidak ditemukan di repo tersebut.")
		}
		raw, err := os.ReadFile(found)
		if err != nil {
			return "", err
		}
		if len(raw) > 200*1024 {
			return "", problem(400, "File SKILL.md melebihi batas 200 KB.")
		}
		content = raw
		fallback = strings.TrimSuffix(path.Base(u.Path), ".git")
	}

	def := parseSkill(fallback, string(content))
	name := strings.ToLower(strings.TrimSpace(def.Name))
	if !skillNamePattern.MatchString(name) {
		return "", problem(400, "Nama skill tidak valid; gunakan huruf kecil, angka, tanda hubung, atau garis bawah.")
	}

	skillsDir := filepath.Join(a.dir, "skills")
	target := filepath.Join(skillsDir, name)
	_, dirErr := os.Stat(target)
	_, fileErr := os.Stat(filepath.Join(skillsDir, name+".md"))
	if (dirErr == nil || fileErr == nil) && !overwrite {
		return "", problem(409, "Skill "+name+" sudah ada. Aktifkan timpa untuk menggantinya.")
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), content, 0o600); err != nil {
		return "", err
	}
	for rel, data := range extraFiles {
		dest := filepath.Join(target, filepath.FromSlash(rel))
		if !strings.HasPrefix(dest, target+string(os.PathSeparator)) {
			return "", problem(400, "Arsip skill berisi jalur file yang tidak aman.")
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(dest, data, 0o600); err != nil {
			return "", err
		}
	}
	a.skillsMu.Lock()
	a.skillsCacheAt = time.Time{}
	a.skillsMu.Unlock()
	return name, nil
}

// findSkillFile mencari SKILL.md di root folder clone atau satu tingkat
// subfolder.
func findSkillFile(root string) string {
	if candidate := filepath.Join(root, "SKILL.md"); fileExists(candidate) {
		return candidate
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if candidate := filepath.Join(root, entry.Name(), "SKILL.md"); fileExists(candidate) {
			return candidate
		}
	}
	return ""
}

func fileExists(name string) bool {
	info, err := os.Stat(name)
	return err == nil && !info.IsDir()
}

// extractSkillArchive membaca arsip zip atau tar (boleh gzip), menolak
// entri yang keluar folder (path traversal) atau berupa tautan, lalu
// mengembalikan isi SKILL.md (di root atau satu subfolder), file
// pendamping di folder yang sama (kunci = jalur relatif dari folder
// skill), dan nama cadangan dari nama folder.
func extractSkillArchive(data []byte, isZip bool) ([]byte, map[string][]byte, string, error) {
	entries := map[string][]byte{}
	var order []string
	total := 0
	add := func(name string, content []byte) error {
		clean := path.Clean(name)
		if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || path.IsAbs(clean) {
			return problem(400, "Arsip skill berisi jalur file yang tidak aman.")
		}
		if len(entries) >= maxSkillArchiveFiles {
			return problem(400, "Arsip skill berisi terlalu banyak file.")
		}
		// Batas per file saja tidak cukup: 200 file x 5 MB hasil
		// dekompresi dari arsip 5 MB bisa menghabiskan memori.
		total += len(content)
		if total > maxSkillArchiveBytes {
			return problem(400, "Arsip skill terlalu besar sesudah diekstrak.")
		}
		entries[clean] = content
		order = append(order, clean)
		return nil
	}
	if isZip {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, nil, "", problem(400, "Arsip zip skill tidak valid.")
		}
		for _, file := range zr.File {
			if file.FileInfo().IsDir() {
				continue
			}
			if file.Mode()&os.ModeSymlink != 0 {
				return nil, nil, "", problem(400, "Arsip skill berisi tautan simbolik yang ditolak.")
			}
			rc, err := file.Open()
			if err != nil {
				return nil, nil, "", err
			}
			content, err := io.ReadAll(io.LimitReader(rc, maxSkillArchiveBytes))
			rc.Close()
			if err != nil {
				return nil, nil, "", err
			}
			if err := add(file.Name, content); err != nil {
				return nil, nil, "", err
			}
		}
	} else {
		var reader io.Reader = bytes.NewReader(data)
		if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
			gz, err := gzip.NewReader(reader)
			if err != nil {
				return nil, nil, "", problem(400, "Arsip tar.gz skill tidak valid.")
			}
			defer gz.Close()
			reader = gz
		}
		tr := tar.NewReader(reader)
		for {
			header, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, nil, "", problem(400, "Arsip tar skill tidak valid.")
			}
			if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink {
				return nil, nil, "", problem(400, "Arsip skill berisi tautan yang ditolak.")
			}
			if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
				continue
			}
			content, err := io.ReadAll(io.LimitReader(tr, maxSkillArchiveBytes))
			if err != nil {
				return nil, nil, "", err
			}
			if err := add(header.Name, content); err != nil {
				return nil, nil, "", err
			}
		}
	}
	// Cari SKILL.md di root, lalu di satu subfolder (urutan entri arsip).
	skillPath := ""
	if _, ok := entries["SKILL.md"]; ok {
		skillPath = "SKILL.md"
	} else {
		for _, name := range order {
			if strings.Count(name, "/") == 1 && path.Base(name) == "SKILL.md" {
				skillPath = name
				break
			}
		}
	}
	if skillPath == "" {
		return nil, nil, "", problem(400, "SKILL.md tidak ditemukan di arsip tersebut.")
	}
	prefix := ""
	fallback := ""
	if dir := path.Dir(skillPath); dir != "." {
		prefix = dir + "/"
		fallback = dir
	}
	content := entries[skillPath]
	if len(strings.TrimSpace(string(content))) == 0 {
		return nil, nil, "", problem(400, "File SKILL.md di arsip kosong.")
	}
	extra := map[string][]byte{}
	for _, name := range order {
		if name == skillPath || !strings.HasPrefix(name, prefix) {
			continue
		}
		extra[strings.TrimPrefix(name, prefix)] = entries[name]
	}
	return content, extra, fallback, nil
}
