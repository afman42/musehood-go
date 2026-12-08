package musehood

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Panel Git untuk UI (fitur Git UI): daftar proyek, status, diff,
// stage, commit, log. Operasi baca tidak pernah membuat repo git:
// proyek tanpa .git menjawab hasGit=false (status/log) atau ditolak
// dengan pesan jelas (diff/stage/commit/push). Repo dibuat hanya
// lewat POST /api/git/init, dari tombol eksplisit pemilik di panel.
// Stage dan commit mengikuti kebijakan tool git_commit (deny
// menolak), dan commit selalu lewat persetujuan pemilik yang sama
// seperti tool git_commit kursi.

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
	case "/api/git/init":
		var body struct {
			Project string `json:"project"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.gitInitUI(r.Context(), body.Project)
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
	case "/api/git/push":
		var body struct {
			Project string `json:"project"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.gitPushUI(r.Context(), body.Project)
	}
	return 0, nil, problem(404, "Endpoint Git tidak ditemukan.")
}

// gitNotInitializedMessage adalah penolakan untuk operasi yang butuh
// repo git di proyek yang belum diinisialisasi: menunjuk ke tombol
// init eksplisit, bukan menginisialisasi diam-diam.
const gitNotInitializedMessage = "Proyek belum diinisialisasi sebagai repo git. Tekan tombol Inisialisasi Git di panel Git."

// gitProjectDir memvalidasi nama proyek dan memastikan foldernya ada.
// Sengaja TIDAK menginisialisasi repo git: membaca panel tidak boleh
// membuat .git diam-diam.
func (a *App) gitProjectDir(ctx context.Context, project string) (string, string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = defaultProjectName
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "", "", problem(400, err.Error())
	}
	return project, dir, nil
}

// hasProjectGit melaporkan apakah folder proyek sudah punya repo git.
func hasProjectGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// gitProjectDirInit seperti gitProjectDir, ditambah inisialisasi repo
// bila belum ada — hanya dipakai endpoint init eksplisit.
func (a *App) gitProjectDirInit(ctx context.Context, project string) (string, string, error) {
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return "", "", err
	}
	if err := a.ensureProjectGit(ctx, dir); err != nil {
		return "", "", problem(500, "gagal menginisialisasi git proyek")
	}
	return project, dir, nil
}

// gitInitUI membuat repo git di proyek — satu-satunya jalan init dari
// panel. Dipanggil tombol eksplisit "Inisialisasi Git" (dengan
// konfirmasi di UI); membuka panel tidak pernah memanggil ini.
func (a *App) gitInitUI(ctx context.Context, project string) (int, json.RawMessage, error) {
	project, dir, err := a.gitProjectDirInit(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	a.logEvent(eventLogEntry{
		Kind: "git", OK: boolPtr(true),
		Summary: "git init di proyek " + project,
		Detail:  map[string]any{"project": project},
	})
	return 200, mustJSON(map[string]any{"project": project, "hasGit": true, "branch": a.gitBranch(ctx, dir)}), nil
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
	if !hasProjectGit(dir) {
		return 200, mustJSON(map[string]any{"project": project, "hasGit": false, "branch": "", "files": []gitFileStatus{}, "remote": ""}), nil
	}
	files, err := a.gitStatusFiles(ctx, dir)
	if err != nil {
		return 0, nil, err
	}
	remote, remoteErr := a.runProjectGit(ctx, dir, "remote", "get-url", "origin")
	if remoteErr != nil {
		remote = ""
	}
	return 200, mustJSON(map[string]any{"project": project, "hasGit": true, "branch": a.gitBranch(ctx, dir), "files": files, "remote": redactRemoteURL(strings.TrimSpace(remote))}), nil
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
	if !hasProjectGit(dir) {
		return 0, nil, problem(400, gitNotInitializedMessage)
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
	if !hasProjectGit(dir) {
		return 0, nil, problem(400, gitNotInitializedMessage)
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
	if !hasProjectGit(dir) {
		return 0, nil, problem(400, gitNotInitializedMessage)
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

// gitPushUI mendorong HEAD proyek ke remote origin. Remote GitHub
// HTTPS memakai token GitHub Pengaturan yang sama dengan tool
// github_push (header Authorization lewat env GIT_CONFIG, token tidak
// pernah masuk argv/log); token kosong memberi pesan jelas. Remote
// lain (file://, SSH, HTTPS non-GitHub) didorong apa adanya. Push
// selalu lewat persetujuan pemilik dan menghormati kebijakan
// github_push.
func (a *App) gitPushUI(ctx context.Context, project string) (int, json.RawMessage, error) {
	a.mu.Lock()
	token := a.data.Settings.GitHubToken
	denied := a.data.Settings.ToolPolicies["github_push"] == "deny"
	a.mu.Unlock()
	if denied {
		return 0, nil, problem(403, "Tool github_push dilarang oleh kebijakan pemilik (deny) di Pengaturan.")
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	if !hasProjectGit(dir) {
		return 0, nil, problem(400, gitNotInitializedMessage)
	}
	remote, err := a.runProjectGit(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		return 0, nil, problem(400, "Proyek tidak punya remote git \"origin\"; tambahkan dulu (git remote add origin <url>).")
	}
	remote = strings.TrimSpace(remote)
	isGitHubHTTPS := strings.Contains(remote, "github.com") && (strings.HasPrefix(remote, "https://") || strings.HasPrefix(remote, "http://"))
	if isGitHubHTTPS && token == "" {
		return 0, nil, problem(400, "Token GitHub belum diisi di Pengaturan; isi token dulu untuk push ke GitHub.")
	}
	branch := a.gitBranch(ctx, dir)
	if branch == "" {
		branch = "HEAD"
	}
	detail := fmt.Sprintf("git push dari panel Git proyek %s branch %s ke %s", project, branch, redactRemoteURL(remote))
	if !a.requestApproval(ctx, seat{Code: "OWNER", Name: "Pemilik"}, "git", "", detail) {
		return 0, nil, problem(403, fmt.Sprintf("Push TIDAK dilakukan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds())))
	}
	pushCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	pushCmd := exec.CommandContext(pushCtx, "git", append(append([]string{"-C", dir}, gitHardeningArgs()...), "push", "origin", "HEAD")...)
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if isGitHubHTTPS {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		env = append(env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
			"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic "+basic,
		)
	}
	pushCmd.Env = env
	out, err := pushCmd.CombinedOutput()
	text := redactRemoteURLsInText(strings.TrimSpace(string(out)))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return 0, nil, problem(500, "git push gagal: "+truncateRunes(text, 1000))
	}
	if text == "" {
		text = "(sudah mutakhir)"
	}
	a.logEvent(eventLogEntry{
		Kind: "git", OK: boolPtr(true),
		Summary: "git push dari panel Git proyek " + project + " branch " + branch,
		Detail:  map[string]any{"project": project, "branch": branch, "remote": remote},
	})
	return 200, mustJSON(map[string]any{"project": project, "branch": branch, "remote": remote, "output": text}), nil
}

func (a *App) gitLog(ctx context.Context, project string, limit int) (int, json.RawMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	project, dir, err := a.gitProjectDir(ctx, project)
	if err != nil {
		return 0, nil, err
	}
	if !hasProjectGit(dir) {
		return 200, mustJSON(map[string]any{"project": project, "hasGit": false, "commits": []gitCommitEntry{}}), nil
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
	return 200, mustJSON(map[string]any{"project": project, "hasGit": true, "commits": commits}), nil
}
