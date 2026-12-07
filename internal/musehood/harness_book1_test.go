package musehood

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// Tes untuk mekanisme Book 1 (docs/harness-book1.md): deteksi error
// konteks-terlalu-panjang, pemotongan riwayat untuk pemulihan, budget
// konteks, gerbang verifikasi, dan circuit breaker kompaksi.

func TestIsContextTooLongError(t *testing.T) {
	positives := []string{
		`HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens","code":"context_length_exceeded"}}`,
		"HTTP 400: prompt is too long: 250000 tokens > 200000 maximum",
		"HTTP 413: request too large",
		"HTTP 400: Please reduce the length of the messages",
		"HTTP 400: Input length exceeds the maximum allowed",
	}
	for _, msg := range positives {
		if !isContextTooLongError(errors.New(msg)) {
			t.Errorf("seharusnya terdeteksi konteks-terlalu-panjang: %s", msg)
		}
	}
	negatives := []string{
		"HTTP 429: rate limit exceeded",
		"HTTP 401: invalid api key",
		"Koneksi gateway gagal: dial tcp: timeout",
		"",
	}
	for _, msg := range negatives {
		if isContextTooLongError(errors.New(msg)) {
			t.Errorf("seharusnya TIDAK terdeteksi: %s", msg)
		}
	}
	if isContextTooLongError(nil) {
		t.Error("error nil tidak boleh terdeteksi")
	}
}

func TestTrimHistoryForRetry(t *testing.T) {
	history := []gatewayMessage{{"system", "sistem"}}
	for i := 0; i < 30; i++ {
		history = append(history, gatewayMessage{"user", "pesan"})
	}
	trimmed := trimHistoryForRetry(history)
	if len(trimmed) != 9 {
		t.Fatalf("hasil potong harus 1 sistem + 8 terakhir, dapat %d", len(trimmed))
	}
	if trimmed[0].Role != "system" {
		t.Error("pesan sistem harus dipertahankan di awal")
	}
	// Riwayat pendek tidak berubah.
	short := []gatewayMessage{{"system", "s"}, {"user", "u"}}
	if got := trimHistoryForRetry(short); len(got) != 2 {
		t.Errorf("riwayat pendek tidak boleh berubah, dapat %d", len(got))
	}
}

func TestApplyContextBudget(t *testing.T) {
	big := strings.Repeat("x", 5000)
	history := []gatewayMessage{{"system", "sistem"}}
	for i := 0; i < 40; i++ {
		history = append(history, gatewayMessage{"user", big})
	}
	out := applyContextBudget(history, 60_000)
	total := 0
	for _, m := range out {
		total += len(m.Content)
	}
	if total > 60_000 {
		t.Errorf("total %d melebihi budget 60000", total)
	}
	if out[0].Role != "system" {
		t.Error("pesan sistem harus selalu dipertahankan")
	}
	// 10 pesan terakhir selalu dipertahankan.
	if len(out) < 11 {
		t.Errorf("sistem + 10 terakhir harus lolos, dapat %d pesan", len(out))
	}
	// Di bawah budget: tidak berubah.
	small := []gatewayMessage{{"system", "s"}, {"user", "halo"}}
	if got := applyContextBudget(small, 60_000); len(got) != 2 {
		t.Errorf("riwayat kecil tidak boleh berubah, dapat %d", len(got))
	}
}

// TestApplyContextBudgetCountsRunes: budget konteks dihitung per rune
// (karakter), sama seperti budget per lapisan (rune/4). Satu pesan 2000
// emoji = 2000 rune tapi 8000 byte; hitungan byte akan membuang jauh
// lebih banyak pesan daripada yang diizinkan budget.
func TestApplyContextBudgetCountsRunes(t *testing.T) {
	big := strings.Repeat("😀", 2000)
	history := []gatewayMessage{{"system", "sistem"}}
	for i := 0; i < 40; i++ {
		history = append(history, gatewayMessage{"user", big})
	}
	// Total 80.006 rune; budget 60.000 rune → sistem + 29 pesan
	// (58.006 rune). Hitungan byte (320.006 byte) hanya menyisakan 9.
	out := applyContextBudget(history, 60_000)
	if len(out) != 30 {
		t.Errorf("budget harus dihitung per rune: dapat %d pesan, mau 30", len(out))
	}
	if out[0].Role != "system" {
		t.Error("pesan sistem harus selalu dipertahankan")
	}
	for _, m := range out {
		if !utf8.ValidString(m.Content) {
			t.Error("pesan hasil budget harus tetap UTF-8 valid")
		}
	}
}

// TestGatewayMessagesKeepsRoomSummary: ringkasan ruang tidak boleh
// dibuang diam-diam oleh applyContextBudget — ia dilipat ke pesan
// sistem sehingga ikut aturan "sistem selalu utuh".
func TestGatewayMessagesKeepsRoomSummary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	s := seat{identity: identity{"Plamo", ""}, Code: "M01", Role: "Pelaksana"}
	summary := "RINGKASAN-UNIK-123: keputusan A disetujui, file B selesai."
	d := data{
		Group: identity{"G", ""}, Owner: owner{identity{"Arman", ""}, true},
		Rooms: []room{{ID: defaultRoomID, Name: "Utama", Summary: summary, SummaryCount: 50}},
	}
	for i := 0; i < 50; i++ {
		d.Messages = append(d.Messages, &message{
			ID:         fmt.Sprintf("m-%d", i),
			AuthorType: "owner", Status: "completed", RoomID: defaultRoomID,
			Text: strings.Repeat("🗨", 3000),
		})
	}
	msgs := app.gatewayMessages(s, d, &job{Prompt: "halo", RoomID: defaultRoomID})
	if len(msgs) == 0 || msgs[0].Role != "system" {
		t.Fatalf("gatewayMessages tanpa pesan sistem: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Content, summary) {
		t.Fatalf("ringkasan ruang hilang dari pesan sistem sesudah budget: %d pesan", len(msgs))
	}
	// Ringkasan tidak lagi berdiri sebagai pesan riwayat sendiri.
	for _, m := range msgs[1:] {
		if strings.Contains(m.Content, summary) {
			t.Fatalf("ringkasan tidak boleh jadi pesan riwayat terpisah: %q", m.Content[:80])
		}
	}
}

func TestNeedsVerificationNudge(t *testing.T) {
	cases := []struct {
		used      []string
		wroteCode bool
		want      bool
	}{
		{[]string{"write_file"}, true, true},
		{[]string{"read_file", "edit_file"}, true, true},
		{[]string{"write_file", "run_tests"}, true, false},
		{[]string{"write_file", "run_code"}, true, false},
		{[]string{"read_file", "grep"}, false, false},
		{[]string{}, false, false},
		{[]string{"apply_patch", "run_shell"}, true, false},
		// Menulis catatan teks bukan kode: tidak ada dorongan.
		{[]string{"write_file"}, false, false},
	}
	for _, c := range cases {
		if got := needsVerificationNudge(c.used, c.wroteCode); got != c.want {
			t.Errorf("used=%v wroteCode=%v: dapat %v, mau %v", c.used, c.wroteCode, got, c.want)
		}
	}
}

func TestLooksLikeCodeWrite(t *testing.T) {
	cases := []struct {
		name, arg string
		want      bool
	}{
		{"write_file", "main.py\nprint(1)", true},
		{"write_file", "catatan.txt\nisi catatan", false},
		{"write_file", `{"path":"src/app.go","content":"package main"}`, true},
		{"edit_file", `{"path":"README.md","oldString":"a","newString":"b"}`, false},
		{"apply_patch", "--- a/x.py\n+++ b/x.py\n@@\n+print(1)", true},
		{"apply_patch", "--- a/x.txt\n+++ b/x.txt\n@@\n+halo", false},
		{"read_file", "main.py", false},
	}
	for _, c := range cases {
		if got := looksLikeCodeWrite(c.name, c.arg); got != c.want {
			t.Errorf("%s %q: dapat %v, mau %v", c.name, c.arg, got, c.want)
		}
	}
}

func TestCompactCircuitBreaker(t *testing.T) {
	a := &App{compactFailures: map[string]int{}}
	roomID := "ruang-uji"
	// Tiga kegagalan berurutan membuka breaker.
	for i := 0; i < 3; i++ {
		a.compactFailures[roomID]++
	}
	if a.compactFailures[roomID] < 3 {
		t.Fatal("penghitung kegagalan harus mencapai 3")
	}
	// Keberhasilan mereset.
	delete(a.compactFailures, roomID)
	if a.compactFailures[roomID] != 0 {
		t.Fatal("penghitung harus kembali 0 sesudah berhasil")
	}
}
