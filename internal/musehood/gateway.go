package musehood

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var eventLine = regexp.MustCompile(`(?m)^data[ \t]*: ?(.*)$`)
var eventBoundary = regexp.MustCompile(`\n[ \t]*\n`)

func contentText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []any:
		var text strings.Builder
		for _, part := range v {
			text.WriteString(contentText(part))
		}
		return text.String()
	case map[string]any:
		if text, ok := v["text"].(string); ok {
			return text
		}
		if text, ok := field(v["text"], "value").(string); ok {
			return text
		}
		if text, ok := v["value"].(string); ok {
			return text
		}
	}
	return ""
}
func field(v any, key string) any { obj, _ := v.(map[string]any); return obj[key] }
func first(v any) any {
	if arr, ok := v.([]any); ok && len(arr) > 0 {
		return arr[0]
	}
	return nil
}
func eventText(value any) (string, error) {
	if e := field(value, "error"); e != nil && e != false && e != "" {
		raw, _ := json.Marshal(e)
		return "", errors.New(string(raw))
	}
	if s, ok := value.(string); ok {
		return s, nil
	}
	choice := first(field(value, "choices"))
	choiceDelta, delta := field(choice, "delta"), field(value, "delta")
	for _, item := range []any{field(choiceDelta, "content"), field(field(choice, "message"), "content"), field(choice, "text"), field(delta, "content"), field(value, "content"), field(value, "output_text"), choiceDelta, delta} {
		if item != nil {
			return contentText(item), nil
		}
	}
	return "", nil
}
func parseEvent(data string) (string, error) {
	switch strings.TrimSpace(data) {
	case "", "[DONE]":
		return "", nil
	}
	var value any
	if json.Unmarshal([]byte(data), &value) != nil {
		return data, nil
	}
	return eventText(value)
}
func parseBlock(lines [][]string) (string, error) {
	if len(lines) == 0 {
		return "", nil
	}
	if len(lines) == 1 {
		return parseEvent(lines[0][1])
	}
	payloads := make([]string, 0, len(lines))
	separate := true
	for _, line := range lines {
		s := line[1]
		payloads = append(payloads, s)
		if strings.TrimSpace(s) != "[DONE]" && !json.Valid([]byte(s)) {
			separate = false
		}
	}
	joined := strings.Join(payloads, "\n")
	if !separate || json.Valid([]byte(joined)) {
		return parseEvent(joined)
	}
	var text strings.Builder
	for _, payload := range payloads {
		part, err := parseEvent(payload)
		if err != nil {
			return "", err
		}
		text.WriteString(part)
	}
	return text.String(), nil
}
func parseCompletion(body string) (string, error) {
	source := strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	if source == "" {
		return "", errors.New("Respons provider kosong.")
	}
	sourceLF := strings.ReplaceAll(source, "\r\n", "\n")
	var text string
	if eventLine.MatchString(sourceLF) {
		var all strings.Builder
		for _, block := range eventBoundary.Split(sourceLF, -1) {
			part, err := parseBlock(eventLine.FindAllStringSubmatch(block, -1))
			if err != nil {
				return "", err
			}
			all.WriteString(part)
		}
		text = all.String()
	} else {
		var value any
		if json.Unmarshal([]byte(source), &value) != nil {
			return source, nil
		}
		var err error
		text, err = eventText(value)
		if err != nil {
			return "", err
		}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("Respons provider tidak berisi teks.")
	}
	return text, nil
}

const gatewayLimit = 20 * 1024 * 1024

func limitedRead(r io.Reader, limit int64) ([]byte, bool, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	return raw, len(raw) > int(limit), err
}
func (a *App) gateway(ctx context.Context, cfg settings, route string, body any) ([]byte, error) {
	if cfg.BaseURL == "" {
		return nil, problem(400, "Base URL gateway belum diisi. Buka Pengaturan untuk menyimpan koneksi.")
	}
	if cfg.APIKey == "" {
		return nil, problem(400, "API key gateway belum diisi. Simpan melalui Pengaturan.")
	}
	base := strings.TrimSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1")
	method := http.MethodGet
	var payload []byte
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		method = http.MethodPost
		payload = raw
	}
	target := base + "/v1/" + route
	// Circuit breaker + retry (fitur 7 & 8): satu percobaan membangun
	// request baru agar body bisa dikirim ulang.
	return a.runGatewayAttempts(ctx, target, func() gatewayAttempt {
		var input io.Reader
		if payload != nil {
			input = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, input)
		if err != nil {
			return gatewayAttempt{err: problem(502, "Koneksi gateway gagal: "+err.Error())}
		}
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		req.Header.Set("Accept", "application/json, text/event-stream, text/plain")
		// WAF sebagian provider (mis. EdgeOne di api.hcnsec.cn) memblokir
		// User-Agent bawaan Go ("Go-http-client/1.1") dengan HTTP 567.
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := a.client.Do(req)
		if err != nil {
			return gatewayAttempt{err: problem(502, "Koneksi gateway gagal: "+err.Error())}
		}
		defer res.Body.Close()
		raw, large, err := limitedRead(res.Body, gatewayLimit)
		if large {
			return gatewayAttempt{status: res.StatusCode, err: problem(502, fmt.Sprintf("HTTP %d: Respons gateway melebihi 20 MB.", res.StatusCode))}
		}
		if err != nil {
			return gatewayAttempt{status: res.StatusCode, err: problem(502, fmt.Sprintf("HTTP %d: Gagal membaca respons gateway: %v", res.StatusCode, err))}
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			status := res.StatusCode
			if status < 400 || status > 599 {
				status = 502
			}
			return gatewayAttempt{status: res.StatusCode, retryAfter: parseRetryAfter(res), err: problem(status, fmt.Sprintf("HTTP %d: %s", res.StatusCode, raw))}
		}
		return gatewayAttempt{raw: raw, status: res.StatusCode}
	})
}
func (a *App) models(ctx context.Context, cfg settings) ([]string, error) {
	return a.protocolModels(ctx, cfg)
}

// statsWithCostLocked menyalin statistik dan menambahkan estimasi biaya
// (USD) per kunci model berdasarkan harga token provider yang cocok.
// Kunci seat tidak diberi biaya karena harga melekat pada provider/model.
func (a *App) statsWithCostLocked() map[string]any {
	out := make(map[string]any, len(a.data.Stats))
	for key, st := range a.data.Stats {
		entry := map[string]any{
			"requests": st.Requests, "success": st.Success, "failed": st.Failed,
			"totalLatencyMs": st.TotalLatencyMs, "promptTokens": st.PromptTokens,
			"completionTokens": st.CompletionTokens, "lastAt": st.LastAt,
		}
		if strings.HasPrefix(key, "model:") {
			rest := strings.TrimPrefix(key, "model:")
			providerName, _, _ := strings.Cut(rest, "/")
			for _, p := range a.data.Providers {
				if p.Name == providerName || (p.Alias != "" && p.Alias == providerName) {
					if p.PriceInputPer1M > 0 || p.PriceOutputPer1M > 0 {
						cost := float64(st.PromptTokens)/1e6*p.PriceInputPer1M +
							float64(st.CompletionTokens)/1e6*p.PriceOutputPer1M
						entry["estimatedCostUsd"] = cost
					}
					break
				}
			}
		}
		out[key] = entry
	}
	return out
}

// recordStat mencatat satu panggilan gateway ke statistik pemakaian.
// Dipanggil dari goroutine pekerjaan (tanpa mutex), jadi ia mengunci sendiri;
// penyimpanan ke disk terjadi pada save berikutnya (finishStepLocked dll).
func (a *App) recordStat(s seat, cfg settings, model string, ok bool, latency time.Duration, promptTokens, completionTokens int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.Stats == nil {
		a.data.Stats = map[string]*usageStat{}
	}
	provider := cfg.ProviderName
	if provider == "" {
		provider = "gateway"
	}
	for _, key := range []string{"seat:" + s.Code, "model:" + provider + "/" + model} {
		st := a.data.Stats[key]
		if st == nil {
			st = &usageStat{}
			a.data.Stats[key] = st
		}
		st.Requests++
		if ok {
			st.Success++
		} else {
			st.Failed++
		}
		st.TotalLatencyMs += latency.Milliseconds()
		st.PromptTokens += promptTokens
		st.CompletionTokens += completionTokens
		st.LastAt = now()
	}
	// Pemakaian harian per kursi untuk budget (fitur 5); hanya panggilan
	// sukses yang membawa token yang dihitung biayanya.
	if ok && (promptTokens > 0 || completionTokens > 0) {
		a.recordDailyUsageLocked(s.Code, cfg, promptTokens, completionTokens)
	}
}

// extractUsage mengambil jumlah token dari respons gateway bila provider
// menyertakannya (OpenAI usage, Anthropic usage, Gemini usageMetadata).
func extractUsage(raw []byte) (int64, int64) {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return 0, 0
	}
	num := func(v any) int64 {
		if f, ok := v.(float64); ok {
			return int64(f)
		}
		return 0
	}
	if usage, ok := obj["usage"].(map[string]any); ok {
		return num(usage["prompt_tokens"]) + num(usage["input_tokens"]), num(usage["completion_tokens"]) + num(usage["output_tokens"])
	}
	if meta, ok := obj["usageMetadata"].(map[string]any); ok {
		return num(meta["promptTokenCount"]), num(meta["candidatesTokenCount"])
	}
	return 0, 0
}

// Cache respons (fitur 9): hanya jalur non-streaming, hanya respons
// sukses non-kosong tanpa blok tool-call. TTL 10 menit, maks 200 entri.
type cacheEntry struct {
	text string
	at   time.Time
}

const responseCacheTTL = 10 * time.Minute
const responseCacheMax = 200

func (a *App) responseCacheEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings.responseCacheOn()
}

func responseCacheKey(cfg settings, model string, history []gatewayMessage) string {
	raw, _ := json.Marshal(history)
	sum := sha256.Sum256([]byte(model + "\x00" + string(protocolOf(cfg)) + "\x00" + cfg.BaseURL + "\x00" + string(raw)))
	return hex.EncodeToString(sum[:])
}

func (a *App) cacheGet(key string) (string, bool) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	entry, ok := a.cache[key]
	if !ok || time.Since(entry.at) > responseCacheTTL {
		if ok {
			delete(a.cache, key)
		}
		return "", false
	}
	a.cacheHits++
	return entry.text, true
}

func (a *App) cachePut(key, text string) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if a.cache == nil {
		a.cache = map[string]cacheEntry{}
	}
	a.cache[key] = cacheEntry{text: text, at: time.Now()}
	for len(a.cache) > responseCacheMax {
		oldestKey := ""
		var oldestAt time.Time
		for k, entry := range a.cache {
			if oldestKey == "" || entry.at.Before(oldestAt) {
				oldestKey, oldestAt = k, entry.at
			}
		}
		delete(a.cache, oldestKey)
	}
}

func (a *App) cacheHitCount() int64 {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	return a.cacheHits
}

func (a *App) chat(ctx context.Context, cfg settings, s seat, history []gatewayMessage) (string, error) {
	if s.Provider == "muse" {
		return "", errors.New("Kursi ini memakai antrean file Muse.")
	}
	if s.Model == nil || *s.Model == "" {
		return "", problem(400, fmt.Sprintf("Nama model %s (%s) belum diisi di Pengaturan.", s.Name, s.Code))
	}
	if err := a.providerSpendBlocked(cfg); err != nil {
		return "", err
	}
	cacheKey := ""
	if a.responseCacheEnabled() {
		cacheKey = responseCacheKey(cfg, *s.Model, history)
		if text, ok := a.cacheGet(cacheKey); ok {
			return text, nil
		}
	}
	start := time.Now()
	raw, err := a.protocolChat(ctx, cfg, *s.Model, history)
	if err != nil {
		a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
		return "", err
	}
	text, err := parseProtocolText(protocolOf(cfg), string(raw))
	if err != nil {
		a.recordStat(s, cfg, *s.Model, false, time.Since(start), 0, 0)
		return "", problem(502, fmt.Sprintf("HTTP 200: %v\n%s", err, raw))
	}
	promptTokens, completionTokens := extractUsage(raw)
	a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
	if cacheKey != "" && text != "" {
		if _, _, hasTool := parseToolBlock(text); !hasTool {
			a.cachePut(cacheKey, text)
		}
	}
	return text, nil
}

// chatStream seperti chat, tetapi mencoba streaming lebih dulu: onDelta
// menerima teks parsial selama model menjawab. Bila streaming gagal atau
// kosong, jatuh kembali ke chat biasa (yang mencatat statistiknya sendiri).
func (a *App) chatStream(ctx context.Context, cfg settings, s seat, history []gatewayMessage, onDelta func(partial string)) (string, error) {
	if s.Provider == "muse" {
		return "", errors.New("Kursi ini memakai antrean file Muse.")
	}
	if s.Model == nil || *s.Model == "" {
		return "", problem(400, fmt.Sprintf("Nama model %s (%s) belum diisi di Pengaturan.", s.Name, s.Code))
	}
	if err := a.providerSpendBlocked(cfg); err != nil {
		return "", err
	}
	start := time.Now()
	text, err := a.protocolChatStream(ctx, cfg, *s.Model, history, onDelta)
	if err == nil {
		a.recordStat(s, cfg, *s.Model, true, time.Since(start), 0, 0)
		return text, nil
	}
	if ctx.Err() != nil {
		return "", err
	}
	return a.chat(ctx, cfg, s, history)
}

// generateImage adalah jalur pipeline gambar engine: satu percobaan
// gateway dengan error mentah, agar fallback antrean Muse tetap bekerja.
func (a *App) generateImage(ctx context.Context, cfg settings, s seat, prompt string) (string, error) {
	start := time.Now()
	image, _, err := a.generateImageGatewayAttempt(ctx, cfg, s, prompt)
	model := ""
	if s.Model != nil {
		model = *s.Model
	}
	a.recordStat(s, cfg, model, err == nil, time.Since(start), 0, 0)
	return image, err
}

// pollinationsImageURL adalah layanan gambar gratis tanpa kunci (fallback
// terakhir bila tidak ada provider gambar yang bisa). Variabel agar tes
// dapat menggantinya dengan server lokal.
var pollinationsImageURL = "https://image.pollinations.ai/prompt/"

var pollinationsClient = &http.Client{Timeout: 90 * time.Second}

// pollinationsRetryDelay adalah jeda dasar antarpercobaan Pollinations
// (dikalikan nomor percobaan); var agar tes bisa mempercepat.
var pollinationsRetryDelay = 5 * time.Second

// generateImageWithSource membuat gambar untuk tool generate_image:
// provider gambar terpisah dari Pengaturan (bila diisi) atau provider
// kursi, lalu layanan gratis Pollinations. Nilai kedua menyebut sumber.
func (a *App) generateImageWithSource(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	start := time.Now()
	image, source, err := a.generateImageInner(ctx, cfg, s, prompt)
	model := ""
	if s.Model != nil {
		model = *s.Model
	}
	a.recordStat(s, cfg, model, err == nil, time.Since(start), 0, 0)
	return image, source, err
}

// generateImageGatewayAttempt mencoba satu jalur gateway: provider gambar
// terpisah bila diatur, selain itu provider kursi. Error dikembalikan apa
// adanya (jalur pipeline gambar engine bergantung pada error mentah ini
// untuk fallback antrean Muse).
func (a *App) generateImageGatewayAttempt(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	if cfg.ImageProviderID != "" {
		p := a.data.findProvider(cfg.ImageProviderID)
		if p == nil {
			return "", "", problem(400, "Provider gambar "+cfg.ImageProviderID+" tidak ditemukan di Pengaturan.")
		}
		if strings.TrimSpace(cfg.ImageModel) == "" {
			return "", "", problem(400, "Model gambar untuk provider "+p.Name+" belum diisi di Pengaturan.")
		}
		pcfg := a.data.providerConfig(cfg, *p)
		image, err := a.generateImageViaGateway(ctx, pcfg, cfg.ImageModel, prompt)
		return image, "provider gambar " + p.Name + " (" + cfg.ImageModel + ")", err
	}
	if protocolOf(cfg) != protoOpenAI {
		return "", "", problem(400, "Pembuatan gambar gateway hanya didukung protokol openai. Gunakan jalur gambar pekerja Muse.")
	}
	if s.Model == nil || *s.Model == "" {
		return "", "", problem(400, fmt.Sprintf("Model gambar %s (%s) belum diisi di Pengaturan.", s.Name, s.Code))
	}
	name := cfg.ProviderName
	if name == "" {
		name = "provider kursi"
	}
	image, err := a.generateImageViaGateway(ctx, cfg, *s.Model, prompt)
	return image, name + " (" + *s.Model + ")", err
}

func (a *App) generateImageInner(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	image, source, err := a.generateImageGatewayAttempt(ctx, cfg, s, prompt)
	if err == nil {
		return image, source, nil
	}
	tried := []string{source + ": " + err.Error()}
	if source == "" {
		tried = []string{err.Error()}
	}
	if image, perr := a.generateImagePollinations(ctx, prompt); perr == nil {
		return image, "layanan gambar gratis Pollinations", nil
	} else {
		tried = append(tried, "Pollinations: "+perr.Error())
	}
	return "", "", problem(502, "Pembuatan gambar gagal. Dicoba: "+strings.Join(tried, "; ")+". Atur provider/model gambar di Pengaturan, atau aktifkan image generation pada provider (mis. grup xingchiapi).")
}

// generateImageViaGateway memanggil endpoint images/generations satu provider.
func (a *App) generateImageViaGateway(ctx context.Context, cfg settings, model, prompt string) (string, error) {
	if protocolOf(cfg) != protoOpenAI {
		return "", problem(400, "Pembuatan gambar gateway hanya didukung protokol openai.")
	}
	raw, err := a.gateway(ctx, cfg, "images/generations", map[string]any{"model": model, "prompt": prompt, "n": 1, "size": "1024x1024"})
	if err != nil {
		return "", err
	}
	var obj any
	if json.Unmarshal(raw, &obj) != nil {
		return "", problem(502, "HTTP 200: Respons gambar bukan JSON. "+string(raw))
	}
	image := first(field(obj, "data"))
	if data, ok := field(image, "b64_json").(string); ok && data != "" {
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return "", problem(502, "HTTP 200: Gambar Base64 gateway tidak valid.")
		}
		return a.saveImage(decoded, "images")
	}
	if url, ok := field(image, "url").(string); ok && url != "" {
		return a.resolveImage(ctx, url)
	}
	return "", problem(502, "HTTP 200: Respons gateway tidak memuat gambar. "+string(raw))
}

// generateImagePollinations mengambil gambar dari layanan gratis Pollinations.
// Layanan ini sesekali menjawab 402/429/503 saat antrean penuh, jadi
// percobaan diulang sampai 3 kali dengan jeda.
func (a *App) generateImagePollinations(ctx context.Context, prompt string) (string, error) {
	target := pollinationsImageURL + url.PathEscape(prompt) + "?width=1024&height=1024&nologo=true"
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * pollinationsRetryDelay):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", browserUserAgent)
		resp, err := pollinationsClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, imageLimit+1))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		return a.saveImage(raw, "images")
	}
	return "", lastErr
}

// payloadChunks splits a raw body into per-event payloads when the provider
// replied with SSE despite stream:false; otherwise the whole body is one
// payload. [DONE] sentinels are kept for callers to skip.
func payloadChunks(body string) []string {
	source := strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	if source == "" {
		return nil
	}
	sourceLF := strings.ReplaceAll(source, "\r\n", "\n")
	if eventLine.MatchString(sourceLF) {
		out := []string{}
		for _, block := range eventBoundary.Split(sourceLF, -1) {
			for _, match := range eventLine.FindAllStringSubmatch(block, -1) {
				out = append(out, match[1])
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{sourceLF}
}

func providerError(value any) error {
	if e := field(value, "error"); e != nil && e != false && e != "" {
		raw, _ := json.Marshal(e)
		return errors.New(string(raw))
	}
	return nil
}

func finishParsed(text, raw string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("Respons provider tidak berisi teks.")
	}
	return text, nil
}

func decodePayload(payload string, value any) (ok bool, plain string) {
	if strings.TrimSpace(payload) == "" || strings.TrimSpace(payload) == "[DONE]" {
		return true, ""
	}
	if json.Unmarshal([]byte(payload), value) != nil {
		return true, payload
	}
	return false, ""
}

// parseResponsesText handles the OpenAI Responses protocol: non-stream bodies
// with output[].content[].text plus SSE events of type
// response.output_text.delta.
func parseResponsesText(body string) (string, error) {
	var text strings.Builder
	sawDelta := false
	for _, payload := range payloadChunks(body) {
		var value any
		ok, plain := decodePayload(payload, &value)
		if !ok {
			if err := providerError(value); err != nil {
				return "", err
			}
			switch field(value, "type") {
			case "response.output_text.delta":
				sawDelta = true
				if delta, isStr := field(value, "delta").(string); isStr {
					text.WriteString(delta)
				}
			case "error", "response.failed":
				if err := providerError(field(value, "response")); err != nil {
					return "", err
				}
				return "", fmt.Errorf("respons provider gagal: %s", payload)
			case "response.completed", "response.incomplete":
				// Full snapshots duplicate text already streamed as deltas.
			default:
				if !sawDelta {
					// Non-stream body: concatenate output[].content[].text.
					target := value
					if inner := field(value, "response"); inner != nil {
						target = inner
					}
					if output, list := field(target, "output").([]any); list {
						for _, item := range output {
							if content, parts := field(item, "content").([]any); parts {
								for _, part := range content {
									text.WriteString(contentText(part))
								}
							}
						}
					}
				}
			}
		} else {
			text.WriteString(plain)
		}
	}
	return finishParsed(text.String(), body)
}

// parseAnthropicText handles Anthropic messages: content[].text blocks or SSE
// content_block_delta events with delta.text.
func parseAnthropicText(body string) (string, error) {
	var text strings.Builder
	for _, payload := range payloadChunks(body) {
		var value any
		ok, plain := decodePayload(payload, &value)
		if !ok {
			if err := providerError(value); err != nil {
				return "", err
			}
			switch field(value, "type") {
			case "content_block_delta":
				if delta, isStr := field(field(value, "delta"), "text").(string); isStr {
					text.WriteString(delta)
				}
			case "content_block_start":
				if block, isStr := field(field(value, "content_block"), "text").(string); isStr {
					text.WriteString(block)
				}
			default:
				// Non-stream body: join text blocks of the full message.
				if content, list := field(value, "content").([]any); list {
					for _, block := range content {
						if field(block, "type") == "text" {
							if blockText, isStr := field(block, "text").(string); isStr {
								text.WriteString(blockText)
							}
						}
					}
				}
			}
		} else {
			text.WriteString(plain)
		}
	}
	return finishParsed(text.String(), body)
}

// parseGeminiText handles Gemini generateContent: candidates[0].content.parts
// both as one JSON body and as SSE data events.
func parseGeminiText(body string) (string, error) {
	var text strings.Builder
	for _, payload := range payloadChunks(body) {
		var value any
		ok, plain := decodePayload(payload, &value)
		if !ok {
			if err := providerError(value); err != nil {
				return "", err
			}
			if candidates, list := field(value, "candidates").([]any); list && len(candidates) > 0 {
				if parts, partsList := field(field(candidates[0], "content"), "parts").([]any); partsList {
					for _, part := range parts {
						if partText, isStr := field(part, "text").(string); isStr {
							text.WriteString(partText)
						}
					}
				}
			}
		} else {
			text.WriteString(plain)
		}
	}
	return finishParsed(text.String(), body)
}

// parseOllamaText handles Ollama chat: message.content either in one JSON body
// or as NDJSON lines with partial content per line.
func parseOllamaText(body string) (string, error) {
	var text strings.Builder
	for _, line := range payloadChunks(body) {
		for _, chunk := range strings.Split(line, "\n") {
			chunk = strings.TrimSpace(chunk)
			if chunk == "" {
				continue
			}
			var value any
			if json.Unmarshal([]byte(chunk), &value) != nil {
				text.WriteString(chunk)
				continue
			}
			if err := providerError(value); err != nil {
				return "", err
			}
			if message := field(value, "message"); message != nil {
				if content, isStr := field(message, "content").(string); isStr {
					text.WriteString(content)
				}
			}
		}
	}
	return finishParsed(text.String(), body)
}

func parseProtocolText(proto protocol, body string) (string, error) {
	switch proto {
	case protoResponses:
		return parseResponsesText(body)
	case protoAnthropic:
		return parseAnthropicText(body)
	case protoGemini:
		return parseGeminiText(body)
	case protoOllama:
		return parseOllamaText(body)
	default:
		return parseCompletion(body)
	}
}

func normalizeProviderBaseURL(raw string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if base == "" {
		return "", problem(400, "Base URL wajib diisi.")
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return "", problem(400, "Base URL harus URL HTTP atau HTTPS yang valid.")
	}
	if !validHTTPURL(u) || u.RawQuery != "" || u.ForceQuery || strings.Contains(base, "#") {
		return "", problem(400, "Base URL harus HTTP/HTTPS tanpa kredensial, query, atau fragmen.")
	}
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/"), nil
}

func validateProviderProtocol(proto string) error {
	if !validProtocols[proto] {
		return problem(400, "Protokol gateway harus openai, openai-responses, anthropic, gemini, atau ollama.")
	}
	return nil
}

// applyImageSettingsPatch menerapkan patch provider/model gambar dari
// updateSettingsLocked (dipindah dari store.go agar ratchet baris terjaga).
func applyImageSettingsPatch(next *data, providerID, model *string) error {
	if providerID != nil {
		id := strings.TrimSpace(*providerID)
		if id != "" && next.findProvider(id) == nil {
			return problem(400, "Provider gambar tidak dikenal.")
		}
		next.Settings.ImageProviderID = id
	}
	if model != nil {
		next.Settings.ImageModel = strings.TrimSpace(*model)
	}
	return nil
}
