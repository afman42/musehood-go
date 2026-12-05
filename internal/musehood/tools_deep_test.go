package musehood

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- Pendalaman tool (item 1): GitHub list, debug bersyarat, LSP
// multi-server, eval streaming, CDP screenshot. ---

func TestDeepGitHubIssuePRList(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/issues":
			if r.URL.Query().Get("state") != "open" {
				t.Errorf("state query = %q", r.URL.Query().Get("state"))
			}
			fmt.Fprint(w, `[
				{"number":3,"title":"Bug tombol","state":"open","user":{"login":"siti"},"html_url":"https://github.com/o/r/issues/3"},
				{"number":4,"title":"Fitur baru","state":"open","user":{"login":"budi"},"html_url":"https://github.com/o/r/pull/4","pull_request":{"url":"x"}}
			]`)
		case "/repos/o/r/pulls":
			fmt.Fprint(w, `[
				{"number":5,"title":"Perbaiki login","state":"open","user":{"login":"andi"},"html_url":"https://github.com/o/r/pull/5","head":{"ref":"fix-login"},"base":{"ref":"main"}}
			]`)
		default:
			http.Error(w, `{"message":"Not Found"}`, 404)
		}
	}))
	defer server.Close()
	t.Setenv("MUSEHOOD_GITHUB_API", server.URL)

	out := ompRun(t, f, ctx, "github_read", "issues o/r")
	if !strings.Contains(out, "issue #3 Bug tombol") || !strings.Contains(out, "PR #4 Fitur baru") {
		t.Fatalf("github_read issues = %q", out)
	}
	out = ompRun(t, f, ctx, "github_read", "prs o/r")
	if !strings.Contains(out, "PR #5 Perbaiki login") || !strings.Contains(out, "fix-login -> main") {
		t.Fatalf("github_read prs = %q", out)
	}
	out = ompRun(t, f, ctx, "github_read", "issues o/r ngawur")
	if !strings.Contains(out, "state harus") {
		t.Fatalf("github_read state tidak valid = %q", out)
	}
}

func TestDeepDebugConditionalBreakpoint(t *testing.T) {
	// Unit: payload DAP membawa condition hanya bila ada.
	points := breakpointPoints([]debugBreakpoint{
		{Path: "/x/main.go", Line: 3},
		{Path: "/x/main.go", Line: 7, Condition: "x > 5"},
	})
	if len(points) != 2 {
		t.Fatalf("points = %v", points)
	}
	if _, ok := points[0]["condition"]; ok {
		t.Fatalf("breakpoint tanpa kondisi tidak boleh membawa condition: %v", points[0])
	}
	if points[1]["condition"] != "x > 5" || points[1]["line"] != 7 {
		t.Fatalf("breakpoint bersyarat salah: %v", points[1])
	}

	// Tool: fake DAP menerima breakpoint bersyarat.
	f := setup(t, nil)
	ctx := ompRoomCtx()
	script := filepath.Join(t.TempDir(), "fake-dlv")
	if err := os.WriteFile(script, []byte(fakeDAPServer), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSEHOOD_DLV", script)
	ompWriteProjectFile(t, f, "debug-bersyarat", "main.go", "package main\n\nfunc main() {}\n")

	out := ompRunApprove(t, f, ctx, "debug_launch", "project:debug-bersyarat\n.")
	if !strings.Contains(out, "Sesi debug dimulai") {
		t.Fatalf("debug_launch = %q", out)
	}
	out = ompRun(t, f, ctx, "debug_breakpoint", "project:debug-bersyarat\nmain.go\n3\nif x > 5")
	if !strings.Contains(out, "bersyarat") || !strings.Contains(out, "x > 5") {
		t.Fatalf("debug_breakpoint bersyarat = %q", out)
	}
	out = ompRun(t, f, ctx, "debug_stop", "")
	if !strings.Contains(out, "dihentikan") {
		t.Fatalf("debug_stop = %q", out)
	}
}

// fakeLSPServerB: varian dengan definisi di baris 0 kolom 0 dan
// referensi yang sama dengan fakeLSPServer (untuk uji dedupe).
const fakeLSPServerB = `import sys, json

def read_msg():
    length = 0
    while True:
        line = sys.stdin.buffer.readline().decode().strip()
        if line == "":
            break
        if line.lower().startswith("content-length:"):
            length = int(line.split(":")[1])
    return json.loads(sys.stdin.buffer.read(length))

def send(obj):
    raw = json.dumps(obj).encode()
    sys.stdout.buffer.write(b"Content-Length: %d\r\n\r\n" % len(raw) + raw)
    sys.stdout.buffer.flush()

uri = ""
while True:
    try:
        msg = read_msg()
    except Exception:
        break
    method = msg.get("method", "")
    mid = msg.get("id")
    if method == "initialize":
        send({"jsonrpc": "2.0", "id": mid, "result": {"capabilities": {}}})
    elif method == "textDocument/didOpen":
        uri = msg["params"]["textDocument"]["uri"]
    elif method == "textDocument/definition":
        send({"jsonrpc": "2.0", "id": mid, "result": [{"uri": uri, "range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 7}}}]})
    elif method == "textDocument/references":
        send({"jsonrpc": "2.0", "id": mid, "result": [
            {"uri": uri, "range": {"start": {"line": 2, "character": 5}, "end": {"line": 2, "character": 9}}},
            {"uri": uri, "range": {"start": {"line": 4, "character": 14}, "end": {"line": 4, "character": 18}}}]})
    elif method == "shutdown":
        send({"jsonrpc": "2.0", "id": mid, "result": None})
    elif method == "exit":
        break
`

func TestDeepLSPMultiServer(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	dir := t.TempDir()
	scriptA := filepath.Join(dir, "fake_lsp_a.py")
	scriptB := filepath.Join(dir, "fake_lsp_b.py")
	if err := os.WriteFile(scriptA, []byte(fakeLSPServer), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptB, []byte(fakeLSPServerB), 0o600); err != nil {
		t.Fatal(err)
	}
	ompWriteProjectFile(t, f, "lsp-multi", "main.go", "package main\n\nfunc halo() {}\n\nfunc main() { halo() }\n")
	f.api("POST", "/api/settings", map[string]any{"settings": map[string]any{
		"lspServers": map[string]any{"go": "python3 " + scriptA + "; python3 " + scriptB},
	}}, 200)

	// Definisi dari KEDUA server digabung (A: baris 3, B: baris 1).
	out := ompRun(t, f, ctx, "lsp_definition", "project:lsp-multi\nmain.go\n5\n14")
	if !strings.Contains(out, "main.go:3:6") || !strings.Contains(out, "main.go:1:1") {
		t.Fatalf("lsp_definition multi-server = %q", out)
	}
	// Referensi identik dari kedua server tidak diduplikasi.
	out = ompRun(t, f, ctx, "lsp_references", "project:lsp-multi\nmain.go\n3\n6")
	if strings.Count(out, "main.go:3:6") != 1 || strings.Count(out, "main.go:5:15") != 1 {
		t.Fatalf("lsp_references dedupe = %q", out)
	}
	// Diagnostik dari server A tetap muncul.
	out = ompRun(t, f, ctx, "lsp_diagnostics", "project:lsp-multi\nmain.go")
	if !strings.Contains(out, "simbol tidak dikenal") {
		t.Fatalf("lsp_diagnostics multi = %q", out)
	}
}

func TestDeepEvalStreaming(t *testing.T) {
	f := setup(t, nil)
	session, err := f.app.startEvalSession("python", "uji-stream")
	if err != nil {
		t.Skip("kernel eval tidak bisa dimulai: " + err.Error())
	}
	defer session.stop()

	var partials []string
	var firstAt time.Time
	start := time.Now()
	output, errText := session.evalCallStream(context.Background(),
		"print('satu')\nimport time\ntime.sleep(0.5)\nprint('dua')",
		func(chunk string) {
			if firstAt.IsZero() {
				firstAt = time.Now()
			}
			partials = append(partials, chunk)
		})
	elapsed := time.Since(start)
	if errText != "" {
		t.Fatalf("eval stream error: %q", errText)
	}
	if !strings.Contains(output, "satu") || !strings.Contains(output, "dua") {
		t.Fatalf("output stream = %q", output)
	}
	if len(partials) == 0 {
		t.Fatal("tidak ada partial terkirim")
	}
	// Partial pertama harus tiba jauh sebelum panggilan selesai
	// (sleep 0.5 dtk di tengah kode).
	if firstAt.Sub(start) > elapsed/2 {
		t.Fatalf("partial pertama terlambat: %v dari total %v", firstAt.Sub(start), elapsed)
	}
	// Jalur tool tetap berfungsi dengan protokol baru.
	ctx := ompRoomCtx()
	out := ompRun(t, f, ctx, "eval", "python\nprint('lewat-tool')")
	if !strings.Contains(out, "lewat-tool") {
		t.Fatalf("eval lewat tool = %q", out)
	}
	out = ompRun(t, f, ctx, "eval", "javascript\nconsole.log('js-stream')")
	if !strings.Contains(out, "js-stream") {
		t.Fatalf("eval js stream = %q", out)
	}
}

func TestDeepCDPCaptureScreenshot(t *testing.T) {
	if findChromium() == "" {
		t.Skip("Chromium tidak tersedia")
	}
	f := setup(t, nil)
	ctx := ompRoomCtx()
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>Tangkapan</title></head><body><h1>Halo tangkapan</h1></body></html>`)
	}))
	defer page.Close()

	// Penjaga SSRF menolak loopback di jalur tool.
	out := ompRun(t, f, ctx, "browser_capture", page.URL)
	if !strings.Contains(out, "Error") {
		t.Fatalf("browser_capture loopback harus ditolak: %q", out)
	}
	// Plumbing CDP langsung: PNG asli dari Page.captureScreenshot.
	browser, err := startCDPBrowser()
	if err != nil {
		t.Skip("CDP tidak bisa dimulai: " + err.Error())
	}
	defer stopCDPBrowser()
	target, err := browser.tabForURL(page.URL)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := browser.captureScreenshot(target, page.URL, false)
	if err != nil {
		raw, err = browser.captureScreenshot(target, page.URL, false)
	}
	if err != nil {
		t.Fatalf("captureScreenshot: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("hasil bukan PNG: %d byte, awalan % x", len(raw), raw[:min(8, len(raw))])
	}
	// Seluruh halaman juga menghasilkan PNG.
	rawFull, err := browser.captureScreenshot(target, "", true)
	if err != nil || !bytes.HasPrefix(rawFull, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("capture fullPage: %v (%d byte)", err, len(rawFull))
	}
}
