package musehood

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Tes kelanjutan loop agen: balasan terpotong batas token
// (finish_reason=length), balasan kosong, dan model berhenti di
// tengah tugas sambil mengumumkan langkah berikutnya.

func TestAnnouncesContinuation(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"Langkah 1 selesai — file tersimpan. Saya lanjut jalankan verifikasi awal.", true},
		{"Baik, sekarang saya akan menjalankan file itu.", true},
		{"Next, I'll run the tests.", true},
		{"Tugas telah selesai dikerjakan secara tuntas.", false},
		{"Selesai, Arman. Semua langkah tuntas.", false},
		{"Berikut hasil akhirnya: 42.", false},
		{"", false},
	}
	for _, c := range cases {
		if got := announcesContinuation(c.text); got != c.want {
			t.Fatalf("announcesContinuation(%q) = %v, mau %v", c.text, got, c.want)
		}
	}
}

// Balasan native terpotong (finish_reason=length) tanpa tool call:
// loop harus mengirim prompt kelanjutan dan meneruskan sampai model
// menjawab tuntas, bukan berhenti pada teks terpotong.
func TestNativeLengthContinuation(t *testing.T) {
	calls := 0
	var sawLengthPrompt bool
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "terpotong karena batas token output") {
			sawLengthPrompt = true
		}
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"jawaban panjang yang terpot\"},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"jawaban tuntas\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"streamingEnabled": true}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 jawab panjang"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "jawaban tuntas" {
		t.Fatal("balasan terpotong harus dilanjutkan sampai tuntas:", msgs[1])
	}
	if !sawLengthPrompt {
		t.Fatal("prompt kelanjutan length tidak terkirim ke gateway")
	}
	if calls != 2 {
		t.Fatalf("panggilan gateway = %d, mau 2", calls)
	}
}

// Tool call yang ikut terpotong (finish_reason=length) TIDAK boleh
// dijalankan (argumennya belum tentu utuh); sesudah prompt
// kelanjutan, model mengulang tool call yang utuh dan tool berjalan
// tepat sekali.
func TestNativeLengthTruncatedToolNotExecuted(t *testing.T) {
	calls := 0
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(raw), `"role":"tool"`) || strings.Contains(string(raw), `"role": "tool"`) {
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"tool selesai\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		if calls == 1 {
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_x\",\"type\":\"function\",\"function\":{\"name\":\"current_time\",\"arguments\":\"{\\\"arg\\\":\\\"\\\"}\"}}]},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_y\",\"type\":\"function\",\"function\":{\"name\":\"current_time\",\"arguments\":\"{\\\"arg\\\":\\\"\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n")
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"streamingEnabled": true}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 jam berapa"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "tool selesai" {
		t.Fatal(msgs[1])
	}
	tc := asObjects(msgs[1]["toolCalls"])
	if len(tc) != 1 {
		t.Fatalf("tool terpotong tidak boleh jalan; toolCalls = %v, mau tepat 1", msgs[1]["toolCalls"])
	}
}

// Balasan native kosong (konten kosong, tanpa tool call, tanpa
// error) dicoba sekali lagi sebelum menyerah.
func TestNativeEmptyRetry(t *testing.T) {
	calls := 0
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		calls++
		if calls == 1 {
			io.WriteString(w, `{"choices":[{"message":{"content":""},"finish_reason":"stop"}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"jawaban sesudah retry"},"finish_reason":"stop"}]}`)
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"streamingEnabled": false}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 halo"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "jawaban sesudah retry" {
		t.Fatal("balasan kosong harus dicoba sekali lagi:", msgs[1])
	}
	if calls != 2 {
		t.Fatalf("panggilan gateway = %d, mau 2", calls)
	}
}

// Jalur teks: balasan kosong pertama dicoba sekali lagi.
func TestTextPathEmptyRetry(t *testing.T) {
	calls := 0
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"toolbot"}]}`)
			return
		}
		calls++
		if calls == 1 {
			io.WriteString(w, `{"choices":[{"message":{"content":""}}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"halo dari retry"}}]}`)
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"nativeToolsEnabled": false}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo halo"}, 202)
	msgs := f.finish(2)
	if msgs[1]["text"] != "halo dari retry" {
		t.Fatal("balasan kosong jalur teks harus dicoba sekali lagi:", msgs[1])
	}
}

// Jalur teks: model memakai tool lalu berhenti sambil mengumumkan
// langkah berikutnya tanpa tool call → dorongan kelanjutan terbatas
// membuat tugas diteruskan sampai tuntas dalam balasan yang sama.
func TestTextPathContinuationNudge(t *testing.T) {
	calls := 0
	var sawNudge bool
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"toolbot"}]}`)
			return
		}
		var body struct {
			Messages []struct {
				Role    string
				Content string
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if strings.Contains(m.Content, "belum memakai tool apa pun") {
				sawNudge = true
			}
		}
		calls++
		switch calls {
		case 1:
			io.WriteString(w, `{"choices":[{"message":{"content":"<<TOOL:current_time>><</TOOL>>"}}]}`)
		case 2:
			io.WriteString(w, `{"choices":[{"message":{"content":"Langkah 1 selesai. Saya lanjut jalankan langkah berikutnya."}}]}`)
		case 3:
			io.WriteString(w, `{"choices":[{"message":{"content":"<<TOOL:current_time>><</TOOL>>"}}]}`)
		default:
			io.WriteString(w, `{"choices":[{"message":{"content":"Selesai, tugas tuntas."}}]}`)
		}
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"nativeToolsEnabled": false}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo kerjakan dua langkah"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	tools, _ := reply["toolsUsed"].([]any)
	if len(tools) != 2 {
		t.Fatalf("toolsUsed = %v, mau 2 (tool awal + tool sesudah dorongan)", reply["toolsUsed"])
	}
	if !strings.Contains(reply["text"].(string), "Selesai, tugas tuntas.") {
		t.Fatal("balasan akhir harus tuntas:", reply)
	}
	if !sawNudge {
		t.Fatal("prompt dorongan kelanjutan tidak terkirim")
	}
}
