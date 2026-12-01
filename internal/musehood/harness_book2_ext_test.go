package musehood

// Tes regresi lanjutan Book 2: rollout persisten, aturan awalan
// shell, send_input, dan verifikasi lintas-kursi. Lihat
// docs/harness-book2.md.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// --- Item 2: aturan awalan shell ---

func TestShellRuleDecision(t *testing.T) {
	rules := []shellRule{
		{Prefix: "git status", Decision: "allow"},
		{Prefix: "git", Decision: "prompt"},
		{Prefix: "rm", Decision: "deny"},
		{Prefix: "sudo", Decision: "deny"},
	}
	cases := []struct {
		command string
		want    string
	}{
		{"git status", "allow"},
		{"git status --short", "allow"},
		{"/usr/bin/git status", "allow"},
		{"git push origin main", "prompt"}, // awalan "git" saja yang cocok
		{"rm -rf build", "deny"},
		{"sudo ls", "deny"},
		{"ls -la", "prompt"},    // tanpa aturan cocok: perilaku lama
		{"gitstatus", "prompt"}, // token utuh, bukan potongan kata
		{"echo git status", "prompt"},
		{"./git status", "prompt"},   // executable lokal tidak mewarisi aturan binary sistem
		{"bin/git status", "prompt"}, // path relatif hanya cocok persis
	}
	for _, c := range cases {
		got, _ := shellRuleDecision(rules, c.command)
		if got != c.want {
			t.Errorf("shellRuleDecision(%q) = %q, mau %q", c.command, got, c.want)
		}
	}
	// Deny menang walau ada allow yang lebih panjang.
	got, _ := shellRuleDecision([]shellRule{{Prefix: "rm -rf", Decision: "allow"}, {Prefix: "rm", Decision: "deny"}}, "rm -rf x")
	if got != "deny" {
		t.Errorf("deny harus menang atas allow: %q", got)
	}
	// Seri panjang: prompt menang atas allow.
	got, _ = shellRuleDecision([]shellRule{{Prefix: "ls", Decision: "allow"}, {Prefix: "ls", Decision: "prompt"}}, "ls")
	if got != "prompt" {
		t.Errorf("seri harus prompt: %q", got)
	}
	// Tanpa aturan: selalu prompt.
	if got, _ := shellRuleDecision(nil, "echo halo"); got != "prompt" {
		t.Errorf("tanpa aturan harus prompt: %q", got)
	}
}

func TestShellSimpleCommand(t *testing.T) {
	for _, cmd := range []string{"echo halo", "git status", "ls -la /tmp"} {
		if !shellSimpleCommand(cmd) {
			t.Errorf("%q harus sederhana", cmd)
		}
	}
	for _, cmd := range []string{
		"echo a; echo b", "echo a && rm x", "cat f | grep x", "echo $(whoami)",
		"echo `id`", "echo x > f", "curl http://x", "rm -rf /", "echo a\necho b",
	} {
		if shellSimpleCommand(cmd) {
			t.Errorf("%q tidak boleh sederhana", cmd)
		}
	}
}

func TestShellRulesScenario(t *testing.T) {
	f := scenarioSetup(t)
	ctx := ompRoomCtx()
	f.api("POST", "/api/settings", object{"settings": object{"shellRules": []object{
		{"prefix": "echo", "decision": "allow"},
		{"prefix": "rm", "decision": "deny"},
	}}}, 200)

	// allow + sederhana: jalan tanpa persetujuan.
	out := ompRun(t, f, ctx, "run_shell", "echo halo-aturan")
	if !strings.Contains(out, "halo-aturan") {
		t.Fatalf("run_shell allow harus jalan: %q", out)
	}
	if pending := f.app.pendingApprovals(); len(pending) != 0 {
		t.Fatalf("allow sederhana tidak boleh meminta persetujuan: %v", pending)
	}

	// deny: ditolak tanpa persetujuan dan tanpa eksekusi.
	out = ompRun(t, f, ctx, "run_shell", "rm -rf apapun")
	if !strings.Contains(out, "deny") {
		t.Fatalf("run_shell deny harus ditolak: %q", out)
	}
	if pending := f.app.pendingApprovals(); len(pending) != 0 {
		t.Fatalf("deny tidak boleh meminta persetujuan: %v", pending)
	}

	// allow tetapi kompleks (rantai): kembali ke persetujuan pemilik.
	done := make(chan string, 1)
	go func() { done <- ompRun(t, f, ctx, "run_shell", "echo satu; echo dua") }()
	ompApproveNext(t, f, "shell")
	select {
	case out := <-done:
		if !strings.Contains(out, "satu") || !strings.Contains(out, "dua") {
			t.Fatalf("perintah kompleks sesudah persetujuan: %q", out)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("run_shell kompleks tidak selesai")
	}

	// Validasi pengaturan: keputusan tidak dikenal ditolak.
	f.api("POST", "/api/settings", object{"settings": object{"shellRules": []object{
		{"prefix": "ls", "decision": "bebas"},
	}}}, 400)
	f.api("POST", "/api/settings", object{"settings": object{"verifierSeat": "TIDAK-ADA"}}, 400)
}

// --- Item 3: send_input ---

func TestSendInputScenario(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	child := room{ID: "room-anak-send", Name: "Sub: uji send", SeatCodes: []string{"M01"}, SubagentOf: defaultRoomID}
	f.app.data.Rooms = append(f.app.data.Rooms, child)
	running := &job{ID: "job-anak-send", RoomID: child.ID, Status: "processing", Kind: "subagent", Steps: []step{{Seat: "M01", Kind: "chat", Status: "pending", QueueID: "123e4567-e89b-12d3-a456-426614174000"}}}
	f.app.data.Jobs = append(f.app.data.Jobs, running)
	f.app.mu.Unlock()

	// Tanpa interrupt: diantrekan.
	out := f.app.toolSendInput(context.Background(), ompSeat(), `{"id":"room-anak-send","input":"lanjutkan dengan cara B"}`)
	if !strings.Contains(out, "diantrekan") {
		t.Fatalf("send_input tanpa interrupt harus mengantre: %q", out)
	}
	f.app.mu.Lock()
	if len(f.app.data.findRoom(child.ID).PendingInputs) != 1 {
		f.app.mu.Unlock()
		t.Fatal("PendingInputs harus berisi 1 masukan")
	}
	// Pekerjaan selesai -> masukan antrean dijalankan sebagai pekerjaan baru.
	f.app.completeJobLocked(running)
	jobs := 0
	var followUp *job
	for _, j := range f.app.data.Jobs {
		if j.RoomID == child.ID {
			jobs++
			if j.ID != running.ID {
				followUp = j
			}
		}
	}
	pendingLeft := len(f.app.data.findRoom(child.ID).PendingInputs)
	f.app.mu.Unlock()
	if jobs != 2 || followUp == nil || pendingLeft != 0 {
		t.Fatalf("masukan antrean harus jadi pekerjaan lanjutan: jobs=%d pending=%d", jobs, pendingLeft)
	}
	if followUp.Prompt != "lanjutkan dengan cara B" {
		t.Fatalf("prompt pekerjaan lanjutan = %q", followUp.Prompt)
	}

	// Interrupt: pekerjaan berjalan dibatalkan, masukan baru langsung jalan.
	f.app.mu.Lock()
	running2 := &job{ID: "job-anak-send-2", RoomID: child.ID, Status: "processing", Kind: "subagent", Steps: []step{{Seat: "M01", Kind: "chat", Status: "pending", QueueID: "123e4567-e89b-12d3-a456-426614174001"}}}
	f.app.data.Jobs = append(f.app.data.Jobs, running2)
	f.app.data.Messages = append(f.app.data.Messages, &message{ID: "msg-anak-send", AuthorType: "seat", JobID: running2.ID, Status: "typing", RoomID: child.ID})
	f.app.mu.Unlock()
	out = f.app.toolSendInput(context.Background(), ompSeat(), "room-anak-send\ninterrupt:true\nberhenti, kerjakan yang ini saja")
	if !strings.Contains(out, "dibatalkan") {
		t.Fatalf("send_input interrupt harus membatalkan pekerjaan lama: %q", out)
	}
	f.app.mu.Lock()
	if running2.Status != "error" {
		f.app.mu.Unlock()
		t.Fatalf("pekerjaan lama harus error sesudah interrupt: %q", running2.Status)
	}
	foundNote := false
	for _, m := range f.app.data.Messages {
		if m.ID == "msg-anak-send" && strings.Contains(m.Error, "Disela") {
			foundNote = true
		}
	}
	f.app.mu.Unlock()
	if !foundNote {
		t.Fatal("pesan yang disela harus membawa catatan jujur")
	}

	// Error: id tidak dikenal, ruang bukan subagent, masukan kosong.
	if out := f.app.toolSendInput(context.Background(), ompSeat(), `{"id":"tidak-ada","input":"x"}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("id tidak dikenal harus error: %q", out)
	}
	if out := f.app.toolSendInput(context.Background(), ompSeat(), `{"id":"`+defaultRoomID+`","input":"x"}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("ruang bukan subagent harus error: %q", out)
	}
	if out := f.app.toolSendInput(context.Background(), ompSeat(), `{"id":"room-anak-send","input":""}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("masukan kosong harus error: %q", out)
	}
}

// --- Item 1 + 4: rollout + verifikasi lintas-kursi ---

// crossVerifyGateway adalah gateway skrip untuk skenario rollout +
// verifikasi lintas-kursi: kursi penulis (model toolbot) menulis
// hitung.py lalu memverifikasi dengan run_code; kursi pemeriksa
// (model verifierbot) membaca file lalu memberi PUTUSAN: OK.
func crossVerifyGateway(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/models":
		io.WriteString(w, `{"data":[{"id":"toolbot"},{"id":"verifierbot"}]}`)
	case "POST /v1/chat/completions":
		var body struct {
			Model    string
			Messages []struct {
				Role    string
				Content string
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		last := ""
		if len(body.Messages) > 0 {
			last = body.Messages[len(body.Messages)-1].Content
		}
		reply := func(content string) {
			payload, _ := json.Marshal(object{"choices": []object{{"message": object{"content": content}}}})
			w.Write(payload)
		}
		switch body.Model {
		case "toolbot":
			switch {
			case strings.Contains(last, "FASE VERIFIKASI (wajib"):
				reply("<<TOOL:run_code>>\npython\nprint(2 + 3)\n<</TOOL>>")
			case strings.Contains(last, "Hasil tool run_code"):
				reply("Selesai: hitung.py tersimpan dan sudah dijalankan, keluarannya 5.")
			case strings.Contains(last, "Hasil tool write_file"):
				reply("File hitung.py sudah tersimpan.")
			default:
				reply("<<TOOL:write_file>>\nhitung.py\nprint(2 + 3)\n<</TOOL>>")
			}
		case "verifierbot":
			switch {
			case strings.Contains(last, "Hasil tool read_file"):
				reply("PUTUSAN: OK\nFile hitung.py terbaca berisi print(2 + 3) dan klaim penulis terbukti.")
			case strings.Contains(last, "FASE VERIFIKASI LINTAS-KURSI"):
				reply("<<TOOL:read_file>>\nhitung.py\n<</TOOL>>")
			default:
				reply("PUTUSAN: GAGAL\nTidak ada konteks verifikasi.")
			}
		default:
			reply("balasan " + body.Model)
		}
	default:
		http.NotFound(w, r)
	}
}

func TestRolloutAndCrossVerifyScenario(t *testing.T) {
	f := setup(t, crossVerifyGateway)
	f.api("POST", "/api/settings", object{
		"settings": object{"verifierSeat": "M02"},
		"seats":    []object{{"code": "M01", "model": "toolbot"}, {"code": "M02", "model": "verifierbot"}},
	}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo buat file hitung.py yang mencetak 2+3 lalu jalankan"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	text, _ := reply["text"].(string)
	if reply["status"] != "completed" {
		t.Fatalf("balasan tidak selesai: %v", reply)
	}
	if !strings.Contains(text, "Verifikasi lintas-kursi oleh") || !strings.Contains(text, "OK (terbukti jalan)") {
		t.Fatalf("balasan harus membawa hasil verifikasi lintas-kursi: %q", text)
	}
	rollout, _ := reply["rollout"].(map[string]any)
	if rollout == nil {
		t.Fatalf("balasan harus membawa rollout: %v", reply)
	}
	if rollout["wroteCode"] != true || rollout["verified"] != true || rollout["verifyOk"] != true {
		t.Fatalf("rollout verifikasi penulis salah: %v", rollout)
	}
	files, _ := rollout["filesChanged"].([]any)
	if len(files) != 1 || files[0] != "hitung.py" {
		t.Fatalf("rollout filesChanged = %v", rollout["filesChanged"])
	}
	cv, _ := rollout["crossVerify"].(map[string]any)
	if cv == nil || cv["verdict"] != "ok" || cv["seat"] != "M02" {
		t.Fatalf("rollout crossVerify salah: %v", rollout["crossVerify"])
	}

	// Endpoint rollout: catatan + replay urutan kejadian.
	id, _ := reply["id"].(string)
	got := f.api("GET", "/api/rollout?messageId="+id, nil, 200)
	replay, _ := got["replay"].(string)
	for _, want := range []string{"Rollout balasan", "write_file", "run_code", "Verifikasi lintas-kursi: ok"} {
		if !strings.Contains(replay, want) {
			t.Fatalf("replay tidak memuat %q: %q", want, replay)
		}
	}
	// Daftar rollout memuat balasan ini.
	list := f.api("GET", "/api/rollouts?limit=10", nil, 200)
	entries, _ := list["rollouts"].([]any)
	found := false
	for _, e := range entries {
		if entry, _ := e.(map[string]any); entry["messageId"] == id && entry["crossVerify"] == "ok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("daftar rollout tidak memuat balasan: %v", list)
	}
	// Pesan tanpa rollout -> 404 jujur.
	ownerID, _ := msgs[0]["id"].(string)
	f.api("GET", "/api/rollout?messageId="+ownerID, nil, 404)
	f.api("GET", "/api/rollout?messageId=tidak-ada", nil, 404)
}

func TestCrossVerifyUnavailableAndDisabled(t *testing.T) {
	// Tanpa kursi pemeriksa: catatan jujur + verdict unavailable.
	f := setup(t, crossVerifyGateway)
	f.api("POST", "/api/settings", object{
		"seats": []object{{"code": "M01", "model": "toolbot"}},
	}, 200)
	f.api("POST", "/api/message", object{"text": "@Plamo buat file hitung.py yang mencetak 2+3 lalu jalankan"}, 202)
	msgs := f.finish(2)
	text, _ := msgs[1]["text"].(string)
	if !strings.Contains(text, "Verifikasi lintas-kursi tidak tersedia") {
		t.Fatalf("tanpa pemeriksa harus ada catatan jujur: %q", text)
	}
	rollout, _ := msgs[1]["rollout"].(map[string]any)
	cv, _ := rollout["crossVerify"].(map[string]any)
	if cv == nil || cv["verdict"] != "unavailable" {
		t.Fatalf("verdict harus unavailable: %v", rollout)
	}

	// Fitur dimatikan: tanpa catatan, tanpa crossVerify.
	f2 := setup(t, crossVerifyGateway)
	f2.api("POST", "/api/settings", object{
		"settings": object{"crossVerifyEnabled": false, "verifierSeat": "M02"},
		"seats":    []object{{"code": "M01", "model": "toolbot"}, {"code": "M02", "model": "verifierbot"}},
	}, 200)
	f2.api("POST", "/api/message", object{"text": "@Plamo buat file hitung.py yang mencetak 2+3 lalu jalankan"}, 202)
	msgs2 := f2.finish(2)
	text2, _ := msgs2[1]["text"].(string)
	if strings.Contains(text2, "Verifikasi lintas-kursi") {
		t.Fatalf("fitur mati tidak boleh menambah catatan: %q", text2)
	}
	rollout2, _ := msgs2[1]["rollout"].(map[string]any)
	if _, ok := rollout2["crossVerify"]; ok {
		t.Fatalf("fitur mati tidak boleh mengisi crossVerify: %v", rollout2)
	}
}
