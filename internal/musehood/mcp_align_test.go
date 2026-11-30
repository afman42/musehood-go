package musehood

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

// fakeMCPHTTPServer adalah server MCP streamable HTTP minimal:
// initialize (kapabilitas resources+prompts), tools/list berhalaman,
// tools/call, resources/list+read, prompts/list+get.
func fakeMCPHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		reply := func(result any) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sesi-uji")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
		}
		switch req.Method {
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "initialize":
			reply(map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"resources": map[string]any{}, "prompts": map[string]any{}},
				"serverInfo":      map[string]any{"name": "fake-http", "version": "1.0"},
			})
		case "tools/list":
			var params struct {
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(req.Params, &params)
			if params.Cursor == "" {
				reply(map[string]any{"tools": []any{
					map[string]any{"name": "echo_text", "description": "Gema teks", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []string{"text"}}},
				}, "nextCursor": "hal2"})
			} else {
				reply(map[string]any{"tools": []any{
					map[string]any{"name": "add", "description": "Jumlah dua angka", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}}}},
				}})
			}
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &params)
			text := "ECHO:" + fmt.Sprint(params.Arguments["text"])
			if params.Name == "add" {
				a, _ := params.Arguments["a"].(float64)
				b, _ := params.Arguments["b"].(float64)
				text = fmt.Sprintf("SUM:%v", a+b)
			}
			reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}})
		case "resources/list":
			reply(map[string]any{"resources": []any{map[string]any{"uri": "fake://catatan", "name": "Catatan", "description": "Catatan uji"}}})
		case "resources/read":
			reply(map[string]any{"contents": []any{map[string]any{"uri": "fake://catatan", "text": "ISI-CATATAN-UJI"}}})
		case "prompts/list":
			reply(map[string]any{"prompts": []any{map[string]any{"name": "sapa", "description": "Prompt sapaan"}}})
		case "prompts/get":
			reply(map[string]any{"messages": []any{map[string]any{"role": "user", "content": map[string]any{"type": "text", "text": "Halo dari prompt sapa"}}}})
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "error": map[string]any{"code": -32601, "message": "method tidak dikenal"}})
		}
	}))
}

func TestMCPRemoteHTTP(t *testing.T) {
	srv := fakeMCPHTTPServer(t)
	defer srv.Close()
	cfg := mcpServerConfig{Name: "remote", URL: srv.URL}
	tools, caps, err := mcpListToolsRaw(context.Background(), cfg)
	if err != nil {
		t.Fatalf("tools/list remote gagal: %v", err)
	}
	if len(tools) != 2 {
		t.Fatalf("pagination harus memuat 2 tool, dapat %d", len(tools))
	}
	if !caps.resources || !caps.prompts {
		t.Fatalf("kapabilitas harus terbaca: %+v", caps)
	}
	if len(tools[0].InputSchema) == 0 || !strings.Contains(string(tools[0].InputSchema), `"text"`) {
		t.Fatalf("inputSchema harus ikut: %s", tools[0].InputSchema)
	}
	out, err := mcpCallToolRaw(context.Background(), cfg, "add", map[string]any{"a": 2.0, "b": 3.0})
	if err != nil || out != "SUM:5" {
		t.Fatalf("tools/call remote: %q err %v", out, err)
	}
	res, err := mcpListResourcesRaw(context.Background(), cfg)
	if err != nil || !strings.Contains(res, "fake://catatan") {
		t.Fatalf("resources/list: %q err %v", res, err)
	}
	read, err := mcpReadResourceRaw(context.Background(), cfg, "fake://catatan")
	if err != nil || read != "ISI-CATATAN-UJI" {
		t.Fatalf("resources/read: %q err %v", read, err)
	}
	prompts, err := mcpListPromptsRaw(context.Background(), cfg)
	if err != nil || !strings.Contains(prompts, "sapa") {
		t.Fatalf("prompts/list: %q err %v", prompts, err)
	}
	got, err := mcpGetPromptRaw(context.Background(), cfg, "sapa", nil)
	if err != nil || !strings.Contains(got, "Halo dari prompt sapa") {
		t.Fatalf("prompts/get: %q err %v", got, err)
	}
	// Validasi remote: URL buruk ditolak, timeout di luar rentang ditolak.
	if err := validateMCPServer(mcpServerConfig{Name: "x", URL: "ftp://tidak-valid"}); err == nil {
		t.Fatal("URL non-http harus ditolak")
	}
	if err := validateMCPServer(mcpServerConfig{Name: "x", Command: "python3", TimeoutSec: 601}); err == nil {
		t.Fatal("timeout > 600 harus ditolak")
	}
}

func TestMCPNativeSchemaAndDisabled(t *testing.T) {
	f := setup(t, nil)
	srv := fakeMCPHTTPServer(t)
	defer srv.Close()
	f.api("POST", "/api/mcp-servers", object{"name": "remote", "url": srv.URL}, 200)
	waitFor(t, "tool MCP remote muncul", func() bool {
		tools := f.api("GET", "/api/tools", nil, 200)
		return strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_remote_echo_text") &&
			strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_remote_list_resources") &&
			strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_remote_get_prompt")
	})
	// Skema native memakai inputSchema asli server.
	schemas := f.app.mcpNativeSchemas(f.app.data.Settings.MCPServers)
	if !strings.Contains(string(schemas["mcp_remote_echo_text"]), `"text"`) {
		t.Fatalf("skema native MCP harus inputSchema asli: %v", schemas)
	}
	defs := nativeToolDefinitionsMCP("- mcp_remote_echo_text: Gema teks.", schemas)
	if len(defs) != 1 {
		t.Fatalf("satu definisi native diharapkan, dapat %d", len(defs))
	}
	params := fmt.Sprint(defs[0]["function"].(map[string]any)["parameters"])
	if !strings.Contains(params, "text") || strings.Contains(params, "arg") && !strings.Contains(params, "text") {
		t.Fatalf("parameter native harus dari inputSchema: %s", params)
	}
	// Nonaktifkan server: tool hilang dari tampilan.
	f.api("POST", "/api/mcp-servers", object{"name": "remote", "url": srv.URL, "disabled": true}, 200)
	tools := f.api("GET", "/api/tools", nil, 200)
	if strings.Contains(fmt.Sprint(tools["mcp"]), "mcp_remote_") {
		t.Fatalf("server nonaktif tidak boleh mengekspos tool: %v", tools["mcp"])
	}
	model := "plain"
	s := seat{Code: "M02", Name: "GLM", Model: &model}
	out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "mcp_remote_echo_text", `{"text":"x"}`, true)
	if !strings.Contains(out, "dinonaktifkan") && !strings.Contains(out, "tidak dikenal") {
		t.Fatalf("panggilan ke server nonaktif harus ditolak jelas: %q", out)
	}
	// Header rahasia tidak bocor di tampilan server.
	f.api("POST", "/api/mcp-servers", object{"name": "remote", "url": srv.URL, "headers": object{"Authorization": "Bearer rahasia-header-uji"}}, 200)
	out2 := f.api("GET", "/api/mcp-servers", nil, 200)
	if strings.Contains(fmt.Sprint(out2), "rahasia-header-uji") {
		t.Fatal("nilai header MCP bocor di GET")
	}
	if !strings.Contains(fmt.Sprint(out2), "Authorization") {
		t.Fatalf("nama header harus tampil: %v", out2)
	}
}

func TestChatRefsFileAndBang(t *testing.T) {
	f := setup(t, nil)
	if err := os.MkdirAll(f.app.sandboxDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.app.sandboxDir(), "catatan.txt"), []byte("ISI-BERKAS-UJI-123"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := f.app.expandOwnerMessage(context.Background(), "Tolong ringkas @catatan.txt untuk saya")
	if !strings.Contains(out, "ISI-BERKAS-UJI-123") {
		t.Fatalf("@file harus diperluas: %q", out)
	}
	// Mention kursi tanpa berkas bernama sama tidak disentuh.
	out = f.app.expandOwnerMessage(context.Background(), "@Plamo halo")
	if strings.Contains(out, "Isi berkas") {
		t.Fatalf("mention kursi tidak boleh diperluas: %q", out)
	}
	// !cmd allowlist dijalankan dan keluarannya dilampirkan.
	out = f.app.expandOwnerMessage(context.Background(), "!echo halo-bang")
	if !strings.Contains(out, "halo-bang") || !strings.Contains(out, "Keluaran perintah") {
		t.Fatalf("!cmd harus dijalankan: %q", out)
	}
	// !cmd di luar allowlist ditolak oleh allowlist (bukan dijalankan).
	out = f.app.expandOwnerMessage(context.Background(), "!rm -rf /")
	if !strings.Contains(out, "Error") {
		t.Fatalf("!cmd berbahaya harus ditolak allowlist: %q", out)
	}
}

func TestSlashTemplateCommand(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/templates", object{"name": "rapat", "seats": []string{"M01"}, "instruction": "Bahas singkat."}, 201)
	out := f.api("POST", "/api/message", object{"text": "/rapat agenda besok"}, 202)
	if fmt.Sprint(out) == "" {
		t.Fatal("slash command harus membuat job")
	}
	found := false
	for _, m := range f.app.data.Messages {
		if m.Text == "agenda besok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("pesan template dari slash command tidak ditemukan: %+v", f.app.data.Messages)
	}
	// Slash tanpa teks ditolak jelas.
	f.api("POST", "/api/message", object{"text": "/rapat"}, 400)
}

func TestToolHooksWebhook(t *testing.T) {
	events := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		events <- fmt.Sprint(payload["event"]) + ":" + fmt.Sprint(payload["tool"])
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{"webhookUrl": srv.URL, "webhookEnabled": true, "toolHooks": true}}, 200)
	model := "plain"
	s := seat{Code: "M02", Name: "GLM", Model: &model}
	out, _ := f.app.runTool(context.Background(), toolCfg(f), s, "current_time", "", true)
	if out == "" {
		t.Fatal("tool harus tetap berjalan")
	}
	got := map[string]bool{}
	deadline := time.After(10 * time.Second)
	for !(got["tool.pre:current_time"] && got["tool.post:current_time"]) {
		select {
		case e := <-events:
			got[e] = true
		case <-deadline:
			t.Fatalf("peristiwa hook tidak lengkap: %v", got)
		}
	}
}
