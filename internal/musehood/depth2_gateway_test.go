package musehood

// Tes validateWebhookURL: URL webhook boleh localhost/loopback dan IP
// publik, menolak host privat lain dan skema non-http.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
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

// Tes regresi: jalur native harus menjalankan fase verifikasi walau
// batas putaran tool habis (celah yang ditutup ff3989e hanya di jalur
// teks). Mock membalas tool_calls native: dua write_file, lalu masih
// meminta tool saat batas habis. Sesudah perbaikan, fase verifikasi
// menjalankan run_code dan hasilnya 42 sampai ke balasan — tanpa
// perbaikan, alur langsung ke ringkasan dan run_code tidak jalan.
func TestNativeVerifiesAfterRoundLimit(t *testing.T) {
	calls := 0
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			io.WriteString(w, `{"data":[{"id":"toolbot"}]}`)
		case "POST /v1/chat/completions":
			var body struct {
				Model    string
				Messages []struct {
					Role    string
					Content string
				}
			}
			json.NewDecoder(r.Body).Decode(&body)
			calls++
			last := ""
			if len(body.Messages) > 0 {
				last = body.Messages[len(body.Messages)-1].Content
			}
			replyTool := func(name, arg string) {
				args, _ := json.Marshal(object{"arg": arg})
				payload, _ := json.Marshal(object{"choices": []object{{"message": object{"content": "", "tool_calls": []object{{"id": "call_1", "type": "function", "function": object{"name": name, "arguments": string(args)}}}}}}})
				w.Write(payload)
			}
			replyText := func(content string) {
				payload, _ := json.Marshal(object{"choices": []object{{"message": object{"content": content}}}})
				w.Write(payload)
			}
			// Fase verifikasi: model diminta menjalankan verifikasi.
			if strings.Contains(last, "FASE VERIFIKASI") {
				replyTool("run_code", "python\nprint(6 * 7)")
				return
			}
			// Putaran ringkasan akhir (jalan bila verifikasi dilewati).
			if strings.Contains(last, "BATAS PUTARAN TOOL") {
				replyText("Ringkasan: menulis app.py dan app2.py, belum sempat verifikasi.")
				return
			}
			switch calls {
			case 1:
				replyTool("write_file", "app.py\nprint(\"hi\")")
			case 2:
				replyTool("write_file", "app2.py\nprint(\"x\")")
			case 3:
				// Batas habis selagi model masih ingin memakai tool.
				replyTool("current_time", "")
			default:
				// Sesudah hasil verifikasi: jawaban akhir teks saja.
				replyText("Selesai, kode sudah dijalankan dan hasilnya 42.")
			}
		default:
			http.NotFound(w, r)
		}
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 2}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 tulis dan uji program"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	text, _ := reply["text"].(string)
	tools, _ := reply["toolsUsed"].([]any)
	verified := false
	for _, tool := range tools {
		if tool == "run_code" {
			verified = true
		}
	}
	if !verified {
		t.Fatalf("verifikasi harus jalan sesudah batas habis (jalur native): toolsUsed = %v, teks = %q, panggilan gateway = %d", tools, text, calls)
	}
	if !strings.Contains(text, "42") {
		t.Fatalf("hasil verifikasi harus sampai ke balasan: teks = %q", text)
	}
	if strings.Contains(text, "belum terbukti jalan") {
		t.Fatalf("balasan terverifikasi tidak boleh membawa catatan belum-terverifikasi: teks = %q", text)
	}
	if calls != 5 {
		t.Fatalf("panggilan gateway = %d, mau 5", calls)
	}
}

// Tes regresi: jalur native, model menjawab teks (tanpa tool) tepat
// saat batas habis — cabang tanpa-tool-call juga harus menjalankan
// fase verifikasi, bukan menutup balasan dengan catatan saja.
func TestNativeVerifiesAfterRoundLimitTextReply(t *testing.T) {
	calls := 0
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			io.WriteString(w, `{"data":[{"id":"toolbot"}]}`)
		case "POST /v1/chat/completions":
			var body struct {
				Model    string
				Messages []struct {
					Role    string
					Content string
				}
			}
			json.NewDecoder(r.Body).Decode(&body)
			calls++
			last := ""
			if len(body.Messages) > 0 {
				last = body.Messages[len(body.Messages)-1].Content
			}
			replyTool := func(name, arg string) {
				args, _ := json.Marshal(object{"arg": arg})
				payload, _ := json.Marshal(object{"choices": []object{{"message": object{"content": "", "tool_calls": []object{{"id": "call_1", "type": "function", "function": object{"name": name, "arguments": string(args)}}}}}}})
				w.Write(payload)
			}
			replyText := func(content string) {
				payload, _ := json.Marshal(object{"choices": []object{{"message": object{"content": content}}}})
				w.Write(payload)
			}
			if strings.Contains(last, "FASE VERIFIKASI") {
				replyTool("run_code", "python\nprint(6 * 7)")
				return
			}
			if strings.Contains(last, "BATAS PUTARAN TOOL") {
				replyText("Ringkasan: menulis app.py dan app2.py, belum sempat verifikasi.")
				return
			}
			switch calls {
			case 1:
				replyTool("write_file", "app.py\nprint(\"hi\")")
			case 2:
				replyTool("write_file", "app2.py\nprint(\"x\")")
			case 3:
				// Batas habis selagi model menjawab teks tanpa tool.
				replyText("Kode sudah ditulis, tinggal dijalankan.")
			default:
				replyText("Selesai, kode sudah dijalankan dan hasilnya 42.")
			}
		default:
			http.NotFound(w, r)
		}
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 2}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 tulis dan uji program"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	text, _ := reply["text"].(string)
	tools, _ := reply["toolsUsed"].([]any)
	verified := false
	for _, tool := range tools {
		if tool == "run_code" {
			verified = true
		}
	}
	if !verified {
		t.Fatalf("verifikasi harus jalan sesudah batas habis (jalur native, balasan teks): toolsUsed = %v, teks = %q, panggilan gateway = %d", tools, text, calls)
	}
	if !strings.Contains(text, "42") {
		t.Fatalf("hasil verifikasi harus sampai ke balasan: teks = %q", text)
	}
	if strings.Contains(text, "belum terbukti jalan") {
		t.Fatalf("balasan terverifikasi tidak boleh membawa catatan belum-terverifikasi: teks = %q", text)
	}
	if calls != 5 {
		t.Fatalf("panggilan gateway = %d, mau 5", calls)
	}
}
