package musehood

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestParseNativeToolCallsObjectArgs: provider yang mengirim arguments
// sebagai objek JSON (bukan string) untuk tool koding terstruktur
// tidak boleh kehilangan argumennya; id kosong dibuatkan lokal.
func TestParseNativeToolCallsObjectArgs(t *testing.T) {
	raw := []byte(`{"choices":[{"message":{"content":"","tool_calls":[{"type":"function","function":{"name":"read","arguments":{"path":"a.txt","offset":2}}}]}}]}`)
	calls, _ := parseNativeToolCalls(raw)
	if len(calls) != 1 {
		t.Fatalf("calls=%v", calls)
	}
	if calls[0].id == "" {
		t.Fatal("id kosong tidak dibuatkan")
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(calls[0].arg), &args); err != nil || args["path"] != "a.txt" {
		t.Fatalf("argumen objek hilang: %q err=%v", calls[0].arg, err)
	}
}

// TestNativeToolCallingStreaming: jalur native dengan streaming SSE —
// tool_calls datang sebagai delta terpotong (argumen digabung per
// index), dua panggilan paralel, lalu putaran kedua menjawab teks.
func TestNativeToolCallingStreaming(t *testing.T) {
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}
		json.Unmarshal(raw, &body)
		if !body.Stream {
			t.Error("permintaan native streaming tidak memakai stream:true")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, m := range body.Messages {
			if m.Role == "tool" {
				io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"dua tool selesai\"}}]}\n\ndata: [DONE]\n\n")
				return
			}
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_a\",\"type\":\"function\",\"function\":{\"name\":\"current_time\",\"arguments\":\"{\\\"arg\\\":\"}}]}}]}\n\n")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"\\\"}\"}},{\"index\":1,\"id\":\"call_b\",\"type\":\"function\",\"function\":{\"name\":\"current_time\",\"arguments\":\"{\\\"arg\\\":\\\"\\\"}\"}}]}}]}\n\n")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\ndata: [DONE]\n\n")
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"streamingEnabled": true}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 jam berapa"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "dua tool selesai" {
		t.Fatal(msgs[1])
	}
	calls := asObjects(msgs[1]["toolCalls"])
	if len(calls) != 2 || calls[0]["name"] != "current_time" || calls[1]["name"] != "current_time" {
		t.Fatal("tool native streaming tidak tercatat:", msgs[1])
	}
}

// TestNativeStreamingFallbackToText: provider menolak tools[] saat
// streaming → jatuh ke protokol teks dan tetap menjawab.
func TestNativeStreamingFallbackToText(t *testing.T) {
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"tools"`) {
			w.WriteHeader(400)
			io.WriteString(w, "tools tidak didukung")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"jalur teks streaming\"}}]}\n\ndata: [DONE]\n\n")
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"streamingEnabled": true}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 teks saja"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "jalur teks streaming" {
		t.Fatal(msgs[1])
	}
}
