package musehood

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpRPCResponse struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *mcpRPCError    `json:"error"`
}

// mcpSession adalah satu proses server MCP yang hidup selama satu
// rangkaian permintaan (initialize + satu permintaan utama).
type mcpSession struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	nextID int
}

func startMCPSession(ctx context.Context, cfg mcpServerConfig) (*mcpSession, error) {
	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	env := os.Environ()
	for key, value := range cfg.Env {
		env = append(env, key+"="+value)
	}
	cmd.Env = env
	if strings.TrimSpace(cfg.Cwd) != "" {
		cmd.Dir = cfg.Cwd
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &mcpSession{cmd: cmd, stdin: stdin, reader: bufio.NewReaderSize(stdout, 64*1024), nextID: 1}, nil
}

func (s *mcpSession) close() {
	_ = s.stdin.Close()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	_ = s.cmd.Wait()
}

func (s *mcpSession) notify(method string) error {
	return s.send(map[string]any{"jsonrpc": "2.0", "method": method})
}

func (s *mcpSession) send(payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.stdin.Write(append(raw, '\n'))
	return err
}

// call mengirim satu permintaan dan menunggu respons ber-id sama
// (pesan lain/notifikasi dilewati).
func (s *mcpSession) call(method string, params any) (json.RawMessage, error) {
	id := s.nextID
	s.nextID++
	if err := s.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		line, err := readBoundedLine(s.reader, 16*1024*1024)
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			var resp mcpRPCResponse
			if json.Unmarshal([]byte(trimmed), &resp) == nil && resp.ID != nil && *resp.ID == id {
				if resp.Error != nil {
					return nil, fmt.Errorf("server MCP menolak %s: %s", method, resp.Error.Message)
				}
				return resp.Result, nil
			}
		}
		if err != nil {
			return nil, fmt.Errorf("koneksi server MCP terputus saat %s", method)
		}
	}
}

// mcpTransport adalah satu sesi MCP (stdio lokal atau streamable
// HTTP remote) untuk satu rangkaian permintaan.
type mcpTransport interface {
	call(method string, params any) (json.RawMessage, error)
	notify(method string) error
	close()
}

func openMCPTransport(ctx context.Context, cfg mcpServerConfig) (mcpTransport, error) {
	if cfg.isRemote() {
		return &mcpHTTPSession{ctx: ctx, cfg: cfg, nextID: 1, client: &http.Client{}}, nil
	}
	return startMCPSession(ctx, cfg)
}

// mcpSupportedProtocolVersions adalah revisi protokol MCP yang
// didukung klien ini. Server membalas protocolVersion yang sama
// dengan permintaan bila didukung, atau revisi lain yang
// didukungnya; klien berhenti bila revisi balasan tidak ada di
// daftar ini (negosiasi versi spesifikasi MCP).
var mcpSupportedProtocolVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

// mcpInitialize menjalankan handshake initialize dan mengembalikan
// kapabilitas server (resources/prompts).
func mcpInitialize(t mcpTransport) (mcpCaps, error) {
	raw, err := t.call("initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "musehood-go", "version": "1.0"},
	})
	if err != nil {
		return mcpCaps{}, err
	}
	var result struct {
		ProtocolVersion string `json:"protocolVersion"`
		Capabilities    struct {
			Resources json.RawMessage `json:"resources"`
			Prompts   json.RawMessage `json:"prompts"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return mcpCaps{}, fmt.Errorf("respons initialize server MCP tidak valid: %v", err)
	}
	if !mcpSupportedProtocolVersions[result.ProtocolVersion] {
		return mcpCaps{}, fmt.Errorf("server MCP memakai protocolVersion %q yang tidak didukung klien ini (didukung: 2024-11-05, 2025-03-26, 2025-06-18)", result.ProtocolVersion)
	}
	caps := mcpCaps{resources: len(result.Capabilities.Resources) > 0, prompts: len(result.Capabilities.Prompts) > 0}
	if err := t.notify("notifications/initialized"); err != nil {
		return caps, err
	}
	return caps, nil
}

// mcpHTTPSession adalah client streamable HTTP (POST JSON-RPC;
// respons JSON polos atau SSE; Mcp-Session-Id diteruskan).
type mcpHTTPSession struct {
	ctx       context.Context
	cfg       mcpServerConfig
	nextID    int
	sessionID string
	client    *http.Client
}

func (s *mcpHTTPSession) close() {}

func (s *mcpHTTPSession) post(payload map[string]any) (*http.Response, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(s.ctx, http.MethodPost, strings.TrimSpace(s.cfg.URL), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcpProtocolVersion)
	for key, value := range s.cfg.Headers {
		req.Header.Set(key, value)
	}
	if s.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", s.sessionID)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
		s.sessionID = id
	}
	return resp, nil
}

func (s *mcpHTTPSession) notify(method string) error {
	resp, err := s.post(map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}

func (s *mcpHTTPSession) call(method string, params any) (json.RawMessage, error) {
	id := s.nextID
	s.nextID++
	resp, err := s.post(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("server MCP remote menolak %s: HTTP %d", method, resp.StatusCode)
	}
	// Respons bisa JSON polos atau aliran SSE (baris "data: ...").
	candidates := []string{string(body)}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") || strings.Contains(string(body), "data:") {
		candidates = candidates[:0]
		for _, line := range strings.Split(string(body), "\n") {
			if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
				candidates = append(candidates, strings.TrimSpace(data))
			}
		}
	}
	for _, cand := range candidates {
		var rpc mcpRPCResponse
		if json.Unmarshal([]byte(cand), &rpc) == nil && rpc.ID != nil && *rpc.ID == id {
			if rpc.Error != nil {
				return nil, fmt.Errorf("server MCP menolak %s: %s", method, rpc.Error.Message)
			}
			return rpc.Result, nil
		}
	}
	return nil, fmt.Errorf("respons server MCP remote untuk %s tidak memuat hasil", method)
}

// mcpListToolsRaw membuka transport, initialize, lalu tools/list
// (mengikuti pagination nextCursor sampai habis/maksimum).
func mcpListToolsRaw(ctx context.Context, cfg mcpServerConfig) ([]mcpToolDef, mcpCaps, error) {
	runCtx, cancel := context.WithTimeout(ctx, cfg.listTimeout())
	defer cancel()
	transport, err := openMCPTransport(runCtx, cfg)
	if err != nil {
		return nil, mcpCaps{}, err
	}
	defer transport.close()
	caps, err := mcpInitialize(transport)
	if err != nil {
		return nil, caps, err
	}
	var tools []mcpToolDef
	cursor := ""
	for page := 0; page < 10; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := transport.call("tools/list", params)
		if err != nil {
			return nil, caps, err
		}
		var result struct {
			Tools      []mcpToolDef `json:"tools"`
			NextCursor string       `json:"nextCursor"`
		}
		if json.Unmarshal(raw, &result) != nil {
			return nil, caps, fmt.Errorf("respons tools/list tidak valid")
		}
		tools = append(tools, result.Tools...)
		if result.NextCursor == "" || len(tools) >= maxMCPToolsPerSrv {
			break
		}
		cursor = result.NextCursor
	}
	if len(tools) > maxMCPToolsPerSrv {
		tools = tools[:maxMCPToolsPerSrv]
	}
	return tools, caps, nil
}

// mcpCallRaw membuka transport + initialize lalu satu permintaan.
func mcpCallRaw(ctx context.Context, cfg mcpServerConfig, method string, params any) (json.RawMessage, error) {
	runCtx, cancel := context.WithTimeout(ctx, cfg.callTimeout())
	defer cancel()
	transport, err := openMCPTransport(runCtx, cfg)
	if err != nil {
		return nil, err
	}
	defer transport.close()
	if _, err := mcpInitialize(transport); err != nil {
		return nil, err
	}
	return transport.call(method, params)
}

// mcpCallToolRaw menjalankan satu tools/call.
func mcpCallToolRaw(ctx context.Context, cfg mcpServerConfig, toolName string, arguments map[string]any) (string, error) {
	raw, err := mcpCallRaw(ctx, cfg, "tools/call", map[string]any{"name": toolName, "arguments": arguments})
	if err != nil {
		return "", err
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return truncateToolResult(string(raw)), nil
	}
	var texts []string
	for _, item := range result.Content {
		if item.Type == "text" && item.Text != "" {
			texts = append(texts, item.Text)
		}
	}
	text := strings.Join(texts, "\n")
	if text == "" {
		text = string(raw)
	}
	if result.IsError {
		return "", fmt.Errorf("%s", truncateRunes(text, 500))
	}
	return truncateToolResult(text), nil
}

// mcpListResourcesRaw / mcpReadResourceRaw / mcpListPromptsRaw /
// mcpGetPromptRaw: resources + prompts MCP (diekspos sebagai
// pseudo-tool bila server mengiklankan kapabilitasnya).
func mcpListResourcesRaw(ctx context.Context, cfg mcpServerConfig) (string, error) {
	raw, err := mcpCallRaw(ctx, cfg, "resources/list", map[string]any{})
	if err != nil {
		return "", err
	}
	var result struct {
		Resources []struct {
			URI         string `json:"uri"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"resources"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return truncateToolResult(string(raw)), nil
	}
	var lines []string
	for _, r := range result.Resources {
		line := r.URI
		if r.Name != "" {
			line += " (" + r.Name + ")"
		}
		if r.Description != "" {
			line += ": " + r.Description
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "(tidak ada resource)", nil
	}
	return truncateToolResult(strings.Join(lines, "\n")), nil
}

func mcpReadResourceRaw(ctx context.Context, cfg mcpServerConfig, uri string) (string, error) {
	raw, err := mcpCallRaw(ctx, cfg, "resources/read", map[string]any{"uri": uri})
	if err != nil {
		return "", err
	}
	var result struct {
		Contents []struct {
			Text string `json:"text"`
		} `json:"contents"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return truncateToolResult(string(raw)), nil
	}
	var texts []string
	for _, c := range result.Contents {
		if c.Text != "" {
			texts = append(texts, c.Text)
		}
	}
	if len(texts) == 0 {
		return truncateToolResult(string(raw)), nil
	}
	return truncateToolResult(strings.Join(texts, "\n")), nil
}

func mcpListPromptsRaw(ctx context.Context, cfg mcpServerConfig) (string, error) {
	raw, err := mcpCallRaw(ctx, cfg, "prompts/list", map[string]any{})
	if err != nil {
		return "", err
	}
	var result struct {
		Prompts []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"prompts"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return truncateToolResult(string(raw)), nil
	}
	var lines []string
	for _, p := range result.Prompts {
		line := p.Name
		if p.Description != "" {
			line += ": " + p.Description
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "(tidak ada prompt)", nil
	}
	return truncateToolResult(strings.Join(lines, "\n")), nil
}

func mcpGetPromptRaw(ctx context.Context, cfg mcpServerConfig, name string, arguments map[string]any) (string, error) {
	raw, err := mcpCallRaw(ctx, cfg, "prompts/get", map[string]any{"name": name, "arguments": arguments})
	if err != nil {
		return "", err
	}
	var result struct {
		Messages []struct {
			Role    string `json:"role"`
			Content struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return truncateToolResult(string(raw)), nil
	}
	var lines []string
	for _, m := range result.Messages {
		if m.Content.Text != "" {
			lines = append(lines, m.Role+": "+m.Content.Text)
		}
	}
	if len(lines) == 0 {
		return truncateToolResult(string(raw)), nil
	}
	return truncateToolResult(strings.Join(lines, "\n")), nil
}
