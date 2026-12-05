package musehood

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// --- Grup C: build, tes, kualitas, server, shell allowlist ---

// findGoToolchain mencari GOROOT dari binary go yang tersedia.
func findGoToolchain() string {
	candidates := []string{}
	if path, err := exec.LookPath("go"); err == nil {
		candidates = append(candidates, path)
	}
	candidates = append(candidates,
		"/home/hatch/go-toolchain/go/bin/go",
		"/usr/local/go/bin/go",
		"/usr/lib/go/bin/go",
	)
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return filepath.Dir(filepath.Dir(c))
		}
	}
	return ""
}

// projectSandboxArgs membangun argumen bwrap untuk menjalankan perintah
// di folder proyek (tanpa jaringan, user nobody, proyek ter-bind rw).
func projectSandboxArgs(projectDir string, argv []string, extraEnv []string) []string {
	args := []string{
		"--ro-bind", "/usr", "/usr",
		"--ro-bind", "/lib", "/lib",
		"--ro-bind", "/lib64", "/lib64",
		"--ro-bind", "/bin", "/bin",
		"--ro-bind", "/etc/alternatives", "/etc/alternatives",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--bind", projectDir, "/work",
		"--chdir", "/work",
		"--unshare-user", "--unshare-ipc", "--unshare-net", "--unshare-uts", "--unshare-cgroup",
		"--die-with-parent",
		"--uid", "65534", "--gid", "65534",
		"--clearenv",
	}
	path := "/usr/bin:/bin"
	if goroot := findGoToolchain(); goroot != "" {
		args = append(args, "--ro-bind", goroot, "/goroot")
		path = "/goroot/bin:" + path
		// Binary go ter-trimpath tidak bisa menurunkan GOROOT dari
		// path-nya sendiri; tetapkan eksplisit.
		args = append(args, "--setenv", "GOROOT", "/goroot", "--setenv", "GOTELEMETRY", "off")
	}
	args = append(args,
		"--setenv", "PATH", path,
		"--setenv", "HOME", "/tmp",
		"--setenv", "GOCACHE", "/work/.gocache",
		"--setenv", "GOMODCACHE", "/work/.gomodcache",
		"--setenv", "GOPROXY", "off",
		"--setenv", "GOFLAGS", "-mod=mod",
		"--setenv", "GOTOOLCHAIN", "local",
		"--setenv", "CGO_ENABLED", "0",
		"--setenv", "npm_config_cache", "/tmp/.npm",
		"--setenv", "PYTHONDONTWRITEBYTECODE", "1",
	)
	for _, kv := range extraEnv {
		k, v, _ := strings.Cut(kv, "=")
		args = append(args, "--setenv", k, v)
	}
	return append(args, argv...)
}

// execInProject menjalankan argv di sandbox proyek dengan timeout detik.
// Mengembalikan keluaran gabungan dan error proses (nil bila exit 0).
// Bila sandbox bwrap tidak tersedia, perintah dijalankan langsung
// (execInProjectDirect).
func (a *App) execInProject(ctx context.Context, projectDir string, argv []string, timeoutSec int, extraEnv []string) (string, error) {
	if !a.sandboxAvailable() {
		return a.execInProjectDirect(ctx, projectDir, argv, timeoutSec, extraEnv)
	}
	bwrapArgs := projectSandboxArgs(projectDir, append([]string{"timeout", fmt.Sprint(timeoutSec)}, argv...), extraEnv)
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec+20)*time.Second)
	defer cancel()
	scopeArgs := append([]string{"--quiet", "--scope", "-p", "MemoryMax=1G", "-p", "TasksMax=256", "-p", "CPUQuota=100%", "bwrap"}, bwrapArgs...)
	cmd := exec.CommandContext(runCtx, "systemd-run", scopeArgs...)
	out, err := runCappedOutput(cmd)
	if err != nil && systemdRunUnavailable(out) {
		cmd = exec.CommandContext(runCtx, "bwrap", bwrapArgs...)
		out, err = runCappedOutput(cmd)
	}
	return string(out), err
}

// execInProjectDirect menjalankan argv langsung di folder proyek tanpa
// bubblewrap (mode cadangan): env meniru projectSandboxArgs dengan
// path nyata, timeout yang sama, dan batas cgroup lewat systemd-run
// --scope bila tersedia.
func (a *App) execInProjectDirect(ctx context.Context, projectDir string, argv []string, timeoutSec int, extraEnv []string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec+20)*time.Second)
	defer cancel()
	fullArgv := append([]string{"timeout", fmt.Sprint(timeoutSec)}, argv...)
	scopeArgs := append([]string{"--quiet", "--scope", "-p", "MemoryMax=1G", "-p", "TasksMax=256", "-p", "CPUQuota=100%"}, fullArgv...)
	cmd := exec.CommandContext(runCtx, "systemd-run", scopeArgs...)
	cmd.Dir = projectDir
	cmd.Env = projectDirectEnv(projectDir, extraEnv)
	out, err := runCappedOutput(cmd)
	if err != nil && systemdRunUnavailable(out) {
		cmd = exec.CommandContext(runCtx, fullArgv[0], fullArgv[1:]...)
		cmd.Dir = projectDir
		cmd.Env = projectDirectEnv(projectDir, extraEnv)
		out, err = runCappedOutput(cmd)
	}
	return string(out), err
}

func tailLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func projectHasFile(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func npmScript(dir, script string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), `"`+script+`"`)
}

func (a *App) toolRunBuild(ctx context.Context, arg string) string {
	project, _ := parseProjectArg(arg)
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	var argv []string
	var label string
	switch {
	case projectHasFile(dir, "go.mod"):
		if findGoToolchain() == "" {
			return "Error: toolchain Go tidak ditemukan di server."
		}
		argv, label = []string{"go", "build", "./..."}, "go build ./..."
	case projectHasFile(dir, "package.json") && npmScript(dir, "build"):
		argv, label = []string{"npm", "run", "build"}, "npm run build"
	default:
		hasPy := false
		walkProject(dir, 200, func(rel, full string, info os.FileInfo) bool {
			if strings.HasSuffix(rel, ".py") {
				hasPy = true
				return false
			}
			return true
		})
		if !hasPy {
			return "Error: tidak ada sistem build terdeteksi (go.mod, package.json dengan script build, atau file .py)."
		}
		argv, label = []string{"python3", "-m", "compileall", "-q", "."}, "python3 -m compileall"
	}
	out, err := a.execInProject(ctx, dir, argv, 120, nil)
	if err != nil {
		return truncateToolResult(fmt.Sprintf("Build GAGAL (%s) di proyek %q:\n%s", label, project, tailLines(out, 50)))
	}
	summary := fmt.Sprintf("Build SUKSES (%s) di proyek %q.", label, project)
	if strings.TrimSpace(out) != "" {
		summary += "\n" + tailLines(out, 20)
	}
	return truncateToolResult(summary)
}

var (
	pytestPassedPattern = regexp.MustCompile(`(\d+) passed`)
	pytestFailedPattern = regexp.MustCompile(`(\d+) failed`)
	pytestErrorPattern  = regexp.MustCompile(`(\d+) errors?`)
	nodePassPattern     = regexp.MustCompile(`(?m)^# pass (\d+)`)
	nodeFailPattern     = regexp.MustCompile(`(?m)^# fail (\d+)`)
	nodeVersionPattern  = regexp.MustCompile(`v(\d+)\.`)
)

// nodeMajorVersion mengambil nomor mayor dari keluaran `node --version`
// (mis. "v12.22.9" → 12); 0 bila tidak terbaca.
func nodeMajorVersion(out string) int {
	m := nodeVersionPattern.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// isNodeTestFile menentukan apakah path relatif proyek adalah file tes Node:
// *.test.mjs/*.test.js/*.test.cjs di mana pun, atau file .mjs/.js/.cjs
// di dalam folder test/, tests/, atau __tests__/.
func isNodeTestFile(rel string) bool {
	base := filepath.Base(rel)
	for _, suf := range []string{".test.mjs", ".test.js", ".test.cjs"} {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	if strings.HasSuffix(base, ".mjs") || strings.HasSuffix(base, ".js") || strings.HasSuffix(base, ".cjs") {
		parts := strings.Split(rel, "/")
		for _, p := range parts[:len(parts)-1] {
			if p == "test" || p == "tests" || p == "__tests__" {
				return true
			}
		}
	}
	return false
}

// nodeMajorOverrideForTest, bila ≥0, memaksa versi mayor Node yang dianggap
// terpasang di server (hanya dipakai tes untuk mensimulasikan Node lama).
var nodeMajorOverrideForTest = -1

// nodeMajorInProject membaca versi mayor Node di sandbox proyek.
// Mengembalikan 0 bila node tidak ditemukan/tidak terbaca.
func (a *App) nodeMajorInProject(ctx context.Context, dir string) (int, string) {
	if nodeMajorOverrideForTest >= 0 {
		return nodeMajorOverrideForTest, fmt.Sprintf("v%d.0.0", nodeMajorOverrideForTest)
	}
	verOut, verErr := a.execInProject(ctx, dir, []string{"node", "--version"}, 30, nil)
	if verErr != nil {
		return 0, ""
	}
	return nodeMajorVersion(verOut), strings.TrimSpace(verOut)
}

// commandMissing melaporkan apakah keluaran menunjukkan binary runner
// tidak ditemukan (bukan kegagalan tes itu sendiri).
func commandMissing(out string) bool {
	return strings.Contains(out, "failed to run command") ||
		strings.Contains(out, "command not found") ||
		strings.Contains(out, "executable file not found")
}

// findNodeRunner mencari runner tes yang terpasang di node_modules proyek.
func findNodeRunner(dir string) (string, []string) {
	candidates := []struct {
		name string
		argv []string
	}{
		{"vitest", []string{"./node_modules/.bin/vitest", "run"}},
		{"jest", []string{"./node_modules/.bin/jest"}},
		{"mocha", []string{"./node_modules/.bin/mocha"}},
		{"ava", []string{"./node_modules/.bin/ava"}},
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", c.name)); err == nil {
			return c.name, c.argv
		}
	}
	return "", nil
}

// runFilesDirect menjalankan tiap file tes langsung dengan interpreter
// (node/python3) dan mengagregasi lulus/gagal dari exit code.
func (a *App) runFilesDirect(ctx context.Context, dir, bin string, files []string) (string, int, int) {
	var b strings.Builder
	pass, fail := 0, 0
	for _, f := range files {
		out, err := a.execInProject(ctx, dir, []string{bin, f}, 60, nil)
		if err == nil {
			pass++
		} else {
			fail++
		}
		b.WriteString("== " + f + " ==\n" + tailLines(out, 15) + "\n")
	}
	return b.String(), pass, fail
}

// formatTestResult menyusun hasil run_tests: status, catatan jalur cadangan
// (bila ada), ringkasan, dan ekor keluaran.
func formatTestResult(project, label, summary, out string, ok bool, note string) string {
	status := "SUKSES"
	if !ok {
		status = "GAGAL"
	}
	return truncateToolResult(fmt.Sprintf("Tes %s di proyek %q. %s%s\n%s", status, project, note, summary, tailLines(out, 40)))
}

func testCount(out string, re *regexp.Regexp) string {
	if m := re.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return "0"
}

// toolRunTests menjalankan tes proyek dengan jalur cadangan berjenjang:
// cara utama yang tidak bisa dipakai (binary hilang, Node lama tanpa
// --test, pytest tidak terpasang) otomatis diganti cara lain yang tersedia,
// dan cara yang dipakai dilaporkan. Hanya berhenti dengan error bila
// tidak ada satu pun jalur yang bisa menjalankan tes.
func (a *App) toolRunTests(ctx context.Context, arg string) string {
	project, _ := parseProjectArg(arg)
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	// Satu sapuan untuk file tes Node + Python.
	var nodeTests, pyTests []string
	walkProject(dir, 500, func(rel, full string, info os.FileInfo) bool {
		if isNodeTestFile(rel) && len(nodeTests) < 50 {
			nodeTests = append(nodeTests, rel)
		}
		base := filepath.Base(rel)
		if (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")) && strings.HasSuffix(base, ".py") && len(pyTests) < 50 {
			pyTests = append(pyTests, rel)
		}
		return true
	})
	note := ""

	// Go.
	if projectHasFile(dir, "go.mod") {
		if findGoToolchain() == "" {
			return "Error: toolchain Go tidak ditemukan di server."
		}
		out, err := a.execInProject(ctx, dir, []string{"go", "test", "./..."}, 180, nil)
		pass := strings.Count(out, "--- PASS")
		fail := strings.Count(out, "--- FAIL")
		pkgOK := strings.Count(out, "\nok  \t") + strings.Count(out, "\nok \t")
		summary := fmt.Sprintf("go test: %d tes lulus, %d tes gagal (%d paket ok).", pass, fail, pkgOK)
		return formatTestResult(project, "go test ./...", summary, out, err == nil, note)
	}

	// Script test npm; bila npm tidak ada, lanjut ke jalur berikutnya.
	if projectHasFile(dir, "package.json") && npmScript(dir, "test") {
		out, err := a.execInProject(ctx, dir, []string{"npm", "test"}, 180, nil)
		if !commandMissing(out) {
			summary := "npm test: GAGAL."
			if err == nil {
				summary = "npm test: SUKSES (exit 0)."
			}
			return formatTestResult(project, "npm test", summary, out, err == nil, note)
		}
		note += "npm tidak ditemukan di server; memakai jalur cadangan. "
	}

	// File tes Node: node --test → runner terpasang → node langsung.
	if len(nodeTests) > 0 {
		major, verStr := a.nodeMajorInProject(ctx, dir)
		if major == 0 {
			return fmt.Sprintf("Error: file tes Node terdeteksi (%s) tetapi `node` tidak ditemukan di server ini.", nodeTests[0])
		}
		if major >= 18 {
			argv := append([]string{"node", "--test", "--test-reporter=tap"}, nodeTests...)
			out, err := a.execInProject(ctx, dir, argv, 180, nil)
			summary := fmt.Sprintf("node --test: %s lulus, %s gagal.", testCount(out, nodePassPattern), testCount(out, nodeFailPattern))
			return formatTestResult(project, "node --test", summary, out, err == nil, note)
		}
		note += fmt.Sprintf("Node %s di server ini tidak mendukung `node --test` (butuh ≥18); ", verStr)
		if runner, argv := findNodeRunner(dir); runner != "" {
			out, err := a.execInProject(ctx, dir, argv, 180, nil)
			summary := runner + ": GAGAL."
			if err == nil {
				summary = runner + ": SUKSES (exit 0)."
			}
			return formatTestResult(project, runner, summary, out, err == nil, note+"memakai runner terpasang "+runner+". ")
		}
		out, pass, fail := a.runFilesDirect(ctx, dir, "node", nodeTests)
		summary := fmt.Sprintf("node langsung: %d file lulus, %d file gagal.", pass, fail)
		return formatTestResult(project, "node langsung", summary, out, fail == 0, note+"menjalankan file tes langsung dengan node. ")
	}

	// Python: pytest → python3 langsung.
	if len(pyTests) > 0 {
		out, err := a.execInProject(ctx, dir, []string{"python3", "-m", "pytest", "-q"}, 180, nil)
		if !strings.Contains(out, "No module named pytest") {
			summary := fmt.Sprintf("pytest: %s lulus, %s gagal, %s error.", testCount(out, pytestPassedPattern), testCount(out, pytestFailedPattern), testCount(out, pytestErrorPattern))
			return formatTestResult(project, "pytest", summary, out, err == nil, note)
		}
		note += "pytest tidak terpasang di server; menjalankan file tes langsung dengan python3. "
		out, pass, fail := a.runFilesDirect(ctx, dir, "python3", pyTests)
		summary := fmt.Sprintf("python3 langsung: %d file lulus, %d file gagal.", pass, fail)
		return formatTestResult(project, "python3 langsung", summary, out, fail == 0, note)
	}

	return "Error: tidak ada tes terdeteksi (go.mod, package.json dengan script test, file tes Node *.test.mjs/*.test.js/*.test.cjs atau di folder test/, atau file test_*.py/*_test.py)."
}

func (a *App) toolRunLint(ctx context.Context, arg string) string {
	project, _ := parseProjectArg(arg)
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	var sections []string
	ran := false
	if projectHasFile(dir, "go.mod") {
		ran = true
		out, err := a.execInProject(ctx, dir, []string{"go", "vet", "./..."}, 120, nil)
		if err != nil {
			sections = append(sections, "go vet:\n"+tailLines(out, 40))
		} else {
			sections = append(sections, "go vet: bersih.")
		}
		out, _ = a.execInProject(ctx, dir, []string{"gofmt", "-l", "."}, 60, nil)
		if strings.TrimSpace(out) != "" {
			sections = append(sections, "gofmt (file belum terformat):\n"+tailLines(out, 40))
		} else {
			sections = append(sections, "gofmt: semua file terformat.")
		}
	}
	var pyFiles []string
	walkProject(dir, 500, func(rel, full string, info os.FileInfo) bool {
		if strings.HasSuffix(rel, ".py") {
			pyFiles = append(pyFiles, rel)
		}
		return len(pyFiles) < 200
	})
	if len(pyFiles) > 0 {
		ran = true
		out, err := a.execInProject(ctx, dir, append([]string{"python3", "-m", "py_compile"}, pyFiles...), 60, nil)
		if err != nil {
			sections = append(sections, "py_compile:\n"+tailLines(out, 40))
		} else {
			sections = append(sections, "py_compile: bersih.")
		}
		out, err = a.execInProject(ctx, dir, []string{"ruff", "check", "."}, 60, nil)
		if err == nil {
			sections = append(sections, "ruff: bersih.")
		} else if !strings.Contains(out, "not found") && !strings.Contains(out, "No such file") {
			sections = append(sections, "ruff:\n"+tailLines(out, 40))
		}
	}
	if projectHasFile(dir, "package.json") {
		ran = true
		if projectHasFile(dir, filepath.Join("node_modules", ".bin", "eslint")) {
			out, err := a.execInProject(ctx, dir, []string{"./node_modules/.bin/eslint", "."}, 120, nil)
			if err != nil {
				sections = append(sections, "eslint:\n"+tailLines(out, 40))
			} else {
				sections = append(sections, "eslint: bersih.")
			}
		} else {
			sections = append(sections, "eslint: tidak terpasang di proyek (dilewati, tidak diunduh).")
		}
	}
	if !ran {
		return "Error: tidak ada target lint terdeteksi (go.mod, file .py, atau package.json)."
	}
	return truncateToolResult(fmt.Sprintf("Lint proyek %q:\n%s", project, strings.Join(sections, "\n")))
}

func (a *App) toolFormatCode(ctx context.Context, arg string) string {
	project, _ := parseProjectArg(arg)
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	var sections []string
	ran := false
	hasGo := false
	hasPy := false
	walkProject(dir, 500, func(rel, full string, info os.FileInfo) bool {
		if strings.HasSuffix(rel, ".go") {
			hasGo = true
		}
		if strings.HasSuffix(rel, ".py") {
			hasPy = true
		}
		return true
	})
	if hasGo {
		ran = true
		out, err := a.execInProject(ctx, dir, []string{"gofmt", "-w", "."}, 60, nil)
		if err != nil {
			sections = append(sections, "gofmt GAGAL:\n"+tailLines(out, 20))
		} else {
			sections = append(sections, "gofmt: file .go terformat.")
		}
	}
	if hasPy {
		ran = true
		out, err := a.execInProject(ctx, dir, []string{"black", "."}, 60, nil)
		if err != nil && (strings.Contains(out, "not found") || strings.Contains(out, "No such file")) {
			sections = append(sections, "black: tidak tersedia di server.")
		} else if err != nil {
			sections = append(sections, "black GAGAL:\n"+tailLines(out, 20))
		} else {
			sections = append(sections, "black: file .py terformat.")
		}
	}
	if projectHasFile(dir, "package.json") {
		ran = true
		if projectHasFile(dir, filepath.Join("node_modules", ".bin", "prettier")) {
			out, err := a.execInProject(ctx, dir, []string{"./node_modules/.bin/prettier", "--write", "."}, 60, nil)
			if err != nil {
				sections = append(sections, "prettier GAGAL:\n"+tailLines(out, 20))
			} else {
				sections = append(sections, "prettier: terformat.")
			}
		} else {
			sections = append(sections, "prettier: tidak terpasang di proyek.")
		}
	}
	if !ran {
		return "Error: tidak ada file yang bisa diformat (.go/.py/package.json)."
	}
	return truncateToolResult(fmt.Sprintf("Format proyek %q:\n%s", project, strings.Join(sections, "\n")))
}

// --- run_server: proses latar per proyek ---

type ringLog struct {
	mu      sync.Mutex
	lines   []string
	partial string
}

func (r *ringLog) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	text := r.partial + string(p)
	parts := strings.Split(text, "\n")
	r.partial = parts[len(parts)-1]
	r.lines = append(r.lines, parts[:len(parts)-1]...)
	if len(r.lines) > 200 {
		r.lines = r.lines[len(r.lines)-200:]
	}
	return len(p), nil
}

func (r *ringLog) tail(n int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	lines := append([]string{}, r.lines...)
	if r.partial != "" {
		lines = append(lines, r.partial)
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

type projectServer struct {
	cmd       *exec.Cmd
	port      int
	startedAt time.Time
	log       *ringLog
	done      chan struct{}
}

func (s *projectServer) running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *projectServer) stop() {
	if s.cmd == nil || s.cmd.Process == nil {
		return
	}
	_ = killProcessGroup(s.cmd.Process.Pid, false)
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		_ = killProcessGroup(s.cmd.Process.Pid, true)
		<-s.done
	}
}

func (a *App) stopAllProjectServers() {
	a.serverMu.Lock()
	servers := a.servers
	a.servers = map[string]*projectServer{}
	a.serverMu.Unlock()
	for _, srv := range servers {
		srv.stop()
	}
}

var serverPortPattern = regexp.MustCompile(`(?::|port[= ]|PORT[= ])(\d{2,5})|\b(\d{4,5})\s*$`)

func freeProjectPort() int {
	for port := 4100; port < 4200; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			_ = ln.Close()
			return port
		}
	}
	return 0
}

func (a *App) toolRunServer(ctx context.Context, s seat, arg string) string {
	project, rest := parseProjectArg(arg)
	command := strings.TrimSpace(rest)
	a.serverMu.Lock()
	if a.servers == nil {
		a.servers = map[string]*projectServer{}
	}
	existing := a.servers[project]
	a.serverMu.Unlock()

	switch command {
	case "stop":
		if existing == nil || !existing.running() {
			return fmt.Sprintf("Tidak ada server berjalan untuk proyek %q.", project)
		}
		existing.stop()
		a.serverMu.Lock()
		delete(a.servers, project)
		a.serverMu.Unlock()
		return fmt.Sprintf("Server proyek %q dihentikan.", project)
	case "status":
		if existing == nil {
			return fmt.Sprintf("Tidak ada server untuk proyek %q.", project)
		}
		if !existing.running() {
			a.serverMu.Lock()
			delete(a.servers, project)
			a.serverMu.Unlock()
			return truncateToolResult(fmt.Sprintf("Server proyek %q sudah berhenti. Log terakhir:\n%s", project, strings.Join(existing.log.tail(20), "\n")))
		}
		uptime := time.Since(existing.startedAt).Round(time.Second)
		return truncateToolResult(fmt.Sprintf("Server proyek %q berjalan di http://127.0.0.1:%d (sejak %s lalu). Log terakhir:\n%s", project, existing.port, uptime, strings.Join(existing.log.tail(20), "\n")))
	case "":
		return "Error: format run_server — argumen perintah server (mis. \"go run .\", \"npm start\", \"python3 -m http.server\"), atau \"stop\"/\"status\"."
	}
	if existing != nil && existing.running() {
		return fmt.Sprintf("Error: server proyek %q sudah berjalan di port %d. Hentikan dulu dengan run_server \"stop\".", project, existing.port)
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	port := 0
	if m := serverPortPattern.FindStringSubmatch(command); m != nil {
		for _, g := range m[1:] {
			if g != "" {
				port, _ = strconv.Atoi(g)
				break
			}
		}
	}
	if port == 0 {
		port = freeProjectPort()
		if port == 0 {
			return "Error: tidak ada port bebas di rentang 4100-4199."
		}
	}
	if a.port > 0 && port == a.port {
		return fmt.Sprintf("Error: port %d dipakai Musehood Go sendiri; pakai port lain untuk server proyek.", port)
	}
	// Perintah server bebas (sh -c) selalu butuh persetujuan pemilik
	// di kedua mode (pola yang sama dengan run_shell, termasuk
	// aturan awalan shell pemilik): di mode cadangan ia berjalan
	// langsung sebagai user server, dan di mode bwrap ia tetap
	// membuka jaringan host (--unshare-net dibuang di bawah).
	if blocked := a.shellApprovalBlocked(ctx, a.settingsSnapshot(), s, command, "Server"); blocked != "" {
		return blocked
	}
	log := &ringLog{}
	var cmd *exec.Cmd
	if !a.sandboxAvailable() {
		cmd = exec.Command("sh", "-c", command)
		cmd.Dir = dir
		cmd.Env = projectDirectEnv(dir, []string{fmt.Sprintf("PORT=%d", port), "HOST=127.0.0.1"})
	} else {
		// Server berjalan di sandbox berkas yang sama tetapi tanpa
		// --unshare-net agar bisa dijangkau di 127.0.0.1; HOST dipaksa
		// loopback lewat env.
		bwrapArgs := projectSandboxArgs(dir, []string{"sh", "-c", command}, []string{fmt.Sprintf("PORT=%d", port), "HOST=127.0.0.1"})
		// Buang --unshare-net khusus untuk server.
		filtered := bwrapArgs[:0]
		for _, arg := range bwrapArgs {
			if arg != "--unshare-net" {
				filtered = append(filtered, arg)
			}
		}
		cmd = exec.Command("bwrap", filtered...)
	}
	cmd.Stdout = log
	cmd.Stderr = log
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return "Error: gagal menjalankan server: " + err.Error()
	}
	srv := &projectServer{cmd: cmd, port: port, startedAt: time.Now(), log: log, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(srv.done)
	}()
	a.serverMu.Lock()
	a.servers[project] = srv
	a.serverMu.Unlock()
	// Beri waktu singkat agar kegagalan awal terlihat.
	select {
	case <-srv.done:
		return truncateToolResult(fmt.Sprintf("Server proyek %q langsung berhenti. Log:\n%s", project, strings.Join(log.tail(20), "\n")))
	case <-time.After(800 * time.Millisecond):
	}
	return a.withSandboxNote(fmt.Sprintf("Server proyek %q berjalan di http://127.0.0.1:%d (perintah: %s). Uji responsnya dengan http_test, cek log dengan run_server \"status\", hentikan dengan \"stop\".", project, port, command))
}

// --- http_test: uji HTTP ke server proyek yang berjalan ---
//
// Kursi tidak bisa menguji servernya sendiri lewat jalur lain:
// run_shell/run_code berjalan di namespace jaringan terpisah
// (--unshare-net) sehingga 127.0.0.1 di sana bukan loopback host,
// dan fetch_url menolak alamat privat (penjaga SSRF). http_test
// menutup celah itu dengan jalur sempit: permintaan dibuat proses
// aplikasi langsung ke 127.0.0.1 pada port yang terdaftar oleh
// run_server untuk proyek itu. Port lain, host lain, dan URL penuh
// tidak bisa dijangkau lewat tool ini.

var httpMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true,
	"DELETE": true, "HEAD": true, "OPTIONS": true,
}

// localTestClient adalah klien HTTP khusus uji server lokal: tanpa
// proxy (proxy egress merusak loopback) dan tanpa mengikuti redirect
// (kursi melihat status 3xx apa adanya).
var localTestClient = &http.Client{
	Timeout:   10 * time.Second,
	Transport: &http.Transport{Proxy: nil},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (a *App) toolHTTPTest(ctx context.Context, arg string) string {
	project, rest := parseProjectArg(arg)
	method := "GET"
	path := "/"
	body := ""
	if trimmed := strings.TrimSpace(rest); trimmed != "" {
		lines := strings.Split(trimmed, "\n")
		first := strings.TrimSpace(lines[0])
		fields := strings.Fields(first)
		switch {
		case len(fields) >= 2 && httpMethods[strings.ToUpper(fields[0])]:
			method = strings.ToUpper(fields[0])
			path = fields[1]
			body = strings.Join(lines[1:], "\n")
		case strings.HasPrefix(first, "/"):
			path = first
			body = strings.Join(lines[1:], "\n")
		default:
			return "Error: format http_test — baris pertama \"[METODE] /path\" (mis. \"GET /\", \"POST /api/echo\"), baris berikutnya isi body bila ada."
		}
	}
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") {
		return "Error: path http_test harus diawali \"/\" dan tidak boleh berisi host/URL."
	}
	a.serverMu.Lock()
	srv := a.servers[project]
	a.serverMu.Unlock()
	if srv == nil || !srv.running() {
		return fmt.Sprintf("Error: tidak ada server berjalan untuk proyek %q. Jalankan dulu dengan run_server.", project)
	}
	if a.port > 0 && srv.port == a.port {
		return fmt.Sprintf("Error: port %d dipakai Musehood Go sendiri; http_test hanya untuk server proyek.", srv.port)
	}
	target := fmt.Sprintf("http://127.0.0.1:%d%s", srv.port, path)
	var lastErr error
	// Server yang baru dimulai bisa butuh sesaat sebelum menerima
	// koneksi; coba ulang sebentar khusus untuk kegagalan koneksi.
	for attempt := 0; attempt < 10; attempt++ {
		var reqBody io.Reader
		if body != "" {
			reqBody = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, reqBody)
		if err != nil {
			return "Error: permintaan tidak valid: " + err.Error()
		}
		start := time.Now()
		resp, err := localTestClient.Do(req)
		if err != nil {
			lastErr = err
			// Hanya kegagalan dial yang dicoba ulang: permintaan
			// yang sudah terkirim (mis. POST yang timeout) tidak
			// boleh dikirim dua kali.
			var opErr *net.OpError
			if attempt < 9 && errors.As(err, &opErr) && opErr.Op == "dial" {
				select {
				case <-ctx.Done():
					return "Error: uji dibatalkan."
				case <-time.After(300 * time.Millisecond):
				}
				continue
			}
			break
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		var b strings.Builder
		fmt.Fprintf(&b, "HTTP %s (%s %s, %s)\n", resp.Status, method, target, time.Since(start).Round(time.Millisecond))
		for _, h := range []string{"Content-Type", "Content-Length", "Location"} {
			if v := resp.Header.Get(h); v != "" {
				fmt.Fprintf(&b, "%s: %s\n", h, v)
			}
		}
		b.WriteString("\n")
		if len(raw) == 0 {
			b.WriteString("(body kosong)")
		} else {
			b.Write(raw)
		}
		return truncateToolResult(b.String())
	}
	return fmt.Sprintf("Error: server proyek %q tidak menjawab di %s (%v). Cek log dengan run_server \"status\".", project, target, lastErr)
}

// --- allowlist_shell ---

var shellMetaPattern = regexp.MustCompile("[;|&><`$\\n\\r]")

var allowlistCommands = map[string]bool{
	"ls": true, "cat": true, "head": true, "tail": true, "wc": true,
	"pwd": true, "echo": true, "grep": true, "du": true, "df": true, "find": true,
}

func (a *App) toolAllowlistShell(ctx context.Context, arg string) string {
	project, rest := parseProjectArg(arg)
	command := strings.TrimSpace(rest)
	if command == "" {
		return "Error: perintah kosong."
	}
	if shellMetaPattern.MatchString(command) || strings.Contains(command, "$(") {
		return "Error: metakarakter shell tidak diizinkan di allowlist_shell. Gunakan run_shell (dengan persetujuan) untuk perintah kompleks."
	}
	argv := strings.Fields(command)
	if len(argv) == 0 {
		return "Error: perintah kosong."
	}
	base := filepath.Base(argv[0])
	allowed := false
	switch {
	case allowlistCommands[base]:
		allowed = true
		if base == "find" {
			for _, a := range argv[1:] {
				if a == "-exec" || a == "-execdir" || a == "-delete" || a == "-ok" || a == "-fprint" || a == "-fprintf" {
					return "Error: opsi find tersebut tidak diizinkan."
				}
			}
		}
	case base == "go" && len(argv) == 2 && argv[1] == "version":
		allowed = true
	case base == "node" && len(argv) == 2 && (argv[1] == "--version" || argv[1] == "-v"):
		allowed = true
	case base == "python3" && len(argv) == 2 && (argv[1] == "--version" || argv[1] == "-V"):
		allowed = true
	case base == "git" && len(argv) >= 2 && (argv[1] == "status" || argv[1] == "log" || argv[1] == "diff"):
		allowed = true
		argv = append([]string{"git", "-c", "safe.directory=/work"}, argv[1:]...)
	}
	if !allowed {
		return fmt.Sprintf("Error: perintah %q tidak ada di allowlist. Gunakan run_shell (memerlukan persetujuan pemilik) untuk perintah lain.", base)
	}
	if !a.sandboxAvailable() {
		// Mode cadangan: perintah berjalan sebagai user server di
		// folder proyek, tetapi argumen path tidak terkurung.
		// Tolak path absolut dan ".." agar allowlist_shell tidak
		// menjadi pembaca file sembarang di host.
		for _, a := range argv[1:] {
			if filepath.IsAbs(a) || a == ".." || strings.HasPrefix(a, "../") || strings.Contains(a, "/../") {
				return "Error: argumen path absolut atau \"..\" tidak diizinkan di allowlist_shell mode cadangan (tanpa sandbox). Gunakan path relatif di dalam proyek."
			}
		}
	}
	dir, err := a.ensureProject(project)
	if err != nil {
		return "Error: " + err.Error()
	}
	out, err := a.execInProject(ctx, dir, argv, 30, nil)
	text := strings.TrimSpace(out)
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return truncateToolResult("Perintah selesai dengan error:\n" + text)
	}
	if text == "" {
		text = "(tidak ada output)"
	}
	return truncateToolResult(text)
}
