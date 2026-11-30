package musehood

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// --- Dukungan MCP (Model Context Protocol, client stdio) ---
//
// Server MCP dikonfigurasi di settings.MCPServers (maks 5). Client
// menjalankan proses server PER PANGGILAN (initialize → tools/list atau
// tools/call → proses dimatikan) agar sederhana dan aman: tidak ada
// proses latar yang tertinggal. Daftar tool di-cache 60 detik per
// server agar instruksi kursi tidak men-spawn proses terus-menerus.
// Tool MCP diekspos ke kursi sebagai mcp_<server>_<tool>; setiap
// panggilan memerlukan persetujuan pemilik (kind "mcp") karena tool
// eksternal dapat melakukan apa saja. Nilai env server tidak pernah
// keluar lewat state/cadangan/API daftar (hanya nama kuncinya).

const (
	maxMCPServers      = 5
	maxMCPToolsPerSrv  = 50
	mcpListTimeout     = 15 * time.Second
	mcpCallTimeout     = 60 * time.Second
	mcpCacheTTL        = 60 * time.Second
	mcpProtocolVersion = "2024-11-05"
)

var (
	mcpServerNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)
	mcpEnvKeyPattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	mcpToolSanitize      = regexp.MustCompile(`[^a-z0-9_]+`)
)

// mcpServerConfig adalah konfigurasi satu server MCP. Dua jenis
// transport (mengikuti opencode): lokal stdio (Command/Args/Env/Cwd)
// dan remote streamable HTTP (URL/Headers). Disabled mematikan
// server tanpa menghapusnya; TimeoutSec menimpa timeout bawaan.
type mcpServerConfig struct {
	Name       string            `json:"name"`
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Cwd        string            `json:"cwd,omitempty"`
	URL        string            `json:"url,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Disabled   bool              `json:"disabled,omitempty"`
	TimeoutSec int               `json:"timeoutSec,omitempty"`
}

// isRemote: server remote bila URL terisi (transport streamable HTTP).
func (c mcpServerConfig) isRemote() bool { return strings.TrimSpace(c.URL) != "" }

func (c mcpServerConfig) listTimeout() time.Duration {
	if c.TimeoutSec > 0 {
		return time.Duration(c.TimeoutSec) * time.Second
	}
	return mcpListTimeout
}

func (c mcpServerConfig) callTimeout() time.Duration {
	if c.TimeoutSec > 0 {
		return time.Duration(c.TimeoutSec) * time.Second
	}
	return mcpCallTimeout
}

// mcpToolDef adalah satu tool dari tools/list server MCP.
type mcpToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// mcpCaps adalah kapabilitas server dari hasil initialize.
type mcpCaps struct {
	resources bool
	prompts   bool
}

type mcpCacheEntry struct {
	tools []mcpToolDef
	caps  mcpCaps
	err   error
	at    time.Time
}

// mcpToolView adalah tampilan satu tool MCP untuk GET /api/tools.
type mcpToolView struct {
	Name        string          `json:"name"` // nama terekspos: mcp_<server>_<tool>
	Server      string          `json:"server"`
	Tool        string          `json:"tool"`
	Description string          `json:"description,omitempty"`
	Source      string          `json:"source"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

func validateMCPServer(cfg mcpServerConfig) error {
	if !mcpServerNamePattern.MatchString(cfg.Name) {
		return problem(400, "Nama server MCP tidak valid (huruf kecil diawali huruf, angka, _, maks 31 karakter).")
	}
	if cfg.TimeoutSec < 0 || cfg.TimeoutSec > 600 {
		return problem(400, "Timeout server MCP harus 0 (bawaan) sampai 600 detik.")
	}
	if len(cfg.Cwd) > 500 {
		return problem(400, "Folder kerja server MCP maksimal 500 karakter.")
	}
	if cfg.isRemote() {
		u, err := url.Parse(strings.TrimSpace(cfg.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return problem(400, "URL server MCP remote harus http/https yang valid.")
		}
		if len(cfg.URL) > 2000 {
			return problem(400, "URL server MCP maksimal 2000 karakter.")
		}
		if len(cfg.Headers) > 20 {
			return problem(400, "Header server MCP maksimal 20.")
		}
		for key, value := range cfg.Headers {
			if strings.TrimSpace(key) == "" || len(key) > 200 {
				return problem(400, "Nama header MCP tidak valid.")
			}
			if len(value) > 2000 {
				return problem(400, "Nilai header MCP maksimal 2000 karakter.")
			}
		}
		return nil
	}
	if strings.TrimSpace(cfg.Command) == "" || len(cfg.Command) > 500 {
		return problem(400, "Perintah server MCP wajib diisi (maks 500 karakter).")
	}
	if len(cfg.Args) > 20 {
		return problem(400, "Argumen server MCP maksimal 20.")
	}
	for _, arg := range cfg.Args {
		if len(arg) > 500 {
			return problem(400, "Argumen server MCP maksimal 500 karakter per argumen.")
		}
	}
	if len(cfg.Env) > 20 {
		return problem(400, "Variabel env server MCP maksimal 20.")
	}
	for key, value := range cfg.Env {
		if !mcpEnvKeyPattern.MatchString(key) {
			return problem(400, "Nama variabel env tidak valid: "+key)
		}
		if len(value) > 2000 {
			return problem(400, "Nilai variabel env maksimal 2000 karakter.")
		}
	}
	return nil
}

// sanitizeMCPToolName mengubah nama tool MCP menjadi bagian nama tool
// kursi yang valid ([a-z0-9_]).
func sanitizeMCPToolName(name string) string {
	out := mcpToolSanitize.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "_")
	out = strings.Trim(out, "_")
	if out == "" {
		out = "tool"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func mcpExposedName(server, tool string) string {
	return "mcp_" + server + "_" + sanitizeMCPToolName(tool)
}

// --- CRUD (dipanggil dengan a.mu terkunci) ---

func (a *App) mcpServerViewsLocked() []map[string]any {
	views := []map[string]any{}
	for _, cfg := range a.data.Settings.MCPServers {
		keys := make([]string, 0, len(cfg.Env))
		for key := range cfg.Env {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		headerKeys := make([]string, 0, len(cfg.Headers))
		for key := range cfg.Headers {
			headerKeys = append(headerKeys, key)
		}
		slices.Sort(headerKeys)
		args := cfg.Args
		if args == nil {
			args = []string{}
		}
		kind := "local"
		if cfg.isRemote() {
			kind = "remote"
		}
		views = append(views, map[string]any{
			"name": cfg.Name, "type": kind, "command": cfg.Command, "args": args, "envKeys": keys,
			"cwd": cfg.Cwd, "url": cfg.URL, "headerKeys": headerKeys,
			"disabled": cfg.Disabled, "timeoutSec": cfg.TimeoutSec,
		})
	}
	return views
}

func (a *App) upsertMCPServerLocked(input mcpServerConfig) error {
	if err := validateMCPServer(input); err != nil {
		return err
	}
	servers := a.data.Settings.MCPServers
	for i := range servers {
		if servers[i].Name == input.Name {
			if input.Env == nil {
				input.Env = servers[i].Env // env tidak dikirim = pertahankan
			}
			if input.Headers == nil {
				input.Headers = servers[i].Headers // header tidak dikirim = pertahankan
			}
			servers[i] = input
			a.data.Settings.MCPServers = servers
			for _, value := range input.Env {
				a.rememberKeyLocked(value)
			}
			for _, value := range input.Headers {
				a.rememberKeyLocked(value)
			}
			a.invalidateMCPCache(input.Name)
			return a.saveLocked()
		}
	}
	if len(servers) >= maxMCPServers {
		return problem(400, fmt.Sprintf("Maksimal %d server MCP.", maxMCPServers))
	}
	a.data.Settings.MCPServers = append(servers, input)
	for _, value := range input.Env {
		a.rememberKeyLocked(value)
	}
	for _, value := range input.Headers {
		a.rememberKeyLocked(value)
	}
	a.invalidateMCPCache(input.Name)
	return a.saveLocked()
}

func (a *App) deleteMCPServerLocked(name string) error {
	servers := a.data.Settings.MCPServers
	for i := range servers {
		if servers[i].Name == name {
			a.data.Settings.MCPServers = append(servers[:i], servers[i+1:]...)
			a.invalidateMCPCache(name)
			return a.saveLocked()
		}
	}
	return problem(404, "Server MCP tidak ditemukan.")
}

func (a *App) invalidateMCPCache(name string) {
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	for key := range a.mcpCache {
		if strings.HasPrefix(key, name+"\x00") {
			delete(a.mcpCache, key)
		}
	}
}

// --- Client JSON-RPC stdio (proses per panggilan) ---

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
		line, err := s.reader.ReadString('\n')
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
		Capabilities struct {
			Resources json.RawMessage `json:"resources"`
			Prompts   json.RawMessage `json:"prompts"`
		} `json:"capabilities"`
	}
	_ = json.Unmarshal(raw, &result)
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

// mcpToolsFor mengambil daftar tool satu server dari cache (60 dtk).
// Fungsi ini TIDAK pernah men-spawn proses secara sinkron: pemanggil
// sering memegang a.mu (instruksi kursi, /api/tools), jadi cache yang
// kosong/kedaluwarsa di-refresh di goroutine latar belakang dan hasil
// lama (atau kosong) dikembalikan segera.
func (a *App) mcpToolsFor(cfg mcpServerConfig) []mcpToolDef {
	key := cfg.Name + "\x00" + cfg.Command + "\x00" + strings.Join(cfg.Args, "\x00")
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	if a.mcpCache == nil {
		a.mcpCache = map[string]mcpCacheEntry{}
	}
	if a.mcpRefreshing == nil {
		a.mcpRefreshing = map[string]bool{}
	}
	entry, ok := a.mcpCache[key]
	stale := !ok || time.Since(entry.at) >= mcpCacheTTL
	if stale && !a.mcpRefreshing[key] {
		a.mcpRefreshing[key] = true
		go a.refreshMCPTools(key, cfg)
	}
	return entry.tools
}

func (a *App) refreshMCPTools(key string, cfg mcpServerConfig) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	tools, caps, err := mcpListToolsRaw(ctx, cfg)
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	if a.mcpCache == nil {
		a.mcpCache = map[string]mcpCacheEntry{}
	}
	a.mcpCache[key] = mcpCacheEntry{tools: tools, caps: caps, err: err, at: time.Now()}
	delete(a.mcpRefreshing, key)
}

// mcpCapsFor mengambil kapabilitas server dari cache.
func (a *App) mcpCapsFor(cfg mcpServerConfig) mcpCaps {
	key := cfg.Name + "\x00" + cfg.Command + "\x00" + strings.Join(cfg.Args, "\x00")
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	return a.mcpCache[key].caps
}

// mcpToolsForSync mengambil daftar tool secara sinkron (dipakai jalur
// panggilan tool yang tidak memegang a.mu, agar tool yang baru
// dikonfigurasi tetap ditemukan).
func (a *App) mcpToolsForSync(ctx context.Context, cfg mcpServerConfig) []mcpToolDef {
	tools := a.mcpToolsFor(cfg)
	if len(tools) > 0 {
		return tools
	}
	fresh, caps, err := mcpListToolsRaw(ctx, cfg)
	key := cfg.Name + "\x00" + cfg.Command + "\x00" + strings.Join(cfg.Args, "\x00")
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	if a.mcpCache == nil {
		a.mcpCache = map[string]mcpCacheEntry{}
	}
	a.mcpCache[key] = mcpCacheEntry{tools: fresh, caps: caps, err: err, at: time.Now()}
	return fresh
}

// mcpToolViews mendaftar semua tool MCP terekspos dari daftar server
// yang diberikan (tanpa mengunci a.mu). Server nonaktif dilewati.
// Bila server mengiklankan resources/prompts, pseudo-tool-nya ikut
// terekspos (mcp_<srv>_list_resources, _read_resource, _list_prompts,
// _get_prompt).
func (a *App) mcpToolViews(servers []mcpServerConfig) []mcpToolView {
	views := []mcpToolView{}
	for _, cfg := range servers {
		if cfg.Disabled {
			continue
		}
		for _, tool := range a.mcpToolsFor(cfg) {
			views = append(views, mcpToolView{
				Name:        mcpExposedName(cfg.Name, tool.Name),
				Server:      cfg.Name,
				Tool:        tool.Name,
				Description: tool.Description,
				Source:      "mcp",
				InputSchema: tool.InputSchema,
			})
		}
		caps := a.mcpCapsFor(cfg)
		if caps.resources {
			views = append(views,
				mcpToolView{Name: "mcp_" + cfg.Name + "_list_resources", Server: cfg.Name, Tool: "resources/list", Description: "Daftar resource MCP server " + cfg.Name, Source: "mcp"},
				mcpToolView{Name: "mcp_" + cfg.Name + "_read_resource", Server: cfg.Name, Tool: "resources/read", Description: "Baca resource MCP server " + cfg.Name + " (argumen {\"uri\":\"...\"})", Source: "mcp", InputSchema: json.RawMessage(`{"type":"object","properties":{"uri":{"type":"string"}},"required":["uri"]}`)},
			)
		}
		if caps.prompts {
			views = append(views,
				mcpToolView{Name: "mcp_" + cfg.Name + "_list_prompts", Server: cfg.Name, Tool: "prompts/list", Description: "Daftar prompt MCP server " + cfg.Name, Source: "mcp"},
				mcpToolView{Name: "mcp_" + cfg.Name + "_get_prompt", Server: cfg.Name, Tool: "prompts/get", Description: "Ambil prompt MCP server " + cfg.Name + " (argumen {\"name\":\"...\",\"arguments\":{}})", Source: "mcp", InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"},"arguments":{"type":"object"}},"required":["name"]}`)},
			)
		}
	}
	return views
}

// mcpNativeSchemas memetakan nama tool MCP terekspos → inputSchema
// asli dari server (untuk definisi native tools[]).
func (a *App) mcpNativeSchemas(servers []mcpServerConfig) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, view := range a.mcpToolViews(servers) {
		if len(view.InputSchema) > 0 {
			out[view.Name] = view.InputSchema
		}
	}
	return out
}

// mcpSchemaProps merangkum nama properti inputSchema untuk baris
// instruksi teks (agar model tahu argumen yang diharapkan).
func mcpSchemaProps(schema json.RawMessage) string {
	if len(schema) == 0 {
		return ""
	}
	var parsed struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if json.Unmarshal(schema, &parsed) != nil || len(parsed.Properties) == 0 {
		return ""
	}
	names := make([]string, 0, len(parsed.Properties))
	for name := range parsed.Properties {
		names = append(names, name)
	}
	slices.Sort(names)
	return " Properti argumen: " + strings.Join(names, ", ") + "."
}

// mcpInstructionLines adalah baris instruksi tool MCP untuk system
// prompt kursi (juga menjadi definisi tool native).
func (a *App) mcpInstructionLines(s seat, servers []mcpServerConfig) string {
	views := a.mcpToolViews(servers)
	var lines []string
	for _, view := range views {
		if s.toolDisabled(view.Name) {
			continue
		}
		desc := strings.TrimSpace(view.Description)
		if desc == "" {
			desc = "Tool MCP dari server " + view.Server
		}
		lines = append(lines, fmt.Sprintf("- %s: %s. Argumen: JSON objek argumen tool (mis. {\"path\":\"/tmp\"}), atau kosongkan.%s Memerlukan persetujuan pemilik.", view.Name, desc, mcpSchemaProps(view.InputSchema)))
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n" + strings.Join(lines, "\n")
}

// runMCPTool menjalankan satu panggilan tool MCP dengan persetujuan
// pemilik (kind "mcp"). cfg adalah settings aktif pekerjaan ini.
func (a *App) runMCPTool(ctx context.Context, cfg settings, s seat, name, arg string) string {
	// Pseudo-tool resources/prompts + server nonaktif.
	for i := range cfg.MCPServers {
		server := cfg.MCPServers[i]
		prefix := "mcp_" + server.Name + "_"
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if server.Disabled {
			return fmt.Sprintf("Server MCP %q sedang dinonaktifkan.", server.Name)
		}
		rest := strings.TrimPrefix(name, prefix)
		arguments := map[string]any{}
		if trimmed := strings.TrimSpace(arg); trimmed != "" {
			if json.Unmarshal([]byte(trimmed), &arguments) != nil {
				arguments = map[string]any{"arg": trimmed}
			}
		}
		var result string
		var err error
		detail := ""
		switch rest {
		case "list_resources":
			detail = "MCP " + server.Name + "/resources/list"
			if !a.requestApproval(ctx, s, "mcp", "", detail) {
				return fmt.Sprintf("Panggilan MCP TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
			}
			result, err = mcpListResourcesRaw(ctx, server)
		case "read_resource":
			uri, _ := arguments["uri"].(string)
			if uri == "" {
				uri, _ = arguments["arg"].(string)
			}
			if uri == "" {
				return "Argumen uri wajib diisi untuk read_resource."
			}
			detail = "MCP " + server.Name + "/resources/read: " + truncateRunes(uri, 200)
			if !a.requestApproval(ctx, s, "mcp", "", detail) {
				return fmt.Sprintf("Panggilan MCP TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
			}
			result, err = mcpReadResourceRaw(ctx, server, uri)
		case "list_prompts":
			detail = "MCP " + server.Name + "/prompts/list"
			if !a.requestApproval(ctx, s, "mcp", "", detail) {
				return fmt.Sprintf("Panggilan MCP TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
			}
			result, err = mcpListPromptsRaw(ctx, server)
		case "get_prompt":
			pname, _ := arguments["name"].(string)
			if pname == "" {
				pname, _ = arguments["arg"].(string)
			}
			if pname == "" {
				return "Argumen name wajib diisi untuk get_prompt."
			}
			pargs, _ := arguments["arguments"].(map[string]any)
			detail = "MCP " + server.Name + "/prompts/get: " + truncateRunes(pname, 200)
			if !a.requestApproval(ctx, s, "mcp", "", detail) {
				return fmt.Sprintf("Panggilan MCP TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
			}
			result, err = mcpGetPromptRaw(ctx, server, pname, pargs)
		default:
			continue
		}
		if err != nil {
			return "Error: panggilan MCP gagal: " + err.Error()
		}
		return result
	}
	var view *mcpToolView
	var serverCfg *mcpServerConfig
	for i := range cfg.MCPServers {
		server := cfg.MCPServers[i]
		if server.Disabled {
			continue
		}
		for _, tool := range a.mcpToolsForSync(ctx, server) {
			if mcpExposedName(server.Name, tool.Name) == name {
				view = &mcpToolView{Name: name, Server: server.Name, Tool: tool.Name, Description: tool.Description, Source: "mcp"}
				serverCfg = &server
				break
			}
		}
		if view != nil {
			break
		}
	}
	if view == nil || serverCfg == nil {
		return fmt.Sprintf("Tool %q tidak dikenal (server MCP tidak terkonfigurasi atau tool tidak tersedia).", name)
	}
	arguments := map[string]any{}
	trimmed := strings.TrimSpace(arg)
	if trimmed != "" {
		if json.Unmarshal([]byte(trimmed), &arguments) != nil {
			arguments = map[string]any{"arg": trimmed}
		}
	}
	detail := fmt.Sprintf("MCP %s/%s: %s", view.Server, view.Tool, truncateRunes(trimmed, 300))
	if !a.requestApproval(ctx, s, "mcp", "", detail) {
		return fmt.Sprintf("Panggilan MCP TIDAK dijalankan: pemilik menolak atau tidak menyetujui dalam %d detik.", int(approvalTimeout.Seconds()))
	}
	result, err := mcpCallToolRaw(ctx, *serverCfg, view.Tool, arguments)
	if err != nil {
		return "Error: panggilan MCP gagal: " + err.Error()
	}
	return result
}
