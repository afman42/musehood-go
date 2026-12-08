package musehood

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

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
		res, err := a.gwClient().Do(req)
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
	text, promptTokens, completionTokens, err := a.protocolChatStream(ctx, cfg, *s.Model, history, onDelta)
	if err == nil {
		a.recordStat(s, cfg, *s.Model, true, time.Since(start), promptTokens, completionTokens)
		return text, nil
	}
	if ctx.Err() != nil {
		return "", err
	}
	return a.chat(ctx, cfg, s, history)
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
