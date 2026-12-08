package musehood

// Fitur pendalaman grup B (Gateway): circuit breaker per provider (7),
// retry + backoff (8), dan tool-calling native openai (10). Streaming
// anthropic/gemini/ollama (9) sudah ada di stream.go; load balancing
// (12) ada di engine.go.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// --- Circuit breaker (fitur 7) ---

const breakerFailureThreshold = 5

// breakerOpenDuration adalah lama breaker terbuka sebelum percobaan
// half-open. Variabel paket agar tes bisa memperpendeknya.
var breakerOpenDuration = 60 * time.Second

type circuitBreaker struct {
	failures      int
	openUntil     time.Time
	halfOpenTrial bool
}

// breakerKeyForURL menurunkan kunci breaker (skema+host) dari URL target.
func breakerKeyForURL(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return target
	}
	return u.Scheme + "://" + u.Host
}

// countedGatewayFailure menentukan apakah error gateway dihitung sebagai
// kegagalan provider untuk breaker dan layak di-retry: error transport
// (502 dari lapisan gateway), 429, dan 5xx. 4xx lain (400/401/404…)
// adalah kesalahan permintaan, bukan kesehatan provider.
func countedGatewayFailure(err error) bool {
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.status == http.StatusTooManyRequests || apiErr.status >= 500
}

// breakerAllow memeriksa apakah panggilan ke host boleh jalan. Bila
// breaker terbuka, panggilan langsung gagal cepat; setelah jeda, satu
// panggilan percobaan (half-open) diizinkan.
func (a *App) breakerAllow(key string) error {
	a.breakerMu.Lock()
	defer a.breakerMu.Unlock()
	b := a.breakers[key]
	if b == nil {
		return nil
	}
	if b.failures < breakerFailureThreshold {
		return nil
	}
	if time.Now().Before(b.openUntil) {
		return problem(503, "Circuit breaker provider terbuka karena kegagalan berurutan; coba lagi nanti.")
	}
	if b.halfOpenTrial {
		return problem(503, "Circuit breaker provider sedang percobaan half-open; coba lagi nanti.")
	}
	b.halfOpenTrial = true
	return nil
}

// breakerRecord mencatat hasil akhir satu panggilan logis (setelah retry).
// Sesudah kegagalan yang terhitung, status kesehatan provider diperbarui
// (titik kursi) lewat cek ulang yang dibatasi laju.
func (a *App) breakerRecord(key string, err error) {
	if a.breakerRecordLocked(key, err) {
		a.scheduleHealthRecheck(key)
	}
}

// breakerRecordLocked adalah inti breakerRecord; mengembalikan true bila
// kegagalan terhitung dicatat (sinyal untuk cek kesehatan ulang).
func (a *App) breakerRecordLocked(key string, err error) bool {
	a.breakerMu.Lock()
	defer a.breakerMu.Unlock()
	if a.breakers == nil {
		a.breakers = map[string]*circuitBreaker{}
	}
	b := a.breakers[key]
	if b == nil {
		b = &circuitBreaker{}
		a.breakers[key] = b
	}
	if err == nil {
		b.failures = 0
		b.openUntil = time.Time{}
		b.halfOpenTrial = false
		return false
	}
	if !countedGatewayFailure(err) {
		// Error permintaan (4xx): bukan sinyal kesehatan; lepaskan slot
		// percobaan half-open agar panggilan berikutnya bisa mencoba.
		b.halfOpenTrial = false
		return false
	}
	b.failures++
	b.halfOpenTrial = false
	if b.failures >= breakerFailureThreshold {
		b.openUntil = time.Now().Add(breakerOpenDuration)
	}
	return true
}

// breakerState mengembalikan status breaker untuk satu BaseURL provider:
// "closed", "open", atau "half-open" (fitur 7, badge di UI).
func (a *App) breakerState(baseURL string) string {
	key := breakerKeyForURL(baseURL)
	a.breakerMu.Lock()
	defer a.breakerMu.Unlock()
	b := a.breakers[key]
	if b == nil || b.failures < breakerFailureThreshold {
		return "closed"
	}
	if time.Now().Before(b.openUntil) {
		return "open"
	}
	return "half-open"
}

// --- Retry + backoff (fitur 8) ---

// retryDelays adalah jeda sebelum tiap percobaan ulang (reconnect):
// 2, 5, 15, lalu 30 detik — total paling lama 52 detik menunggu per
// panggilan logis, di dalam balasan yang sama. Variabel paket agar
// tes bisa memperpendeknya.
var retryDelays = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second}

// retryAfterCap membatasi jeda dari header Retry-After provider.
const retryAfterCap = 60 * time.Second

// gatewayAttempt adalah hasil satu percobaan HTTP gateway: raw body,
// status HTTP (0 bila error transport), jeda Retry-After dari header,
// dan error (nil bila sukses).
type gatewayAttempt struct {
	raw        []byte
	status     int
	retryAfter time.Duration
	err        error
}

// parseRetryAfter membaca header Retry-After dengan batas atas.
// Dua bentuk diterima: jumlah detik ("30") dan tanggal HTTP
// ("Wed, 02 Dec 2026 05:37:00 GMT").
func parseRetryAfter(res *http.Response) time.Duration {
	if res == nil {
		return 0
	}
	value := strings.TrimSpace(res.Header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	var delay time.Duration
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		delay = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		delay = time.Until(at)
		if delay <= 0 {
			return 0
		}
	} else {
		return 0
	}
	if delay > retryAfterCap {
		delay = retryAfterCap
	}
	return delay
}

// retryDelay memilih jeda sebelum percobaan ulang berikutnya: backoff
// bawaan, tetapi tidak pernah lebih pendek dari Retry-After provider.
func retryDelay(attempt int, retryAfter time.Duration) time.Duration {
	delay := retryDelays[attempt-1]
	if retryAfter > delay {
		delay = retryAfter
	}
	return delay
}

// runGatewayAttempts menjalankan percobaan gateway dengan circuit breaker
// dan retry: kegagalan terhitung (transport/429/5xx) diulang sampai 4x
// dengan jeda naik 2, 5, 15, 30 detik (atau Retry-After provider bila
// lebih panjang). Error permanen (4xx selain 429) tidak diulang.
// Breaker hanya mencatat hasil akhir.
func (a *App) runGatewayAttempts(ctx context.Context, target string, attempt func() gatewayAttempt) ([]byte, error) {
	key := breakerKeyForURL(target)
	// Cek kesehatan melewati breaker: ping /models bukan sinyal chat.
	bypassBreaker := ctx.Value(healthCheckCtxKey{}) != nil
	if !bypassBreaker {
		if err := a.breakerAllow(key); err != nil {
			return nil, err
		}
	}
	record := func(err error) {
		if !bypassBreaker {
			a.breakerRecord(key, err)
		}
	}
	started := time.Now()
	attempts := 0
	var last gatewayAttempt
	for try := 0; try <= len(retryDelays); try++ {
		if try > 0 {
			delay := retryDelay(try, last.retryAfter)
			slog.Warn("gateway gagal sementara; reconnect", "target", target, "error", last.err, "attempt", try, "delay", delay)
			if !bypassBreaker {
				a.logEvent(eventLogEntry{
					Kind:    "provider_retry",
					Summary: fmt.Sprintf("gateway %s gagal sementara; reconnect percobaan %d sesudah %s", key, try, delay),
					OK:      boolPtr(false),
					Detail:  map[string]any{"host": key, "attempt": try, "delayMs": delay.Milliseconds(), "status": last.status, "error": fmt.Sprint(last.err)},
				})
			}
			select {
			case <-ctx.Done():
				record(ctx.Err())
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		attempts++
		last = attempt()
		if last.err == nil || !countedGatewayFailure(last.err) {
			break
		}
	}
	record(last.err)
	if !bypassBreaker {
		ok := last.err == nil
		summary := "gateway " + key + " selesai"
		if !ok {
			summary = "gateway " + key + " gagal: " + fmt.Sprint(last.err)
		}
		a.logEvent(eventLogEntry{
			Kind: "provider", Summary: summary, OK: boolPtr(ok),
			DurationMs: time.Since(started).Milliseconds(),
			Detail:     map[string]any{"host": key, "attempts": attempts, "status": last.status},
		})
	}
	return last.raw, last.err
}

// validateWebhookURL memvalidasi URL webhook keluar (fitur 41): harus
// http/https; host privat hanya boleh loopback (localhost/127.0.0.1/::1),
// host publik lolos. Dipakai saat pengaturan disimpan.
func validateWebhookURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return problem(400, "URL webhook harus http/https yang valid.")
	}
	host := u.Hostname()
	if host == "" {
		return problem(400, "URL webhook harus punya host.")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	// Lookup dibatasi waktu: pemanggil bisa memegang mutex aplikasi
	// saat menyimpan pengaturan, DNS yang menggantung tidak boleh
	// menahan seluruh aplikasi.
	lookupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := lookupIP(lookupCtx, host)
	if err != nil || len(ips) == 0 {
		return problem(400, "Host webhook tidak dapat dijangkau.")
	}
	for _, ip := range ips {
		if ip.IsLoopback() {
			continue
		}
		if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return problem(400, "Host webhook privat hanya boleh localhost/127.0.0.1/::1.")
		}
	}
	return nil
}

// --- Tool-calling native (fitur 10) ---

// nativeToolsEnabled membaca saklar tool-calling native (nil = aktif).
func (a *App) nativeToolsEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings.nativeToolsOn()
}

const nativeToolNote = "\n\nKamu dapat memakai tool yang disediakan lewat mekanisme tool-calling. Gunakan tool hanya bila benar-benar perlu (mis. butuh info terkini dari web atau isi file). Bila tidak perlu, jawab langsung. Bila kamu memakai tool untuk sebuah tugas, teruskan memakai tool sampai tugas itu tuntas dalam balasan ini; jangan berhenti sesudah satu hasil tool. Untuk tugas membuat/mengubah program: tulis kodenya, jalankan atau uji hasilnya, perbaiki error, lalu jalankan lagi untuk memastikan outputnya benar sebelum melaporkan selesai. Bila tugas tidak bisa dituntaskan, katakan dengan jujur bagian mana yang belum selesai."

// nativeToolDefinitions membangun daftar tools[] format OpenAI dari
// instruksi tool teks. Tool koding memakai skema JSON terstruktur
// (pola OpenCode/oh-my-pi: path, content, oldString, pattern, …);
// tool lain memakai parameter tunggal "arg".
func nativeToolDefinitions(instructions string) []map[string]any {
	return nativeToolDefinitionsMCP(instructions, nil)
}

// nativeToolDefinitionsMCP sama seperti nativeToolDefinitions, tetapi
// tool MCP memakai inputSchema asli dari servernya (bukan skema
// generik {arg}) bila tersedia.
func nativeToolDefinitionsMCP(instructions string, mcpSchemas map[string]json.RawMessage) []map[string]any {
	defs := []map[string]any{}
	for _, line := range strings.Split(instructions, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		name, rest, found := strings.Cut(strings.TrimPrefix(line, "- "), ": ")
		if !found || !customToolNamePattern.MatchString(name) {
			continue
		}
		params, ok := codingToolSchemas[name]
		if !ok {
			if schema, has := mcpSchemas[name]; has && len(schema) > 0 {
				var parsed map[string]any
				if json.Unmarshal(schema, &parsed) == nil && parsed != nil {
					params = parsed
					ok = true
				}
			}
		}
		if !ok {
			params = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"arg": map[string]any{"type": "string", "description": "Argumen tool sesuai deskripsi."},
				},
				"required": []string{"arg"},
			}
		}
		defs = append(defs, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        name,
				"description": strings.TrimSpace(rest),
				"parameters":  params,
			},
		})
	}
	return defs
}

// nativeToolCall adalah satu panggilan tool dari respons native.
type nativeToolCall struct {
	id   string
	name string
	arg  string
}

// parseNativeToolCalls mengambil tool_calls dari respons chat completions.
// Respons non-JSON (teks polos dari gateway sederhana) diperlakukan
// sebagai teks biasa.
func parseNativeToolCalls(raw []byte) ([]nativeToolCall, string) {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		// Provider membalas SSE walau diminta non-streaming: urai teksnya
		// seperti jalur chat biasa, jangan tampilkan payload mentah.
		if text, err := parseProtocolText(protoOpenAI, string(raw)); err == nil && text != "" {
			return nil, text
		}
		return nil, strings.TrimSpace(string(raw))
	}
	choice := first(field(obj, "choices"))
	message := field(choice, "message")
	content := contentText(field(message, "content"))
	var calls []nativeToolCall
	rawCalls, _ := field(message, "tool_calls").([]any)
	for _, item := range rawCalls {
		fn := field(item, "function")
		name, _ := field(fn, "name").(string)
		if name == "" {
			continue
		}
		id, _ := field(item, "id").(string)
		if id == "" {
			// Sebagian provider tidak mengirim id; provider ketat
			// menolak pesan hasil tool tanpa tool_call_id, jadi buat
			// id lokal yang konsisten untuk gema + hasil tool.
			id = fmt.Sprintf("call_%d", len(calls))
		}
		arg := ""
		switch args := field(fn, "arguments").(type) {
		case string:
			var parsed map[string]any
			if json.Unmarshal([]byte(args), &parsed) == nil {
				if v, ok := parsed["arg"].(string); ok && len(parsed) == 1 {
					arg = v
				}
			}
			if arg == "" {
				arg = args
			}
		case map[string]any:
			if v, ok := args["arg"].(string); ok && len(args) == 1 {
				arg = v
			} else if raw, err := json.Marshal(args); err == nil {
				// Argumen terstruktur (tool koding) yang dikirim
				// provider sebagai objek, bukan string JSON.
				arg = string(raw)
			}
		}
		calls = append(calls, nativeToolCall{id: id, name: name, arg: arg})
	}
	if content == "" && len(calls) == 0 {
		if text, err := eventText(obj); err == nil {
			content = text
		}
	}
	return calls, content
}

// nativeAssistantToolCalls mengubah panggilan tool native menjadi
// entri tool_calls untuk pesan assistant: argumen non-JSON dibungkus
// {"arg": ...} agar gema ke provider tetap valid. Dipakai loop utama
// dan fase verifikasi.
func nativeAssistantToolCalls(calls []nativeToolCall) []map[string]any {
	assistantCalls := make([]map[string]any, 0, len(calls))
	for _, call := range calls {
		arguments := call.arg
		if !strings.HasPrefix(strings.TrimSpace(arguments), "{") {
			arguments = fmt.Sprintf(`{"arg":%s}`, strconv.Quote(call.arg))
		}
		assistantCalls = append(assistantCalls, map[string]any{
			"id": call.id, "type": "function",
			"function": map[string]any{"name": call.name, "arguments": arguments},
		})
	}
	return assistantCalls
}

// nativeFinishReason membaca finish_reason pilihan pertama dari
// respons chat completions non-streaming ("" bila tidak ada).
func nativeFinishReason(raw []byte) string {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	choice := first(field(obj, "choices"))
	finish, _ := field(choice, "finish_reason").(string)
	return finish
}

// nativeStreamRound menjalankan satu putaran native dengan streaming SSE
// (pola opencode/oh-my-pi: tool_calls diakumulasi per index stream,
// argumen JSON digabung sebagai string mentah, konten diteruskan ke
// onDelta). Provider yang mengabaikan stream:true dan membalas JSON
// polos tetap ditangani: baris non-SSE digabung lalu diurai seperti
// respons non-streaming. Nilai keempat adalah finish_reason stream
// (mis. "length" bila balasan terpotong batas token output).
func (a *App) nativeStreamRound(ctx context.Context, target string, body map[string]any, headers map[string]string, onDelta func(partial string)) ([]nativeToolCall, string, string, int64, int64, error) {
	var content strings.Builder
	var rawLines []string
	sawSSE := false
	type pending struct {
		id, name, args string
	}
	pendingByIndex := map[int]*pending{}
	var order []int
	finishReason := ""
	promptTokens, completionTokens := int64(0), int64(0)
	err := a.gatewayStream(ctx, target, body, headers, func(line string) {
		if !strings.HasPrefix(line, "data:") {
			rawLines = append(rawLines, line)
			return
		}
		sawSSE = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			return
		}
		var chunk map[string]any
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			return
		}
		if usage := field(chunk, "usage"); usage != nil {
			promptTokens, completionTokens = extractUsage([]byte(payload))
		}
		choice := first(field(chunk, "choices"))
		if fr, _ := field(choice, "finish_reason").(string); fr != "" {
			finishReason = fr
		}
		delta := field(choice, "delta")
		if delta == nil {
			delta = field(choice, "message")
		}
		if text := contentText(field(delta, "content")); text != "" {
			content.WriteString(text)
			if onDelta != nil {
				onDelta(content.String())
			}
		}
		rawCalls, _ := field(delta, "tool_calls").([]any)
		for i, item := range rawCalls {
			idx := i
			if v, ok := field(item, "index").(float64); ok {
				idx = int(v)
			}
			p, ok := pendingByIndex[idx]
			if !ok {
				p = &pending{}
				pendingByIndex[idx] = p
				order = append(order, idx)
			}
			if id, _ := field(item, "id").(string); id != "" && p.id == "" {
				p.id = id
			}
			fn := field(item, "function")
			if name, _ := field(fn, "name").(string); name != "" {
				p.name = name
			}
			switch args := field(fn, "arguments").(type) {
			case string:
				p.args += args
			case map[string]any:
				if raw, err := json.Marshal(args); err == nil {
					p.args += string(raw)
				}
			}
		}
	})
	if err != nil {
		return nil, "", "", 0, 0, err
	}
	if !sawSSE {
		// Provider membalas JSON polos walau diminta streaming.
		joined := []byte(strings.Join(rawLines, "\n"))
		calls, text := parseNativeToolCalls(joined)
		promptTokens, completionTokens = extractUsage(joined)
		return calls, text, nativeFinishReason(joined), promptTokens, completionTokens, nil
	}
	var calls []nativeToolCall
	for _, idx := range order {
		p := pendingByIndex[idx]
		if p.name == "" {
			continue
		}
		id := p.id
		if id == "" {
			id = fmt.Sprintf("call_%d", len(calls))
		}
		arg := p.args
		var parsed map[string]any
		if json.Unmarshal([]byte(arg), &parsed) == nil && len(parsed) == 1 {
			if v, ok := parsed["arg"].(string); ok {
				arg = v
			}
		}
		calls = append(calls, nativeToolCall{id: id, name: p.name, arg: arg})
	}
	if content.Len() == 0 && len(calls) == 0 {
		return nil, "", finishReason, 0, 0, errors.New("Stream native tidak menghasilkan teks atau tool call.")
	}
	return calls, content.String(), finishReason, promptTokens, completionTokens, nil
}

// chatWithNativeTools menjalankan chat dengan tool-calling native OpenAI.
// Mengembalikan ok=false (tanpa error) bila jalur native tidak bisa dipakai
// compactNativeHistory menjalankan compact (reactive compact atau
// fallback potong) atas riwayat native []map[string]any dengan
// mempertahankan struktur tool_calls/tool_call_id. Konversi polos ke
// []gatewayMessage membuang keduanya, sehingga riwayat hasil compact
// cacat untuk provider OpenAI: pesan tool tanpa tool_call_id ditolak,
// dan pesan assistant yang kehilangan tool_calls membuat hasil tool
// sesudahnya yatim.
//
// Bentuk hasil compact selalu sufiks riwayat asli (sistem + ringkasan +
// N terakhir, atau sistem + 8 terakhir saat fallback), jadi ekor hasil
// diselaraskan dari akhir ke pesan asli. Pesan tool yang panggilan
// asalnya tidak ikut tersisa diubah jadi pesan user agar isinya tetap
// terlihat tanpa melanggar validasi OpenAI.
func compactNativeHistory(messages []map[string]any, compact func([]gatewayMessage) []gatewayMessage) []map[string]any {
	gw := make([]gatewayMessage, 0, len(messages))
	for _, m := range messages {
		role, _ := m["role"].(string)
		content, _ := m["content"].(string)
		gw = append(gw, gatewayMessage{role, content})
	}
	compacted := compact(gw)
	out := make([]map[string]any, 0, len(compacted))
	tail := compacted
	if len(tail) > 0 && tail[0].Role == "system" {
		out = append(out, map[string]any{"role": tail[0].Role, "content": tail[0].Content})
		tail = tail[1:]
	}
	if len(tail) > 0 && strings.HasPrefix(tail[0].Content, reactiveCompactSummaryPrefix) {
		out = append(out, map[string]any{"role": tail[0].Role, "content": tail[0].Content})
		tail = tail[1:]
	}
	start := len(messages) - len(tail)
	if start < 0 {
		start = 0
	}
	called := map[string]bool{}
	for j, m := range tail {
		orig := messages[start+j]
		nm := map[string]any{"role": m.Role, "content": m.Content}
		if tc, ok := orig["tool_calls"]; ok {
			nm["tool_calls"] = tc
			for _, id := range nativeToolCallIDs(tc) {
				called[id] = true
			}
		}
		if id, ok := orig["tool_call_id"].(string); ok && id != "" {
			nm["tool_call_id"] = id
		}
		out = append(out, nm)
	}
	for _, m := range out {
		if m["role"] != "tool" {
			continue
		}
		if id, ok := m["tool_call_id"].(string); ok && id != "" && !called[id] {
			m["role"] = "user"
			delete(m, "tool_call_id")
		}
	}
	return out
}

// nativeToolCallIDs mengambil id tiap tool call dari nilai tool_calls
// riwayat native ([]map[string]any atau []any berisi map dengan "id").
func nativeToolCallIDs(value any) []string {
	ids := []string{}
	add := func(entry any) {
		if m, ok := entry.(map[string]any); ok {
			if id, ok := m["id"].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	}
	switch calls := value.(type) {
	case []map[string]any:
		for _, entry := range calls {
			add(entry)
		}
	case []any:
		for _, entry := range calls {
			add(entry)
		}
	}
	return ids
}

// (permintaan pertama gagal, mis. provider menolak tools[]) sehingga
// pemanggil jatuh ke protokol teks.
func (a *App) chatWithNativeTools(ctx context.Context, cfg settings, s seat, history []gatewayMessage, code bool, stream bool, onActivity func(toolName string), onDelta func(partial string)) (workerReply, bool, error) {
	if s.Model == nil || *s.Model == "" {
		return workerReply{}, false, nil
	}
	if err := a.providerSpendBlocked(cfg); err != nil {
		return workerReply{}, true, err
	}
	defs := nativeToolDefinitionsMCP(a.buildToolInstructions(code, s, cfg.MCPServers, cfg.onDemandOn()), a.mcpNativeSchemas(cfg.MCPServers))
	if len(defs) == 0 {
		return workerReply{}, false, nil
	}
	messages := make([]map[string]any, 0, len(history)+2)
	for i, m := range history {
		content := m.Content
		if i == 0 && m.Role == "system" {
			// Instruksi protokol teks SENGAJA tidak dibuang:
			// provider yang mengabaikan tools[] (mis. jembatan CLI
			// cmc) tetap bisa memakai blok <<TOOL>>, yang
			// dijalankan cabang teks di loop native ini. Model
			// native-capable memakai tools[] seperti biasa.
			content = content + nativeToolNote
		}
		messages = append(messages, map[string]any{"role": m.Role, "content": content})
	}
	// Cache respons (fitur lama) tetap berlaku pada jalur native:
	// jawaban teks polos tanpa tool disimpan dan dipakai ulang.
	cacheKey := ""
	if a.responseCacheEnabled() {
		cacheKey = responseCacheKey(cfg, *s.Model, history)
		if text, ok := a.cacheGet(cacheKey); ok {
			return workerReply{Text: text, Rollout: newRolloutRecord(s, *s.Model, nil, "cache", time.Now())}, true, nil
		}
	}
	rolloutStart := time.Now()
	target := openAIBase(cfg) + "/v1/chat/completions"
	headers := map[string]string{"Authorization": "Bearer " + cfg.APIKey}
	var calls []toolCallRecord
	var imageURL string
	limit := cfg.maxToolRounds()
	// State lintas-putaran (Book 1 opsi 5): struct yang sama dengan
	// loop teks membawa penghitung pemulihan, tool dipakai, file
	// diubah, dan status verifikasi antar-putaran native.
	state := &turnState{}
	if len(history) > 0 {
		state.Task = history[len(history)-1].Content
	}
	// nativeRound menjalankan satu putaran native (stream/non-stream
	// sesuai saklar) dengan atau tanpa tools[].
	nativeRound := func(msgs []map[string]any, withTools bool) ([]nativeToolCall, string, error) {
		body := map[string]any{"model": *s.Model, "messages": msgs, "stream": stream}
		if withTools {
			body["tools"] = defs
			body["tool_choice"] = "auto"
		}
		if stream {
			// Minta usage di stream agar token putaran verifikasi
			// tercatat (putaran utama di bawah sudah mencatatnya).
			body["stream_options"] = map[string]any{"include_usage": true}
		}
		start := time.Now()
		if stream {
			calls, text, _, promptTokens, completionTokens, err := a.nativeStreamRound(ctx, target, body, headers, onDelta)
			if err != nil {
				a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
				return nil, "", err
			}
			a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
			return calls, text, nil
		}
		raw, err := a.gatewayDo(ctx, http.MethodPost, target, body, headers)
		if err != nil {
			a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
			return nil, "", err
		}
		promptTokens, completionTokens := extractUsage(raw)
		a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
		calls, text := parseNativeToolCalls(raw)
		return calls, text, nil
	}
	// verifyAfterLimit menjalankan fase verifikasi terpisah sesudah
	// batas putaran utama habis, seperti jalur teks (ff3989e): batas
	// itu membatasi loop utama, bukan fase yang memang terpisah dan
	// berbatas sendiri (maks verificationPhaseMaxRounds putaran).
	// Tool yang tertunda di putaran terakhir ditinggalkan — prompt
	// fase mengarahkan model ke verifikasi, bukan ke tool yang
	// tertunda. Mengembalikan teks balasan terakhir, apakah fase
	// sempat jalan, dan apakah model masih meminta tool sesudah
	// fase (sinyal untuk ringkasan akhir).
	verifyAfterLimit := func(content string) (string, bool, bool) {
		if !code || !state.WroteCode {
			return content, false, false
		}
		ran := false
		stillWantsTool := false
		for phase := 0; phase < verificationPhaseMaxRounds; phase++ {
			needsVerify := needsVerificationNudge(state.ToolsUsed, state.WroteCode)
			needsFix := state.Verified && !state.VerifyOK
			if !needsVerify && !needsFix {
				break
			}
			prompt := verificationPhasePrompt(state)
			if needsFix {
				prompt = verificationFixPrompt
			}
			state.VerifyNudges++
			messages = append(messages,
				map[string]any{"role": "assistant", "content": content},
				map[string]any{"role": "user", "content": prompt},
			)
			vCalls, vtext, verr := nativeRound(messages, true)
			if verr != nil {
				slog.Error("fase verifikasi kursi gagal", "seat", s.Code, "error", verr)
				break
			}
			ran = true
			if len(vCalls) == 0 {
				// Provider mengabaikan tools[]: blok teks
				// juga dijalankan, seperti loop utama.
				if name, arg, found := parseToolBlock(vtext); found {
					vCalls = []nativeToolCall{{id: "call_verify", name: name, arg: arg}}
				}
			}
			if len(vCalls) == 0 {
				if strings.TrimSpace(stripToolBlocks(vtext)) != "" {
					content = vtext
				}
				break
			}
			// Jalankan tool verifikasi (biasanya run_code), lalu
			// minta model menutup dengan teks tanpa tool baru.
			messages = append(messages, map[string]any{"role": "assistant", "content": vtext, "tool_calls": nativeAssistantToolCalls(vCalls)})
			for _, call := range vCalls {
				if onActivity != nil {
					onActivity(call.name)
				}
				result, image := a.runTool(ctx, cfg, s, call.name, call.arg, code)
				if image != "" {
					imageURL = image
				}
				state.recordTool(call.name, call.arg, result)
				calls = append(calls, toolCallRecord{
					Name:   call.name,
					Arg:    truncateRunes(redactToolArg(call.name, call.arg), 300),
					Result: truncateRunes(result, 600),
					OK:     toolResultOK(result),
				})
				messages = append(messages, map[string]any{"role": "tool", "tool_call_id": call.id, "content": result})
			}
			fCalls, ftext, ferr := nativeRound(messages, false)
			if ferr != nil {
				slog.Error("fase verifikasi kursi gagal", "seat", s.Code, "error", ferr)
				content = vtext
				break
			}
			if len(fCalls) > 0 {
				// Model masih ingin memakai tool sesudah
				// verifikasi: tinggalkan panggilannya untuk
				// ringkasan akhir, seperti jalur teks.
				content = ftext
				stillWantsTool = true
				break
			}
			if _, _, found := parseToolBlock(ftext); found {
				content = ftext
				stillWantsTool = true
				break
			}
			if strings.TrimSpace(stripToolBlocks(ftext)) != "" {
				content = ftext
			} else {
				content = vtext
			}
		}
		return content, ran, stillWantsTool
	}
	for round := 0; round <= limit; round++ {
		state.Round = round + 1
		start := time.Now()
		var toolCalls []nativeToolCall
		var content string
		var finishReason string
		var promptTokens, completionTokens int64
		var err error
		if stream {
			// Jalur native streaming (pola opencode/oh-my-pi):
			// tool_calls diakumulasi dari delta SSE.
			toolCalls, content, finishReason, promptTokens, completionTokens, err = a.nativeStreamRound(ctx, target, map[string]any{
				"model": *s.Model, "messages": messages, "tools": defs, "tool_choice": "auto", "stream": true,
				"stream_options": map[string]any{"include_usage": true},
			}, headers, onDelta)
		} else {
			var raw []byte
			raw, err = a.gatewayDo(ctx, http.MethodPost, target, map[string]any{
				"model": *s.Model, "messages": messages, "tools": defs, "tool_choice": "auto", "stream": false,
			}, headers)
			if err == nil {
				promptTokens, completionTokens = extractUsage(raw)
				toolCalls, content = parseNativeToolCalls(raw)
				finishReason = nativeFinishReason(raw)
			}
		}
		if err != nil {
			if isContextTooLongError(err) && !state.ContextCompactTried {
				// Pemulihan reaktif prompt-too-long (Book 1 bab 6 +
				// opsi 1): ringkas pesan lama (reactive compact penuh
				// via jalur teks a.chat), bukan hanya memotong;
				// pemotongan adalah fallback bila ringkas gagal.
				// Penjaga anti-loop: satu percobaan pemulihan per balasan.
				state.ContextCompactTried = true
				state.Recoveries++
				slog.Warn("konteks terlalu panjang (native); reactive compact dan mencoba sekali lagi", "seat", s.Code)
				messages = compactNativeHistory(messages, func(gw []gatewayMessage) []gatewayMessage {
					return reactiveCompactHistory(ctx, gw, func(sctx context.Context, input []gatewayMessage) (string, error) {
						return a.chat(sctx, cfg, s, input)
					})
				})
				continue
			}
			if round == 0 {
				// Provider menolak jalur native: jatuh ke protokol teks.
				return workerReply{}, false, nil
			}
			a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
			return workerReply{}, true, err
		}
		a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
		if finishReason == "length" && state.LengthContinuations < 2 && round < limit {
			// Balasan terpotong batas token output (pola
			// CONTINUE_AFTER_OUTPUT_LIMIT opencode): tool call
			// yang ikut terpotong TIDAK dijalankan (argumennya
			// belum tentu utuh — pola oh-my-pi), model diminta
			// melanjutkan sisa pekerjaan dalam potongan lebih
			// kecil. Maksimal 2 kelanjutan.
			if strings.TrimSpace(content) != "" {
				messages = append(messages, map[string]any{"role": "assistant", "content": content})
			}
			messages = append(messages, map[string]any{"role": "user", "content": lengthContinuationPrompt})
			state.LengthContinuations++
			continue
		}
		if len(toolCalls) == 0 && strings.TrimSpace(content) == "" && state.EmptyRetries < 1 && round < limit {
			// Balasan kosong tanpa error (provider/proxy
			// mengembalikan konten kosong): coba sekali lagi
			// putaran yang sama sebelum menyerah.
			state.EmptyRetries++
			continue
		}
		if len(toolCalls) == 0 {
			// Model menjawab dengan blok tool protokol teks (provider
			// mengabaikan tools[]): jalankan tool-nya dan lanjutkan
			// dengan pesan gaya protokol teks.
			name, arg, found := parseToolBlock(content)
			if found && round < limit {
				if onActivity != nil {
					onActivity(name)
				}
				result, image := a.runTool(ctx, cfg, s, name, arg, code)
				if image != "" {
					imageURL = image
				}
				state.recordTool(name, arg, result)
				calls = append(calls, toolCallRecord{
					Name:   name,
					Arg:    truncateRunes(redactToolArg(name, arg), 300),
					Result: truncateRunes(result, 600),
					OK:     toolResultOK(result),
				})
				messages = append(messages,
					map[string]any{"role": "assistant", "content": content},
					map[string]any{"role": "user", "content": toolContinuationPromptWithState(name, result, round == limit-1, state)},
				)
				continue
			}
			if !found && code && round < limit && state.VerifyNudges < verificationPhaseMaxRounds && (needsVerificationNudge(state.ToolsUsed, state.WroteCode) || (state.Verified && !state.VerifyOK)) {
				// Fase verifikasi terpisah yang wajib untuk tugas kode
				// (Book 1 bab 7 + opsi 4): kursi menulis file tetapi
				// belum menjalankan apa pun (atau verifikasi belum OK);
				// runtime menjalankan fase verifikasi eksplisit,
				// maksimal verificationPhaseMaxRounds putaran, sebelum
				// balasan ditutup.
				prompt := verificationPhasePrompt(state)
				if state.Verified && !state.VerifyOK {
					prompt = verificationFixPrompt
				}
				messages = append(messages,
					map[string]any{"role": "assistant", "content": content},
					map[string]any{"role": "user", "content": prompt},
				)
				state.VerifyNudges++
				continue
			}
			if !found && len(state.ToolsUsed) > 0 && state.Nudges < 2 && round < limit && announcesContinuation(content) {
				// Model berhenti di tengah tugas sambil
				// mengumumkan langkah berikutnya tanpa
				// memanggil tool: beri satu dorongan
				// kelanjutan terbatas agar tugas tuntas
				// dalam balasan yang sama.
				messages = append(messages,
					map[string]any{"role": "assistant", "content": content},
					map[string]any{"role": "user", "content": continuationNudgePrompt},
				)
				state.Nudges++
				continue
			}
			phaseRan := false
			if round >= limit {
				// Batas putaran habis: fase verifikasi tetap jalan
				// dulu, seperti jalur teks (ff3989e) — blok tool
				// yang tertunda di teks terakhir ditinggalkan,
				// prompt fase mengarahkan model ke verifikasi.
				// Sesudah fase, "masih ingin tool" dibaca dari
				// teks fase, bukan dari blok yang tertunda.
				var stillWantsTool bool
				content, phaseRan, stillWantsTool = verifyAfterLimit(content)
				if stillWantsTool {
					content = strings.TrimSpace(stripToolBlocks(content) + "\n\n" + toolLimitNote(limit))
				}
				_, _, found = parseToolBlock(content)
			}
			text := stripToolBlocks(content)
			if found && round >= limit {
				// Batas putaran habis selagi model masih ingin memakai
				// tool (blok teks): beri catatan jujur.
				text = strings.TrimSpace(text + "\n\n" + toolLimitNote(limit))
			}
			// Kejujuran verifikasi (Book 1 opsi 4): kode tanpa
			// verifikasi tidak ditutup sebagai selesai.
			if code {
				text = appendVerificationNote(text, state)
			}
			if onDelta != nil && text != "" {
				onDelta(text)
			}
			if cacheKey != "" && text != "" && len(state.ToolsUsed) == 0 {
				a.cachePut(cacheKey, text)
			}
			stopReason := "completed"
			if (found || phaseRan) && round >= limit {
				stopReason = "round-limit"
			}
			return workerReply{Text: text, ImageURL: imageURL, ToolsUsed: state.ToolsUsed, ToolCalls: calls, Rollout: newRolloutRecord(s, *s.Model, state, stopReason, rolloutStart)}, true, nil
		}
		if round == limit {
			// Batas putaran habis selagi model masih meminta tool:
			// jangan jalankan tool lagi. Fase verifikasi jalan dulu
			// bila tugas kode belum terverifikasi (seperti jalur
			// teks, ff3989e) — batas membatasi loop utama, bukan
			// fase yang berbatas sendiri. Sesudahnya satu putaran
			// ringkasan akhir tanpa tools[] (pola MAX_STEPS_PROMPT
			// opencode); bila gagal, catatan jujur.
			content, phaseRan, stillWantsTool := verifyAfterLimit(content)
			if phaseRan && !stillWantsTool {
				// Fase menutup balasan dengan teksnya sendiri,
				// seperti jalur teks: ringkasan tidak lagi perlu.
				text := stripToolBlocks(content)
				if strings.TrimSpace(text) == "" {
					text = toolLimitNote(limit)
				}
				if code {
					text = appendVerificationNote(text, state)
				}
				if onDelta != nil && text != "" {
					onDelta(text)
				}
				return workerReply{Text: text, ImageURL: imageURL, ToolsUsed: state.ToolsUsed, ToolCalls: calls, Rollout: newRolloutRecord(s, *s.Model, state, "round-limit", rolloutStart)}, true, nil
			}
			summaryMessages := append(append([]map[string]any{}, messages...),
				map[string]any{"role": "assistant", "content": content},
				map[string]any{"role": "user", "content": maxStepsPrompt},
			)
			text := ""
			if stream {
				_, summary, _, promptTokens, completionTokens, serr := a.nativeStreamRound(ctx, target, map[string]any{
					"model": *s.Model, "messages": summaryMessages, "stream": true,
					"stream_options": map[string]any{"include_usage": true},
				}, headers, onDelta)
				if serr == nil {
					a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
					text = stripToolBlocks(summary)
				} else {
					a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
				}
			} else if raw, serr := a.gatewayDo(ctx, http.MethodPost, target, map[string]any{
				"model": *s.Model, "messages": summaryMessages, "stream": false,
			}, headers); serr == nil {
				promptTokens, completionTokens := extractUsage(raw)
				a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
				_, summary := parseNativeToolCalls(raw)
				text = stripToolBlocks(summary)
			}
			if strings.TrimSpace(text) == "" {
				text = strings.TrimSpace(stripToolBlocks(content) + "\n\n" + toolLimitNote(limit))
			}
			if code {
				text = appendVerificationNote(text, state)
			}
			if onDelta != nil && text != "" {
				onDelta(text)
			}
			return workerReply{Text: text, ImageURL: imageURL, ToolsUsed: state.ToolsUsed, ToolCalls: calls, Rollout: newRolloutRecord(s, *s.Model, state, "round-limit", rolloutStart)}, true, nil
		}
		assistantCalls := nativeAssistantToolCalls(toolCalls)
		messages = append(messages, map[string]any{"role": "assistant", "content": content, "tool_calls": assistantCalls})
		for _, call := range toolCalls {
			if onActivity != nil {
				onActivity(call.name)
			}
			result, image := a.runTool(ctx, cfg, s, call.name, call.arg, code)
			if image != "" {
				imageURL = image
			}
			state.recordTool(call.name, call.arg, result)
			calls = append(calls, toolCallRecord{
				Name:   call.name,
				Arg:    truncateRunes(redactToolArg(call.name, call.arg), 300),
				Result: truncateRunes(result, 600),
				OK:     toolResultOK(result),
			})
			messages = append(messages, map[string]any{"role": "tool", "tool_call_id": call.id, "content": result})
		}
	}
	return workerReply{}, false, nil
}
