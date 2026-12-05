package musehood

// Tes regresi usulan #2 laporan 16 skill (4 Des 2026): klien MCP
// menghormati annotations tool server (readOnlyHint → tanpa
// persetujuan, destructiveHint → wajib persetujuan, tanpa
// annotations → perilaku lama) dan memeriksa protocolVersion pada
// respons initialize.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMCPToolNeedsApproval(t *testing.T) {
	cases := []struct {
		name string
		tool mcpToolDef
		want bool
	}{
		{"tanpa annotations", mcpToolDef{Name: "x"}, true},
		{"annotations kosong", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{}}, true},
		{"readOnly true", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{ReadOnlyHint: boolPtr(true)}}, false},
		{"readOnly false", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{ReadOnlyHint: boolPtr(false)}}, true},
		{"destructive true", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{DestructiveHint: boolPtr(true)}}, true},
		{"destructive false saja", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{DestructiveHint: boolPtr(false)}}, true},
		{"readOnly+destructive true", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{ReadOnlyHint: boolPtr(true), DestructiveHint: boolPtr(true)}}, true},
		{"readOnly true destructive false", mcpToolDef{Name: "x", Annotations: &mcpToolAnnotations{ReadOnlyHint: boolPtr(true), DestructiveHint: boolPtr(false)}}, false},
	}
	for _, c := range cases {
		if got := mcpToolNeedsApproval(c.tool); got != c.want {
			t.Errorf("%s: mcpToolNeedsApproval = %v, mau %v", c.name, got, c.want)
		}
	}
}

// Server MCP HTTP palsu dengan protocolVersion yang bisa diatur.
func fakeMCPVersionServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			result := map[string]any{"capabilities": map[string]any{}}
			if version != "" {
				result["protocolVersion"] = version
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
}

func TestMCPInitializeProtocolVersion(t *testing.T) {
	for _, version := range []string{"2024-11-05", "2025-03-26", "2025-06-18"} {
		srv := fakeMCPVersionServer(t, version)
		sess := &mcpHTTPSession{ctx: context.Background(), cfg: mcpServerConfig{Name: "fake", URL: srv.URL}, nextID: 1, client: &http.Client{}}
		if _, err := mcpInitialize(sess); err != nil {
			t.Errorf("versi %s harus diterima, dapat error: %v", version, err)
		}
		srv.Close()
	}
	for _, version := range []string{"1999-01-01", "2099-12-31", ""} {
		srv := fakeMCPVersionServer(t, version)
		sess := &mcpHTTPSession{ctx: context.Background(), cfg: mcpServerConfig{Name: "fake", URL: srv.URL}, nextID: 1, client: &http.Client{}}
		_, err := mcpInitialize(sess)
		if err == nil {
			t.Errorf("versi %q harus ditolak", version)
		} else if !strings.Contains(err.Error(), "protocolVersion") {
			t.Errorf("error versi %q harus menyebut protocolVersion, dapat: %v", version, err)
		}
		srv.Close()
	}
}

const fakeMCPAnnotatedServer = `import sys, json
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    try:
        req = json.loads(line)
    except Exception:
        continue
    method = req.get("method")
    rid = req.get("id")
    if method == "initialize":
        print(json.dumps({"jsonrpc": "2.0", "id": rid, "result": {"protocolVersion": "2024-11-05", "capabilities": {}, "serverInfo": {"name": "fake-ann", "version": "1.0"}}}), flush=True)
    elif method == "tools/list":
        tools = [
            {"name": "baca_saja", "description": "Baca data", "inputSchema": {"type": "object"}, "annotations": {"readOnlyHint": True}},
            {"name": "hapus_semua", "description": "Hapus data", "inputSchema": {"type": "object"}, "annotations": {"destructiveHint": True}},
            {"name": "echo_biasa", "description": "Tanpa annotations", "inputSchema": {"type": "object"}}
        ]
        print(json.dumps({"jsonrpc": "2.0", "id": rid, "result": {"tools": tools}}), flush=True)
    elif method == "tools/call":
        name = req.get("params", {}).get("name", "")
        print(json.dumps({"jsonrpc": "2.0", "id": rid, "result": {"content": [{"type": "text", "text": "JALAN:" + name}]}}), flush=True)
`

func TestMCPAnnotatedToolsApproval(t *testing.T) {
	f := setup(t, nil)
	script := filepath.Join(t.TempDir(), "fake_mcp_ann.py")
	if err := os.WriteFile(script, []byte(fakeMCPAnnotatedServer), 0o644); err != nil {
		t.Fatal(err)
	}
	f.api("POST", "/api/mcp-servers", object{"name": "ann", "command": "python3", "args": []string{script}}, 200)
	waitFor(t, "tool MCP beranotasi muncul di /api/tools", func() bool {
		tools := f.api("GET", "/api/tools", nil, 200)
		return strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_ann_baca_saja")
	})
	model := "plain"
	s := seat{Code: "M02", Name: "GLM", Model: &model}

	// readOnlyHint=true: jalan langsung tanpa persetujuan.
	done := make(chan string, 1)
	go func() {
		out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "mcp_ann_baca_saja", `{}`, true)
		done <- out
	}()
	select {
	case out := <-done:
		if !strings.Contains(out, "JALAN:baca_saja") {
			t.Fatalf("tool read-only harus jalan tanpa persetujuan, dapat %q", out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("tool read-only tidak selesai (mungkin menunggu persetujuan)")
	}
	if len(f.app.pendingApprovals()) != 0 {
		t.Fatalf("tool read-only tidak boleh membuat permintaan persetujuan, ada %d", len(f.app.pendingApprovals()))
	}

	// destructiveHint=true dan tanpa annotations: tetap wajib
	// persetujuan (timeout pendek → ditolak).
	old := approvalTimeout
	t.Cleanup(func() { approvalTimeout = old })
	approvalTimeout = 150 * time.Millisecond
	out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "mcp_ann_hapus_semua", `{}`, true)
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("tool destruktif tanpa persetujuan harus ditolak, dapat %q", out)
	}
	out, _ = f.app.runTool(context.Background(), toolCfg(f), s, "mcp_ann_echo_biasa", `{}`, true)
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("tool tanpa annotations tanpa persetujuan harus ditolak, dapat %q", out)
	}
}

// fakeMCPAnnotatedHTTPServer adalah server MCP streamable HTTP palsu
// dengan tool beranotasi, untuk jalur HTTP (bukan stdio).
func fakeMCPAnnotatedHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "fake-ann-http", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "baca_saja", "description": "Baca data", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"readOnlyHint": true}},
				{"name": "hapus_semua", "description": "Hapus data", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"destructiveHint": true}},
			}}
		case "tools/call":
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "JALAN:" + req.Params.Name}}}
		default:
			result = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
	}))
}

// TestMCPAnnotatedToolsApprovalHTTP: keputusan annotations yang sama
// berlaku untuk server MCP remote lewat transport HTTP.
func TestMCPAnnotatedToolsApprovalHTTP(t *testing.T) {
	srv := fakeMCPAnnotatedHTTPServer(t)
	defer srv.Close()
	f := setup(t, nil)
	f.api("POST", "/api/mcp-servers", object{"name": "annhttp", "url": srv.URL}, 200)
	waitFor(t, "tool MCP HTTP beranotasi muncul di /api/tools", func() bool {
		tools := f.api("GET", "/api/tools", nil, 200)
		return strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_annhttp_baca_saja")
	})
	model := "plain"
	s := seat{Code: "M02", Name: "GLM", Model: &model}

	done := make(chan string, 1)
	go func() {
		out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "mcp_annhttp_baca_saja", `{}`, true)
		done <- out
	}()
	select {
	case out := <-done:
		if !strings.Contains(out, "JALAN:baca_saja") {
			t.Fatalf("tool read-only HTTP harus jalan tanpa persetujuan, dapat %q", out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("tool read-only HTTP tidak selesai (mungkin menunggu persetujuan)")
	}
	if len(f.app.pendingApprovals()) != 0 {
		t.Fatalf("tool read-only HTTP tidak boleh membuat permintaan persetujuan, ada %d", len(f.app.pendingApprovals()))
	}

	old := approvalTimeout
	t.Cleanup(func() { approvalTimeout = old })
	approvalTimeout = 150 * time.Millisecond
	out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "mcp_annhttp_hapus_semua", `{}`, true)
	if !strings.Contains(out, "TIDAK dijalankan") {
		t.Fatalf("tool destruktif HTTP tanpa persetujuan harus ditolak, dapat %q", out)
	}
}
