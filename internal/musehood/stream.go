package musehood

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// gatewayStream mengirim satu request POST ke gateway dan meneruskan isi
// respons baris demi baris ke onLine (untuk SSE/NDJSON). Error provider
// dikembalikan apa adanya seperti gatewayDo.
func (a *App) gatewayStream(ctx context.Context, target string, body any, headers map[string]string, onLine func(string)) error {
	// Circuit breaker (fitur 7) juga berlaku untuk streaming. Retry
	// (fitur 8) hanya jalan bila belum ada baris yang diteruskan:
	// mengulang stream yang sudah sebagian terkirim akan menggandakan
	// teks. Bila retry habis, chatStream tetap jatuh ke chat biasa.
	key := breakerKeyForURL(target)
	if err := a.breakerAllow(key); err != nil {
		return err
	}
	var lastErr error
	var retryAfter time.Duration
	for try := 0; try <= len(retryDelays); try++ {
		if try > 0 {
			delay := retryDelay(try, retryAfter)
			slog.Warn("stream gateway gagal sementara; reconnect", "target", target, "error", lastErr, "attempt", try, "delay", delay)
			select {
			case <-ctx.Done():
				a.breakerRecord(key, ctx.Err())
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		delivered := false
		var err error
		retryAfter, err = a.gatewayStreamInner(ctx, target, body, headers, func(line string) {
			delivered = true
			onLine(line)
		})
		if err == nil || delivered || !countedGatewayFailure(err) {
			lastErr = err
			break
		}
		lastErr = err
	}
	a.breakerRecord(key, lastErr)
	return lastErr
}

// gatewayStreamInner menjalankan satu percobaan stream. Mengembalikan
// jeda Retry-After (bila provider mengirimnya) dan error.
func (a *App) gatewayStreamInner(ctx context.Context, target string, body any, headers map[string]string, onLine func(string)) (time.Duration, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(string(raw)))
	if err != nil {
		return 0, problem(502, "Koneksi gateway gagal: "+err.Error())
	}
	req.Header.Set("Accept", "text/event-stream, application/json, text/plain")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := a.gwClient().Do(req)
	if err != nil {
		return 0, problem(502, "Koneksi gateway gagal: "+err.Error())
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		bodyRaw, _, _ := limitedRead(res.Body, gatewayLimit)
		status := res.StatusCode
		if status < 400 || status > 599 {
			status = 502
		}
		return parseRetryAfter(res), problem(status, "HTTP "+strconv.Itoa(res.StatusCode)+": "+string(bodyRaw))
	}
	reader := bufio.NewReader(res.Body)
	var total int64
	for {
		line, err := readBoundedLine(reader, gatewayLimit)
		total += int64(len(line))
		if total > gatewayLimit {
			return 0, problem(502, "Respons gateway melebihi 20 MB.")
		}
		if trimmed := strings.TrimRight(line, "\r\n"); trimmed != "" {
			onLine(trimmed)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, nil
			}
			return 0, problem(502, "Gagal membaca respons gateway: "+err.Error())
		}
	}
}

// streamDeltaText mengambil potongan teks dari satu payload stream sesuai
// protokol. Mengembalikan "" bila payload bukan potongan teks.
func streamDeltaText(proto protocol, payload string) string {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" || trimmed == "[DONE]" {
		return ""
	}
	var value any
	if json.Unmarshal([]byte(trimmed), &value) != nil {
		return ""
	}
	switch proto {
	case protoResponses:
		if field(value, "type") == "response.output_text.delta" {
			if delta, ok := field(value, "delta").(string); ok {
				return delta
			}
		}
		return ""
	case protoAnthropic:
		if field(value, "type") == "content_block_delta" {
			if text, ok := field(field(value, "delta"), "text").(string); ok {
				return text
			}
		}
		return ""
	case protoGemini:
		candidate := first(field(value, "candidates"))
		return contentText(field(field(candidate, "content"), "parts"))
	case protoOllama:
		if text, ok := field(field(value, "message"), "content").(string); ok {
			return text
		}
		return ""
	default:
		text, _ := parseEvent(trimmed)
		return text
	}
}

// streamUsageNum membaca angka token dari nilai JSON apa pun (float64
// hasil json.Unmarshal, atau int).
func streamUsageNum(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
	}
	return 0
}

// streamUsage mengambil jumlah token (masuk, keluar) dari satu payload
// chunk stream sesuai protokol. Chunk teks biasa mengembalikan 0,0:
// provider yang tidak mengirim usage di stream tidak bisa ditebak
// jumlah tokennya, jadi tidak dicatat daripada dikarang.
func streamUsage(proto protocol, payload string) (int64, int64) {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" || trimmed == "[DONE]" {
		return 0, 0
	}
	var value map[string]any
	if json.Unmarshal([]byte(trimmed), &value) != nil {
		return 0, 0
	}
	switch proto {
	case protoAnthropic:
		switch field(value, "type") {
		case "message_start":
			return streamUsageNum(field(field(field(value, "message"), "usage"), "input_tokens")), 0
		case "message_delta":
			return 0, streamUsageNum(field(field(value, "usage"), "output_tokens"))
		}
		return 0, 0
	case protoGemini:
		meta := field(value, "usageMetadata")
		return streamUsageNum(field(meta, "promptTokenCount")), streamUsageNum(field(meta, "candidatesTokenCount"))
	case protoResponses:
		if field(value, "type") == "response.completed" {
			usage := field(field(value, "response"), "usage")
			return streamUsageNum(field(usage, "input_tokens")), streamUsageNum(field(usage, "output_tokens"))
		}
		return 0, 0
	case protoOllama:
		if done, _ := field(value, "done").(bool); done {
			return streamUsageNum(field(value, "prompt_eval_count")), streamUsageNum(field(value, "eval_count"))
		}
		return 0, 0
	default:
		// OpenAI chat completions: chunk terakhir membawa "usage"
		// bila stream_options.include_usage diminta.
		if usage := field(value, "usage"); usage != nil {
			return streamUsageNum(field(usage, "prompt_tokens")), streamUsageNum(field(usage, "completion_tokens"))
		}
		return 0, 0
	}
}

// protocolChatStream menjalankan chat dengan streaming: onDelta dipanggil
// dengan teks terakumulasi setiap potongan baru tiba. Mengembalikan teks
// utuh beserta jumlah token yang dilaporkan provider di chunk stream
// (0,0 bila provider tidak mengirim usage). Mengembalikan error bila
// stream tidak menghasilkan teks sama sekali (pemanggil boleh jatuh
// kembali ke chat non-stream).
func (a *App) protocolChatStream(ctx context.Context, cfg settings, model string, history []gatewayMessage, onDelta func(partial string)) (string, int64, int64, error) {
	if err := a.requireGatewayConfig(cfg); err != nil {
		return "", 0, 0, err
	}
	proto := protocolOf(cfg)
	var target string
	var body map[string]any
	var headers map[string]string
	switch proto {
	case protoAnthropic:
		system, msgs := splitSystem(history)
		target = openAIBase(cfg) + "/v1/messages"
		body = map[string]any{"model": model, "max_tokens": 1024, "system": system, "messages": msgs, "stream": true}
		headers = map[string]string{"x-api-key": cfg.APIKey, "anthropic-version": "2023-06-01"}
	case protoGemini:
		system, msgs := splitSystem(history)
		contents := make([]map[string]any, 0, len(msgs))
		for _, m := range msgs {
			role := "model"
			if m.Role == "user" {
				role = "user"
			}
			contents = append(contents, map[string]any{"role": role, "parts": []map[string]any{{"text": m.Content}}})
		}
		target = geminiBase(cfg) + "/v1beta/models/" + url.PathEscape(model) + ":streamGenerateContent?alt=sse&key=" + url.QueryEscape(cfg.APIKey)
		body = map[string]any{"contents": contents, "systemInstruction": map[string]any{"parts": []map[string]any{{"text": system}}}}
	case protoResponses:
		target = openAIBase(cfg) + "/v1/responses"
		body = map[string]any{"model": model, "input": history, "stream": true}
		headers = map[string]string{"Authorization": "Bearer " + cfg.APIKey}
	case protoOllama:
		headers = map[string]string{}
		if cfg.APIKey != "" {
			headers["Authorization"] = "Bearer " + cfg.APIKey
		}
		target = ollamaBase(cfg) + "/api/chat"
		body = map[string]any{"model": model, "messages": history, "stream": true}
	default:
		target = openAIBase(cfg) + "/v1/chat/completions"
		// stream_options.include_usage: tanpa ini provider OpenAI
		// tidak mengirim jumlah token di stream, jadi biaya streaming
		// tidak tercatat. Provider yang tidak kenal field ini
		// mengabaikannya; bila menolak, chatStream jatuh ke chat biasa.
		body = map[string]any{"model": model, "messages": history, "stream": true,
			"stream_options": map[string]any{"include_usage": true}}
		headers = map[string]string{"Authorization": "Bearer " + cfg.APIKey}
	}
	var accumulated strings.Builder
	var promptTokens, completionTokens int64
	gotAny := false
	err := a.gatewayStream(ctx, target, body, headers, func(line string) {
		payload := line
		if proto != protoOllama {
			if !strings.HasPrefix(line, "data:") {
				return
			}
			payload = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
		if in, out := streamUsage(proto, payload); in > 0 || out > 0 {
			promptTokens += in
			completionTokens += out
		}
		chunk := streamDeltaText(proto, payload)
		if chunk == "" {
			return
		}
		gotAny = true
		accumulated.WriteString(chunk)
		if onDelta != nil {
			onDelta(accumulated.String())
		}
	})
	if err != nil {
		return "", 0, 0, err
	}
	if !gotAny || strings.TrimSpace(accumulated.String()) == "" {
		return "", 0, 0, errors.New("Stream gateway tidak menghasilkan teks.")
	}
	return accumulated.String(), promptTokens, completionTokens, nil
}
