package musehood

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Panel Git untuk UI (fitur Git UI): daftar proyek, status, diff,
// stage, commit, log. Operasi baca bebas; stage dan commit mengikuti
// kebijakan tool git_commit (deny menolak), dan commit selalu lewat
// persetujuan pemilik yang sama seperti tool git_commit kursi.

type gitFileStatus struct {
	Path   string `json:"path"`
	Code   string `json:"code"`
	Staged bool   `json:"staged"`
}

type gitCommitEntry struct {
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Time    string `json:"time"`
}

func (a *App) gitUI(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	switch r.URL.Path {
	case "/api/git/projects":
		return a.gitProjects(r.Context())
	case "/api/git/status":
		return a.gitStatus(r.Context(), r.URL.Query().Get("project"))
	case "/api/git/diff":
		return a.gitDiff(r.Context(), r.URL.Query().Get("project"), r.URL.Query().Get("file"))
	case "/api/git/log":
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return a.gitLog(r.Context(), r.URL.Query().Get("project"), limit)
	case "/api/git/stage":
		var body struct {
			Project string   `json:"project"`
			Files   []string `json:"files"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.gitStage(r.Context(), body.Project, body.Files)
	case "/api/git/commit":
		var body struct {
			Project string `json:"project"`
			Message string `json:"message"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.gitCommitUI(r.Context(), body.Project, body.Message)
	}
	return 0, nil, problem(404, "Endpoint Git tidak ditemukan.")
}

// gitProjectDir memvalidasi nama proyek dan memastikan folder + repo git
// ada (setara tool kursi).
func (a *App) gitProjectDir(ctx context.Context, project string) (string, string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = defaultProjectName
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "", "", problem(400, err.Error())
	}
	if err := a.ensureProjectGit(ctx, dir); err != nil {
		return "", "", problem(500, "gagal menginisialisasi git proyek")
	}
	return project, dir, nil
}

func (a *App) gitBranch(ctx context.Context, dir string) string {
	out, err := a.runProjectGit(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (a *App) gitProjects(ctx context.Context) (int, json.RawMessage, error) {
	names := []string{defaultProjectName}
	entries, _ := os.ReadDir(a.projectsDir())
	for _, entry := range entries {
		if entry.IsDir() && projectNamePattern.MatchString(entry.Name()) && entry.Name() != defaultProjectName {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	projects := make([]map[string]any, 0, len(names))
	for _, name := range names {
		dir := a.projectDir(name)
		branch := ""
		changes := 0
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			branch = a.gitBranch(ctx, dir)
			if status, err := a.runProjectGit(ctx, dir, "status", "--porcelain"); err == nil {
				for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
					if strings.TrimSpace(line) != "" {
						changes++
					}
				}
			}
		}
		projects = append(projects, map[string]any{"name": name, "branch": branch, "changes": changes})
	}
	return 200, mustJSON(map[string]any{"projects": projects}), nil
}

// gitStatusFiles mengurai `git status --porcelain -z` menjadi daftar file.
func (a *App) gitStatusFiles(ctx context.Context, dir string) ([]gitFileStatus, error) {
	out, err := a.runProjectGit(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, problem(500, "git status gagal: "+strings.TrimSpace(out))
	}
	files := []gitFileStatus{}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			continue
		}
		code := entry[:2]
		name := entry[3:]
		// Entri rename/copy membawa path asal sebagai field berikutnya.
		if (code[0] == 'R' || code[0] == 'C') && i+1 < len(fields) {
			i++
		}
		files = append(files, gitFileStatus{
			Path:   name,
			Code:   code,
			Staged: code != "??" && code[0] != ' ' && code[0] != '?',
		})
	}
	return files, nil
}

func (a *App) gitStatus(ctx context.Context, project string) (int, json.RawMessage, error) {
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	files, err := a.gitStatusFiles(ctx, dir)
	if err != nil {
		return 0, nil, err
	}
	return 200, mustJSON(map[string]any{"project": project, "branch": a.gitBranch(ctx, dir), "files": files}), nil
}

func validGitFilePath(file string) bool {
	if file == "" || filepath.IsAbs(file) || strings.HasPrefix(file, "-") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(file), "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func (a *App) gitDiff(ctx context.Context, project, file string) (int, json.RawMessage, error) {
	if !validGitFilePath(file) {
		return 0, nil, problem(400, "Path file tidak valid.")
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	out, err := a.runProjectGit(ctx, dir, "diff", "HEAD", "--", file)
	if err != nil {
		// Belum ada commit (HEAD kosong): bandingkan dengan indeks saja.
		out, _ = a.runProjectGit(ctx, dir, "diff", "--", file)
	}
	if strings.TrimSpace(out) == "" {
		// File belum terlacak: diff terhadap /dev/null (exit 1 wajar).
		out, _ = a.runProjectGit(ctx, dir, "diff", "--no-index", "--", "/dev/null", file)
	}
	if len([]rune(out)) > 20_000 {
		out = truncateRunes(out, 20_000) + "\n…(diff dipotong)"
	}
	return 200, mustJSON(map[string]any{"project": project, "file": file, "diff": out}), nil
}

// gitPolicyDenied membaca kebijakan tool git_commit pemilik.
func (a *App) gitPolicyDenied() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings.ToolPolicies["git_commit"] == "deny"
}

func (a *App) gitStage(ctx context.Context, project string, files []string) (int, json.RawMessage, error) {
	if a.gitPolicyDenied() {
		return 0, nil, problem(403, "Tool git_commit dilarang oleh kebijakan pemilik (deny) di Pengaturan.")
	}
	if len(files) == 0 || len(files) > 500 {
		return 0, nil, problem(400, "Pilih 1 sampai 500 file untuk di-stage.")
	}
	for _, file := range files {
		if !validGitFilePath(file) {
			return 0, nil, problem(400, "Path file tidak valid: "+file)
		}
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	args := append([]string{"add", "--"}, files...)
	if out, err := a.runProjectGit(ctx, dir, args...); err != nil {
		return 0, nil, problem(500, "git add gagal: "+strings.TrimSpace(out))
	}
	status, err := a.gitStatusFiles(ctx, dir)
	if err != nil {
		return 0, nil, err
	}
	a.logEvent(eventLogEntry{
		Kind: "git", OK: boolPtr(true),
		Summary: fmt.Sprintf("git stage %d berkas di proyek %s", len(files), project),
		Detail:  map[string]any{"project": project, "files": len(files)},
	})
	return 200, mustJSON(map[string]any{"project": project, "branch": a.gitBranch(ctx, dir), "files": status}), nil
}

func (a *App) gitCommitUI(ctx context.Context, project, message string) (int, json.RawMessage, error) {
	if a.gitPolicyDenied() {
		return 0, nil, problem(403, "Tool git_commit dilarang oleh kebijakan pemilik (deny) di Pengaturan.")
	}
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 500 {
		return 0, nil, problem(400, "Pesan commit wajib diisi (maks 500 karakter).")
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	staged, _ := a.runProjectGit(ctx, dir, "diff", "--cached", "--name-only")
	stagedFiles := []string{}
	for _, line := range strings.Split(strings.TrimSpace(staged), "\n") {
		if strings.TrimSpace(line) != "" {
			stagedFiles = append(stagedFiles, strings.TrimSpace(line))
		}
	}
	if len(stagedFiles) == 0 {
		return 0, nil, problem(400, "Tidak ada file ter-stage. Stage file dulu sebelum commit.")
	}
	detail := fmt.Sprintf("git commit dari panel Git di proyek %s: %q (%d berkas ter-stage)", project, message, len(stagedFiles))
	if !a.requestApproval(ctx, seat{Code: "OWNER", Name: "Pemilik"}, "git", "", detail) {
		return 0, nil, problem(403, fmt.Sprintf("Commit TIDAK dilakukan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds())))
	}
	if out, err := a.runProjectGit(ctx, dir, "commit", "-q", "-m", message); err != nil {
		return 0, nil, problem(500, "git commit gagal: "+strings.TrimSpace(out))
	}
	hash, _ := a.runProjectGit(ctx, dir, "rev-parse", "--short", "HEAD")
	a.logEvent(eventLogEntry{
		Kind: "git", OK: boolPtr(true),
		Summary: "git commit di proyek " + project + ": " + truncateRunes(message, 200),
		Detail:  map[string]any{"project": project, "hash": strings.TrimSpace(hash), "files": len(stagedFiles)},
	})
	return 200, mustJSON(map[string]any{"project": project, "hash": strings.TrimSpace(hash), "message": message, "files": len(stagedFiles)}), nil
}

func (a *App) gitLog(ctx context.Context, project string, limit int) (int, json.RawMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	out, err := a.runProjectGit(ctx, dir, "log", "--pretty=format:%h%x1f%s%x1f%ci", "-n", strconv.Itoa(limit))
	commits := []gitCommitEntry{}
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			parts := strings.Split(line, "\x1f")
			if len(parts) == 3 {
				commits = append(commits, gitCommitEntry{Hash: parts[0], Message: parts[1], Time: parts[2]})
			}
		}
	}
	return 200, mustJSON(map[string]any{"project": project, "commits": commits}), nil
}
