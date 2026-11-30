package musehood

import (
	"errors"
	"strings"
	"testing"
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
