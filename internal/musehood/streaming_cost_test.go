package musehood

// Tes biaya streaming (item 7a): token dari chunk stream harus tercatat,
// bukan 0,0; permintaan stream OpenAI harus meminta usage ke provider.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStreamUsageChunks membuktikan streamUsage membaca jumlah token dari
// chunk tiap protokol (OpenAI, Anthropic, Gemini, Responses, Ollama),
// dan mengembalikan 0,0 untuk chunk teks biasa.
func TestStreamUsageChunks(t *testing.T) {
	cases := []struct {
		proto   protocol
		payload string
		in, out int64
	}{
		{protoOpenAI, `{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3}}`, 12, 3},
		{protoOpenAI, `{"choices":[{"delta":{"content":"halo"}}]}`, 0, 0},
		{protoAnthropic, `{"type":"message_start","message":{"usage":{"input_tokens":7}}}`, 7, 0},
		{protoAnthropic, `{"type":"message_delta","usage":{"output_tokens":5}}`, 0, 5},
		{protoAnthropic, `{"type":"content_block_delta","delta":{"type":"text_delta","text":"x"}}`, 0, 0},
		{protoGemini, `{"candidates":[],"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":4}}`, 9, 4},
		{protoResponses, `{"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":6}}}`, 20, 6},
		{protoResponses, `{"type":"response.output_text.delta","delta":"resp"}`, 0, 0},
		{protoOllama, `{"done":true,"prompt_eval_count":11,"eval_count":2}`, 11, 2},
		{protoOllama, `{"message":{"content":"x"},"done":false}`, 0, 0},
		{protoOpenAI, `bukan json`, 0, 0},
	}
	for _, c := range cases {
		if in, out := streamUsage(c.proto, c.payload); in != c.in || out != c.out {
			t.Fatalf("%s %s: dapat %d/%d mau %d/%d", c.proto, c.payload, in, out, c.in, c.out)
		}
	}
}

// sseUsageServer adalah gateway mock yang membalas SSE OpenAI dengan satu
// potong teks lalu satu chunk usage; ia mencatat apakah body meminta
// stream_options.include_usage.
func sseUsageServer(t *testing.T, sawStreamOptions *bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if opts, ok := body["stream_options"].(map[string]any); ok && opts["include_usage"] == true {
			*sawStreamOptions = true
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Halo\"}}]}\n\n"+
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":3}}\n\n"+
			"data: [DONE]\n\n")
	}))
}

// TestProtocolChatStreamReturnsUsage membuktikan protocolChatStream
// mengembalikan token yang dilaporkan provider di chunk stream, dan
// permintaan stream-nya meminta include_usage.
func TestProtocolChatStreamReturnsUsage(t *testing.T) {
	f := setup(t, nil)
	var sawStreamOptions bool
	srv := sseUsageServer(t, &sawStreamOptions)
	defer srv.Close()
	cfg := settings{BaseURL: srv.URL, APIKey: "kunci", ProviderName: "uji", GatewayProtocol: "openai"}
	text, prompt, completion, err := f.app.protocolChatStream(context.Background(), cfg, "model-uji", []gatewayMessage{{"user", "halo"}}, nil)
	if err != nil {
		t.Fatalf("protocolChatStream gagal: %v", err)
	}
	if text != "Halo" || prompt != 12 || completion != 3 {
		t.Fatalf("teks/token salah: teks=%q masuk=%d keluar=%d (mau Halo/12/3)", text, prompt, completion)
	}
	if !sawStreamOptions {
		t.Fatal("body stream tidak meminta stream_options.include_usage, provider tidak akan mengirim usage")
	}
}

// TestChatStreamRecordsUsage membuktikan chatStream mencatat token stream
// ke Stats dan DailyUsage kursi (bukan 0,0 seperti sebelumnya).
func TestChatStreamRecordsUsage(t *testing.T) {
	f := setup(t, nil)
	var sawStreamOptions bool
	srv := sseUsageServer(t, &sawStreamOptions)
	defer srv.Close()
	cfg := settings{BaseURL: srv.URL, APIKey: "kunci", ProviderName: "uji", GatewayProtocol: "openai"}
	s := seat{Code: "M01", Model: ptr("model-uji")}
	text, err := f.app.chatStream(context.Background(), cfg, s, []gatewayMessage{{"user", "halo"}}, nil)
	if err != nil || text != "Halo" {
		t.Fatalf("chatStream gagal: teks=%q err=%v", text, err)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	st := f.app.data.Stats["seat:M01"]
	if st == nil || st.PromptTokens != 12 || st.CompletionTokens != 3 {
		t.Fatalf("Stats kursi tidak mencatat token stream: %+v (mau 12/3)", st)
	}
	u := f.app.data.DailyUsage[dailyUsageKey()]["M01"]
	if u == nil || u.TokensIn != 12 || u.TokensOut != 3 {
		t.Fatalf("DailyUsage kursi tidak mencatat token stream: %+v (mau 12/3)", u)
	}
}

// TestNativeStreamRoundReturnsUsage menjaga penangkap usage yang sudah ada
// di nativeStreamRound: chunk usage harus kembali sebagai token.
func TestNativeStreamRoundReturnsUsage(t *testing.T) {
	f := setup(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hai\"},\"finish_reason\":null}]}\n\n"+
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":8,\"completion_tokens\":2}}\n\n"+
			"data: [DONE]\n\n")
	}))
	defer srv.Close()
	calls, text, _, prompt, completion, err := f.app.nativeStreamRound(context.Background(), srv.URL, map[string]any{"model": "m", "stream": true}, nil, nil)
	if err != nil {
		t.Fatalf("nativeStreamRound gagal: %v", err)
	}
	if len(calls) != 0 || text != "Hai" || prompt != 8 || completion != 2 {
		t.Fatalf("calls=%v teks=%q masuk=%d keluar=%d (mau []/Hai/8/2)", calls, text, prompt, completion)
	}
}

// TestChatStreamWithoutUsageStaysZero membuktikan jalur stream yang
// providernya tidak mengirim usage tetap mencatat 0 (jujur tidak tercatat),
// bukan mengarang angka dari panjang teks.
func TestChatStreamWithoutUsageStaysZero(t *testing.T) {
	f := setup(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Halo\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	cfg := settings{BaseURL: srv.URL, APIKey: "kunci", ProviderName: "uji", GatewayProtocol: "openai"}
	s := seat{Code: "M01", Model: ptr("model-uji")}
	text, err := f.app.chatStream(context.Background(), cfg, s, []gatewayMessage{{"user", "halo"}}, nil)
	if err != nil || text != "Halo" {
		t.Fatalf("chatStream gagal: teks=%q err=%v", text, err)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	st := f.app.data.Stats["seat:M01"]
	if st == nil || st.PromptTokens != 0 || st.CompletionTokens != 0 {
		t.Fatalf("token stream tanpa usage harus 0, dapat %+v", st)
	}
	if !strings.Contains("", "") {
		t.Fatal("tidak tercapai")
	}
}
