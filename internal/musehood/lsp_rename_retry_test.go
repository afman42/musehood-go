package musehood

// Regresi ronde semua-tool 4 Des 2026: gopls menolak
// textDocument/rename dengan "no views" bila permintaan datang
// sebelum workspace selesai dimuat (didOpen baru saja dikirim).
// toolLSPRename harus menunggu muatan (drainDiagnostics) dan
// mengulang sekali pada error "no views".

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeLSPNoViewsServer menolak rename pertama dengan error
// "no views", lalu melayani rename berikutnya seperti biasa.
const fakeLSPNoViewsServer = `import sys, json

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
rename_calls = 0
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
        send({"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics", "params": {"uri": uri, "diagnostics": []}})
    elif method == "textDocument/rename":
        rename_calls += 1
        if rename_calls == 1:
            send({"jsonrpc": "2.0", "id": mid, "error": {"code": -32603, "message": "no views"}})
        else:
            send({"jsonrpc": "2.0", "id": mid, "result": {"changes": {uri: [
                {"range": {"start": {"line": 2, "character": 5}, "end": {"line": 2, "character": 9}}, "newText": msg["params"]["newName"]},
                {"range": {"start": {"line": 4, "character": 14}, "end": {"line": 4, "character": 18}}, "newText": msg["params"]["newName"]}]}}})
    elif method == "shutdown":
        send({"jsonrpc": "2.0", "id": mid, "result": None})
    elif method == "exit":
        break
`

func TestLSPRenameRetryNoViews(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	script := filepath.Join(t.TempDir(), "fake_lsp_noviews.py")
	if err := os.WriteFile(script, []byte(fakeLSPNoViewsServer), 0o600); err != nil {
		t.Fatal(err)
	}
	ompWriteProjectFile(t, f, "lsp-retry", "main.go", "package main\n\nfunc halo() {}\n\nfunc main() { halo() }\n")
	f.api("POST", "/api/settings", map[string]any{"settings": map[string]any{
		"lspServers": map[string]any{"go": "python3 " + script},
	}}, 200)

	done := make(chan string, 1)
	go func() { done <- ompRun(t, f, ctx, "lsp_rename", "project:lsp-retry\nmain.go\n3\n6\nmenyapa") }()
	ompApproveNext(t, f, "edit")
	if out := <-done; !strings.Contains(out, "Rename diterapkan") {
		t.Fatalf("lsp_rename sesudah retry = %q", out)
	}
	dir, _ := f.app.ensureProject("lsp-retry")
	raw, _ := os.ReadFile(filepath.Join(dir, "main.go"))
	if !strings.Contains(string(raw), "func menyapa()") {
		t.Fatalf("rename tidak diterapkan: %s", raw)
	}
}
