package musehood

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Tes untuk 5 opsi lanjutan Book 1 (docs/harness-book1.md):
// reactive compact penuh, budget token per lapisan, propagasi abort
// induk->subagent, fase verifikasi terpisah, dan state lintas-putaran.

func TestTurnStateRecordTool(t *testing.T) {
	ts := &turnState{}
	ts.recordTool("write_file", `{"path":"src/main.py","content":"print(1)"}`, "OK")
	if !ts.WroteCode {
		t.Error("menulis file .py harus menandai WroteCode")
	}
	if len(ts.FilesChanged) != 1 || ts.FilesChanged[0] != "src/main.py" {
		t.Errorf("FilesChanged harus mencatat path, dapat %v", ts.FilesChanged)
	}
	// Menulis file yang sama dua kali tidak menggandakan daftar.
	ts.recordTool("edit_file", `{"path":"src/main.py","oldString":"a","newString":"b"}`, "OK")
	if len(ts.FilesChanged) != 1 {
		t.Errorf("file yang sama tidak boleh tercatat dua kali, dapat %v", ts.FilesChanged)
	}
	if ts.Verified {
		t.Error("belum ada tool verifikasi; Verified harus false")
	}
	ts.recordTool("run_tests", "{}", "Tes SUKSES: 3 lulus")
	if !ts.Verified || !ts.VerifyOK {
		t.Error("run_tests sukses harus menandai Verified + VerifyOK")
	}
	ts.recordTool("run_tests", "{}", "Error: 1 tes gagal")
	if !ts.Verified || ts.VerifyOK {
		t.Error("run_tests gagal harus menandai Verified tanpa VerifyOK")
	}
	if len(ts.ToolsUsed) != 4 {
		t.Errorf("ToolsUsed harus mencatat semua tool, dapat %v", ts.ToolsUsed)
	}
	line := ts.statusLine()
	if !strings.Contains(line, "src/main.py") || !strings.Contains(line, "verifikasi") {
		t.Errorf("statusLine harus menyebut file + verifikasi, dapat %q", line)
	}
}

func TestEstimateTokensAndTrimToTokenBudget(t *testing.T) {
	if got := estimateTokens(""); got != 0 {
		t.Errorf("teks kosong harus 0 token, dapat %d", got)
	}
	if got := estimateTokens("abcd"); got != 1 {
		t.Errorf("4 rune harus ~1 token, dapat %d", got)
	}
	short := "halo dunia"
	if got := trimToTokenBudget(short, 100, "uji"); got != short {
		t.Error("teks di bawah budget tidak boleh berubah")
	}
	big := strings.Repeat("x", 4000)
	out := trimToTokenBudget(big, 100, "uji")
	if estimateTokens(out) > 130 { // 100 token isi + penanda
		t.Errorf("hasil pangkas terlalu panjang: %d token", estimateTokens(out))
	}
	if !strings.Contains(out, "dipangkas karena melebihi budget token") {
		t.Error("hasil pangkas harus membawa penanda jujur")
	}
	// Aman UTF-8: memangkas di tengah rune tidak merusak string.
	uni := strings.Repeat("é", 1000)
	outUni := trimToTokenBudget(uni, 10, "uji")
	if !strings.HasPrefix(outUni, "é") {
		t.Error("pemangkasan harus aman UTF-8")
	}
}

func TestReactiveCompactHistory(t *testing.T) {
	history := []gatewayMessage{{"system", "sistem"}}
	for i := 0; i < 30; i++ {
		history = append(history, gatewayMessage{"user", "pesan lama"})
	}
	// Ringkasan berhasil: sistem + ringkasan + 10 terakhir.
	ok := reactiveCompactHistory(context.Background(), history, func(ctx context.Context, input []gatewayMessage) (string, error) {
		if len(input) != 2 || !strings.Contains(input[0].Content, "Ringkas") {
			t.Errorf("masukan ringkasan tidak sesuai: %v", input)
		}
		return "Ringkasan padat percakapan.", nil
	})
	if len(ok) != 12 {
		t.Fatalf("hasil compact harus sistem + ringkasan + 10 terakhir, dapat %d", len(ok))
	}
	if ok[0].Role != "system" {
		t.Error("pesan sistem harus dipertahankan")
	}
	if !strings.Contains(ok[1].Content, "Ringkasan padat percakapan.") {
		t.Error("pesan kedua harus ringkasan")
	}
	// Ringkasan gagal: fallback ke pemotongan (sistem + 8 terakhir).
	fallback := reactiveCompactHistory(context.Background(), history, func(ctx context.Context, input []gatewayMessage) (string, error) {
		return "", errors.New("gateway mati")
	})
	if len(fallback) != 9 {
		t.Fatalf("fallback harus sistem + 8 terakhir, dapat %d", len(fallback))
	}
	// Ringkasan kosong juga fallback.
	empty := reactiveCompactHistory(context.Background(), history, func(ctx context.Context, input []gatewayMessage) (string, error) {
		return "  ", nil
	})
	if len(empty) != 9 {
		t.Fatalf("ringkasan kosong harus fallback potong, dapat %d", len(empty))
	}
	// Riwayat pendek: tidak ada yang diringkas, summarize tidak dipanggil.
	short := []gatewayMessage{{"system", "s"}, {"user", "u"}}
	called := false
	got := reactiveCompactHistory(context.Background(), short, func(ctx context.Context, input []gatewayMessage) (string, error) {
		called = true
		return "x", nil
	})
	if called {
		t.Error("riwayat pendek tidak boleh memanggil summarize")
	}
	if len(got) != 2 {
		t.Errorf("riwayat pendek harus utuh, dapat %d", len(got))
	}
}

func TestAppendVerificationNote(t *testing.T) {
	unverified := &turnState{WroteCode: true}
	out := appendVerificationNote("Selesai.", unverified)
	if !strings.Contains(out, "tidak dijalankan/dites") {
		t.Error("kode tanpa verifikasi harus mendapat catatan jujur")
	}
	// Tidak digandakan bila dipanggil dua kali.
	if again := appendVerificationNote(out, unverified); again != out {
		t.Error("catatan verifikasi tidak boleh digandakan")
	}
	verified := &turnState{WroteCode: true, Verified: true, VerifyOK: true}
	if got := appendVerificationNote("Selesai.", verified); got != "Selesai." {
		t.Error("kode terverifikasi tidak boleh mendapat catatan")
	}
	noCode := &turnState{}
	if got := appendVerificationNote("Halo.", noCode); got != "Halo." {
		t.Error("balasan tanpa kode tidak boleh mendapat catatan")
	}
	if got := appendVerificationNote("Halo.", nil); got != "Halo." {
		t.Error("state nil tidak boleh mengubah teks")
	}
}

func TestCancelSubagentsOfLocked(t *testing.T) {
	parent := room{ID: "induk", Name: "Induk"}
	child := room{ID: "anak", Name: "Sub: tugas", SubagentOf: "induk"}
	other := room{ID: "lain", Name: "Lain"}
	childJob := &job{ID: "job-anak", Status: "processing", RoomID: "anak",
		Steps: []step{{Seat: "M01", Kind: "chat", Status: "processing"}}}
	doneJob := &job{ID: "job-selesai", Status: "completed", RoomID: "anak"}
	otherJob := &job{ID: "job-lain", Status: "processing", RoomID: "lain"}
	childMsg := &message{ID: "msg-anak", JobID: "job-anak", Status: "typing", RoomID: "anak"}
	a := &App{
		data:    data{Rooms: []room{parent, child, other}, Jobs: []*job{childJob, doneJob, otherJob}, Messages: []*message{childMsg}},
		running: map[*job]context.CancelFunc{},
	}
	cancelled := false
	a.running[childJob] = func() { cancelled = true }

	n := a.cancelSubagentsOfLocked("induk")
	if n != 1 {
		t.Fatalf("harus 1 pekerjaan anak dibatalkan, dapat %d", n)
	}
	if !cancelled {
		t.Error("konteks pekerjaan anak harus dibatalkan")
	}
	if childJob.Status != "error" || childJob.CompletedAt == "" {
		t.Errorf("pekerjaan anak harus error + CompletedAt terisi, dapat %q/%q", childJob.Status, childJob.CompletedAt)
	}
	if childJob.Steps[0].Status != "error" {
		t.Error("langkah anak yang belum selesai harus error")
	}
	if childMsg.Status != "error" || !strings.Contains(childMsg.Error, subagentCancelledNote) {
		t.Errorf("pesan anak harus error dengan catatan jujur, dapat %q/%q", childMsg.Status, childMsg.Error)
	}
	if doneJob.Status != "completed" {
		t.Error("pekerjaan anak yang sudah selesai tidak boleh diubah")
	}
	if otherJob.Status != "processing" {
		t.Error("pekerjaan ruang lain tidak boleh tersentuh")
	}
	// Panggilan kedua tidak membatalkan apa pun lagi.
	if n := a.cancelSubagentsOfLocked("induk"); n != 0 {
		t.Errorf("panggilan kedua harus 0, dapat %d", n)
	}
	// Ruang tanpa anak: 0.
	if n := a.cancelSubagentsOfLocked("lain"); n != 0 {
		t.Errorf("ruang tanpa subagent harus 0, dapat %d", n)
	}
}

func TestVerificationPhasePromptNamesFiles(t *testing.T) {
	ts := &turnState{FilesChanged: []string{"a.py", "b.go"}}
	prompt := verificationPhasePrompt(ts)
	if !strings.Contains(prompt, "a.py") || !strings.Contains(prompt, "b.go") {
		t.Errorf("prompt fase verifikasi harus menyebut file yang diubah, dapat %q", prompt)
	}
	if got := verificationPhasePrompt(nil); !strings.Contains(got, "FASE VERIFIKASI") {
		t.Error("prompt dengan state nil tetap harus berupa fase verifikasi")
	}
}
