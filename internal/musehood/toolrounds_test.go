package musehood

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Tes batas putaran tool yang bisa diatur (Settings.MaxToolRounds) dan
// perilaku loop agen: lanjut sampai selesai, verifikasi kode, dan
// catatan jujur bila batas tercapai.

func TestMaxToolRoundsSetting(t *testing.T) {
	cases := []struct {
		set  int
		want int
	}{
		{0, defaultMaxToolRounds},
		{-3, defaultMaxToolRounds},
		{1, 1},
		{5, 5},
		{25, 25},
		{100, maxToolRoundsLimit},
	}
	for _, c := range cases {
		if got := (settings{MaxToolRounds: c.set}).maxToolRounds(); got != c.want {
			t.Fatalf("MaxToolRounds=%d -> %d, mau %d", c.set, got, c.want)
		}
	}
	if defaultMaxToolRounds != 12 {
		t.Fatalf("bawaan harus 12, dapat %d", defaultMaxToolRounds)
	}
}

func TestSettingsMaxToolRoundsValidation(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 30}}, 400)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": -1}}, 400)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 5}}, 200)
	st := f.state()["settings"].(object)
	if st["maxToolRounds"] != float64(5) {
		t.Fatalf("state maxToolRounds = %v, mau 5", st["maxToolRounds"])
	}
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 0}}, 200)
	st = f.state()["settings"].(object)
	if _, ok := st["maxToolRounds"]; ok {
		t.Fatalf("maxToolRounds 0 harus hilang dari state (omitempty): %v", st["maxToolRounds"])
	}
}

// Mock yang selalu meminta tool yang sama: dengan batas 2 putaran, loop
// teks harus berhenti sesudah 2 eksekusi tool, mencoba satu putaran
// ringkasan akhir tanpa tool (mock tetap membalas blok tool), dan
// balasan akhir memuat catatan jujur bahwa batas tercapai.
func TestChatWithToolsRoundLimitHonestNote(t *testing.T) {
	calls := 0
	var sawContinueUntilDone, sawLastRound bool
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
		calls++
		for _, m := range body.Messages {
			if strings.Contains(m.Content, "Lanjutkan tugasmu sampai selesai") {
				sawContinueUntilDone = true
			}
			if strings.Contains(m.Content, "putaran tool terakhir") {
				sawLastRound = true
			}
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"<<TOOL:current_time>><</TOOL>>"}}]}`)
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"nativeToolsEnabled": false, "maxToolRounds": 2}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo cek waktu terus"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	tools, _ := reply["toolsUsed"].([]any)
	if len(tools) != 2 {
		t.Fatalf("toolsUsed = %v, mau tepat 2 eksekusi", reply["toolsUsed"])
	}
	text := reply["text"].(string)
	if !strings.Contains(text, "batas 2 putaran tool") || !strings.Contains(text, "belum sepenuhnya tuntas") {
		t.Fatalf("balasan harus memuat catatan jujur batas putaran: %q", text)
	}
	if strings.Contains(text, "<<TOOL:") {
		t.Fatalf("blok tool tidak boleh bocor ke balasan: %q", text)
	}
	if calls != 4 {
		t.Fatalf("panggilan gateway = %d, mau 4 (awal + 2 lanjutan + 1 ringkasan akhir)", calls)
	}
	if !sawContinueUntilDone {
		t.Fatal("pesan lanjutan harus meminta model meneruskan tugas sampai selesai")
	}
	if !sawLastRound {
		t.Fatal("putaran terakhir harus diberi tahu ke model")
	}
}

// Regresi heavy test 4: kursi beralias ("rsx/toolbot") diarahkan lewat
// providerConfig — batas putaran dari setting harus tetap berlaku, bukan
// jatuh ke bawaan 12 karena struct setting kosong.
func TestChatWithToolsRoundLimitAliasSeat(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"toolbot"}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"<<TOOL:current_time>><</TOOL>>"}}]}`)
	}
	f := setup(t, handler)
	provs := asObjects(f.state()["providers"])
	baseURL := provs[0]["baseUrl"].(string)
	f.api("POST", "/api/providers", object{"name": "AliasUji", "alias": "rsx", "baseUrl": baseURL, "apiKey": secret, "protocol": "openai"}, 201)
	f.api("POST", "/api/settings", object{"settings": object{"nativeToolsEnabled": false, "maxToolRounds": 2}, "seats": []object{{"code": "M01", "model": "rsx/toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo cek waktu terus"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	tools, _ := reply["toolsUsed"].([]any)
	if len(tools) != 2 {
		t.Fatalf("kursi beralias: toolsUsed = %v, mau tepat 2 eksekusi (batas setting)", reply["toolsUsed"])
	}
	text := reply["text"].(string)
	if !strings.Contains(text, "batas 2 putaran tool") || !strings.Contains(text, "belum sepenuhnya tuntas") {
		t.Fatalf("kursi beralias: balasan harus memuat catatan jujur batas putaran: %q", text)
	}
}

// Skenario buat program dalam satu balasan (jalur teks): tulis file,
// jalankan (hasil salah), perbaiki, jalankan lagi (benar), lalu lapor.
// Butuh 4 putaran tool — lebih dari batas lama 3 — dan harus tuntas
// tanpa chat tambahan dengan batas bawaan.
func TestChatWithToolsCodingFlowOneReply(t *testing.T) {
	buggy := "print(list(range(1, 11)))"
	fixed := "def prima(n):\n    hasil = []\n    x = 2\n    while len(hasil) < n:\n        if all(x % p for p in hasil):\n            hasil.append(x)\n        x += 1\n    return hasil\nprint(prima(10))"
	step := 0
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
		last := body.Messages[len(body.Messages)-1].Content
		step++
		reply := func(content string) {
			raw, _ := json.Marshal(object{"choices": []object{{"message": object{"content": content}}}})
			w.Write(raw)
		}
		switch step {
		case 1:
			reply("<<TOOL:write_file>>\nprima.py\n" + buggy + "\n<</TOOL>>")
		case 2:
			if !strings.Contains(last, "Hasil tool write_file") {
				http.Error(w, "hasil write_file tidak diteruskan", 400)
				return
			}
			reply("<<TOOL:run_code>>\npython\n" + buggy + "\n<</TOOL>>")
		case 3:
			// Output run pertama adalah 1..10 (bukan prima) -> perbaiki.
			if !strings.Contains(last, "[1, 2, 3, 4, 5, 6, 7, 8, 9, 10]") {
				http.Error(w, "output run pertama tidak diteruskan: "+last, 400)
				return
			}
			reply("<<TOOL:edit_file>>\nprima.py\n<<<OLD>>>\n" + buggy + "\n<<<NEW>>>\n" + fixed + "\n<</TOOL>>")
		case 4:
			reply("<<TOOL:run_code>>\npython\n" + fixed + "\n<</TOOL>>")
		default:
			if !strings.Contains(last, "[2, 3, 5, 7, 11, 13, 17, 19, 23, 29]") {
				http.Error(w, "output run kedua tidak diteruskan: "+last, 400)
				return
			}
			reply("Selesai. Program prima.py mencetak 10 bilangan prima pertama: [2, 3, 5, 7, 11, 13, 17, 19, 23, 29]. Sudah dijalankan dan outputnya benar.")
		}
	}
	f := setup(t, handler)
	f.api("POST", "/api/settings", object{"settings": object{"nativeToolsEnabled": false}, "seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo buat program Python yang mencetak 10 bilangan prima pertama, jalankan, dan pastikan outputnya benar"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	if reply["status"] != "completed" {
		t.Fatalf("status balasan = %v", reply)
	}
	text := reply["text"].(string)
	if !strings.Contains(text, "[2, 3, 5, 7, 11, 13, 17, 19, 23, 29]") {
		t.Fatalf("balasan akhir harus memuat output prima yang benar: %q", text)
	}
	if strings.Contains(text, "batas") && strings.Contains(text, "putaran tool") {
		t.Fatalf("tidak boleh ada catatan batas putaran bila tugas tuntas: %q", text)
	}
	tools, _ := reply["toolsUsed"].([]any)
	if len(tools) != 4 {
		t.Fatalf("toolsUsed = %v, mau 4 (write, run, edit, run)", reply["toolsUsed"])
	}
	if step != 5 {
		t.Fatalf("panggilan gateway = %d, mau 5", step)
	}
}

// Jalur native: mock selalu mengembalikan tool_calls; dengan batas 2,
// hanya 2 tool yang dijalankan, putaran ringkasan akhir tanpa tool
// dicoba (mock tetap membalas tool_calls kosong) sehingga balasan
// akhir memuat catatan jujur.
func TestNativeToolRoundLimit(t *testing.T) {
	calls := 0
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"m"}]}`)
			return
		}
		calls++
		io.WriteString(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"current_time","arguments":"{\"arg\":\"\"}"}}]}}]}`)
	}
	f := setup(t, gateway)
	f.api("POST", "/api/settings", object{"settings": object{"maxToolRounds": 2}}, 200)
	f.api("POST", "/api/message", object{"text": "@M01 jam berapa"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	tools, _ := reply["toolsUsed"].([]any)
	if len(tools) != 2 {
		t.Fatalf("toolsUsed = %v, mau tepat 2 eksekusi native", reply["toolsUsed"])
	}
	text := reply["text"].(string)
	if !strings.Contains(text, "batas 2 putaran tool") {
		t.Fatalf("balasan native harus memuat catatan jujur batas putaran: %q", text)
	}
	if calls != 4 {
		t.Fatalf("panggilan gateway = %d, mau 4 (2 putaran tool + 1 penutup + 1 ringkasan akhir)", calls)
	}
}
