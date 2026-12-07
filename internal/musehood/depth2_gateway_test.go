package musehood

// Tes validateWebhookURL: URL webhook boleh localhost/loopback dan IP
// publik, menolak host privat lain dan skema non-http.

import (
	"context"
	"fmt"
	"net"
	"testing"
)

func TestValidateWebhookURL(t *testing.T) {
	oldLookup := lookupIP
	lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
		if ip := net.ParseIP(host); ip != nil {
			return []net.IP{ip}, nil
		}
		switch host {
		case "publik.example":
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		case "privat.example":
			return []net.IP{net.ParseIP("10.0.0.5")}, nil
		default:
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
	}
	t.Cleanup(func() { lookupIP = oldLookup })

	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"localhost http", "http://localhost:9000/hook", false},
		{"localhost https", "https://LOCALHOST/hook", false},
		{"loopback literal", "http://127.0.0.1:9000/hook", false},
		{"publik", "https://publik.example/hook", false},
		{"privat", "https://privat.example/hook", true},
		{"tidak terjangkau", "https://tidakada.example/hook", true},
		{"skema ftp", "ftp://publik.example/hook", true},
		{"tanpa host", "https:///hook", true},
		{"kosong", "", true},
		{"bukan url", "bukan-url", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateWebhookURL(tc.raw)
			if tc.wantErr && err == nil {
				t.Fatalf("validateWebhookURL(%q) harus error", tc.raw)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("validateWebhookURL(%q) harus lolos: %v", tc.raw, err)
			}
		})
	}
}

// Tes regresi Fix 5: compact jalur native harus mempertahankan
// tool_calls/tool_call_id. Konversi polos ke []gatewayMessage membuang
// keduanya, sehingga riwayat hasil compact cacat untuk provider OpenAI
// (pesan tool tanpa tool_call_id ditolak; hasil tool tanpa panggilan
// asalnya yatim).

func nativeHistoryWithToolPair(t *testing.T, prefixUsers int) []map[string]any {
	t.Helper()
	msgs := []map[string]any{{"role": "system", "content": "sistem"}}
	for i := 0; i < prefixUsers; i++ {
		msgs = append(msgs, map[string]any{"role": "user", "content": fmt.Sprintf("lama %d", i)})
	}
	return msgs
}

func findNativeMessage(msgs []map[string]any, role, want string) map[string]any {
	for _, m := range msgs {
		if m["role"] == role {
			if content, _ := m["content"].(string); want == "" || content == want {
				return m
			}
		}
	}
	return nil
}

func TestCompactNativeHistoryKeepsToolCalls(t *testing.T) {
	msgs := nativeHistoryWithToolPair(t, 10)
	msgs = append(msgs,
		map[string]any{"role": "assistant", "content": "panggil tool", "tool_calls": []map[string]any{
			{"id": "call-1", "type": "function", "function": map[string]any{"name": "run_shell", "arguments": "{}"}},
		}},
		map[string]any{"role": "tool", "tool_call_id": "call-1", "content": "hasil tool"},
		map[string]any{"role": "user", "content": "terakhir"},
	)
	out := compactNativeHistory(msgs, func(gw []gatewayMessage) []gatewayMessage {
		return buildReactiveCompactHistory(gw, "ringkasan lama")
	})
	assistant := findNativeMessage(out, "assistant", "panggil tool")
	if assistant == nil {
		t.Fatalf("pesan assistant harus tersisa sesudah compact: %+v", out)
	}
	calls, ok := assistant["tool_calls"].([]map[string]any)
	if !ok || len(calls) != 1 || calls[0]["id"] != "call-1" {
		t.Fatalf("tool_calls harus utuh sesudah compact, dapat %v", assistant["tool_calls"])
	}
	tool := findNativeMessage(out, "tool", "hasil tool")
	if tool == nil {
		t.Fatalf("pesan tool harus tersisa sesudah compact: %+v", out)
	}
	if tool["tool_call_id"] != "call-1" {
		t.Fatalf("tool_call_id harus utuh sesudah compact, dapat %v", tool["tool_call_id"])
	}
	// Ringkasan tidak boleh membawa tool_calls.
	if summary := out[1]; summary["tool_calls"] != nil {
		t.Fatalf("pesan ringkasan tidak boleh membawa tool_calls: %v", summary)
	}
}

func TestCompactNativeHistoryFallbackKeepsToolCalls(t *testing.T) {
	msgs := nativeHistoryWithToolPair(t, 10)
	msgs = append(msgs,
		map[string]any{"role": "assistant", "content": "panggil tool", "tool_calls": []map[string]any{
			{"id": "call-2", "type": "function", "function": map[string]any{"name": "run_shell", "arguments": "{}"}},
		}},
		map[string]any{"role": "tool", "tool_call_id": "call-2", "content": "hasil tool"},
		map[string]any{"role": "user", "content": "terakhir"},
	)
	out := compactNativeHistory(msgs, func(gw []gatewayMessage) []gatewayMessage {
		return trimHistoryForRetry(gw)
	})
	if assistant := findNativeMessage(out, "assistant", "panggil tool"); assistant == nil || assistant["tool_calls"] == nil {
		t.Fatalf("fallback potong harus mempertahankan tool_calls: %+v", out)
	}
	if tool := findNativeMessage(out, "tool", "hasil tool"); tool == nil || tool["tool_call_id"] != "call-2" {
		t.Fatalf("fallback potong harus mempertahankan tool_call_id: %+v", out)
	}
}

func TestCompactNativeHistoryOrphanToolBecomesUser(t *testing.T) {
	// Batas 10 terakhir jatuh tepat di antara assistant dan tool:
	// assistant terbuang (diringkas), tool tersisa yatim.
	msgs := []map[string]any{{"role": "system", "content": "sistem"}}
	msgs = append(msgs, map[string]any{"role": "user", "content": "lama 0"})
	msgs = append(msgs,
		map[string]any{"role": "assistant", "content": "panggil tool", "tool_calls": []map[string]any{
			{"id": "call-9", "type": "function", "function": map[string]any{"name": "run_shell", "arguments": "{}"}},
		}},
		map[string]any{"role": "tool", "tool_call_id": "call-9", "content": "hasil tool yatim"},
	)
	for i := 1; i <= 9; i++ {
		msgs = append(msgs, map[string]any{"role": "user", "content": fmt.Sprintf("lama %d", i)})
	}
	out := compactNativeHistory(msgs, func(gw []gatewayMessage) []gatewayMessage {
		return buildReactiveCompactHistory(gw, "ringkasan lama")
	})
	if findNativeMessage(out, "assistant", "panggil tool") != nil {
		t.Fatalf("assistant di luar 10 terakhir harus terbuang: %+v", out)
	}
	orphan := findNativeMessage(out, "user", "hasil tool yatim")
	if orphan == nil {
		t.Fatalf("tool yatim harus jadi pesan user dengan isi utuh: %+v", out)
	}
	if _, hasID := orphan["tool_call_id"]; hasID {
		t.Fatalf("tool yatim yang jadi user tidak boleh membawa tool_call_id: %v", orphan)
	}
	if findNativeMessage(out, "tool", "") != nil {
		t.Fatalf("tidak boleh ada pesan tool yatim tersisa: %+v", out)
	}
}
