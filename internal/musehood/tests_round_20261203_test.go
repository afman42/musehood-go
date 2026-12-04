package musehood

// Ronde tes 3 Des 2026 (perintah Arman: tambah/ubah tests backend dan
// frontend, banyak test dilakukan). File ini menutup celah nyata dari
// coverage ronde ini (total 82,7% sebelum): fungsi 0% dan rendah yang
// perilakunya belum teruji, plus regresi validasi jam jadwal longgar
// yang dicatat review 2 Des (computeNextAt menerima "12abc").

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- Unit: MCP schema & instruksi ---

func TestMCPSchemaPropsSortedAndEmpty(t *testing.T) {
	if got := mcpSchemaProps(nil); got != "" {
		t.Fatalf("schema kosong = %q, mau kosong", got)
	}
	if got := mcpSchemaProps(json.RawMessage(`bukan json`)); got != "" {
		t.Fatalf("schema rusak = %q, mau kosong", got)
	}
	if got := mcpSchemaProps(json.RawMessage(`{"type":"object"}`)); got != "" {
		t.Fatalf("tanpa properties = %q, mau kosong", got)
	}
	got := mcpSchemaProps(json.RawMessage(`{"type":"object","properties":{"zeta":{"type":"string"},"alpha":{"type":"number"}},"required":["alpha"]}`))
	if got != " Properti argumen: alpha, zeta." {
		t.Fatalf("properti tidak terurut: %q", got)
	}
}

func TestMCPInstructionLinesEmptyAndDisabled(t *testing.T) {
	f := setup(t, nil)
	if got := f.app.mcpInstructionLines(seat{Code: "M10"}, nil); got != "" {
		t.Fatalf("tanpa server = %q, mau kosong", got)
	}
	disabled := []mcpServerConfig{{Name: "mati", URL: "http://127.0.0.1:1", Disabled: true}}
	if got := f.app.mcpInstructionLines(seat{Code: "M10"}, disabled); got != "" {
		t.Fatalf("server nonaktif = %q, mau kosong", got)
	}
}

func TestMCPHTTPSessionCallAndClose(t *testing.T) {
	server := fakeMCPHTTPServer(t)
	defer server.Close()
	sess := &mcpHTTPSession{ctx: context.Background(), cfg: mcpServerConfig{Name: "fake", URL: server.URL}, nextID: 1, client: &http.Client{}}
	defer sess.close()
	if err := sess.notify("notifications/initialized"); err != nil {
		t.Fatalf("notify gagal: %v", err)
	}
	raw, err := sess.call("tools/list", map[string]any{})
	if err != nil {
		t.Fatalf("call tools/list gagal: %v", err)
	}
	if !strings.Contains(string(raw), "echo_text") {
		t.Fatalf("hasil tools/list tidak memuat echo_text: %s", raw)
	}
	if sess.sessionID != "sesi-uji" {
		t.Fatalf("session id tidak diteruskan: %q", sess.sessionID)
	}
	sess.close() // no-op: aman dipanggil dua kali
}

// --- Unit: PDF escape & cross-verify ---

func TestPDFEscapeAllBranches(t *testing.T) {
	cases := map[string]string{
		`a\b`:        `a\\b`,
		"(halo)":     `\(halo\)`,
		"a–b—c":      "a-b-c",
		"‘x’ “y”":    `'x' "y"`,
		"café":       "café", // latin-1 (é = 233) dipertahankan
		"halo 😀":     "halo ?",
		"teks biasa": "teks biasa",
		"":           "",
	}
	for in, want := range cases {
		if got := pdfEscape(in); got != want {
			t.Errorf("pdfEscape(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestCrossVerifyVerdictPrecedence(t *testing.T) {
	okRollout := &rolloutRecord{Verified: true, VerifyOK: true}
	failRollout := &rolloutRecord{Verified: true, VerifyOK: false}
	unverified := &rolloutRecord{Verified: false, VerifyOK: true}
	cases := []struct {
		text    string
		rollout *rolloutRecord
		want    string
	}{
		{"PUTUSAN: OK", failRollout, "ok"},     // teks menang atas rollout
		{"putusan:gagal", okRollout, "fail"},   // tanpa spasi + huruf kecil
		{"tanpa putusan", okRollout, "ok"},     // fallback rollout
		{"tanpa putusan", failRollout, "fail"}, // fallback rollout gagal
		{"tanpa putusan", unverified, "unclear"},
		{"tanpa putusan", nil, "unclear"},
		{"", nil, "unclear"},
	}
	for _, c := range cases {
		if got := crossVerifyVerdict(c.text, c.rollout); got != c.want {
			t.Errorf("crossVerifyVerdict(%q) = %q, mau %q", c.text, got, c.want)
		}
	}
	labels := map[string]string{
		"ok": "OK (terbukti jalan)", "fail": "GAGAL (tidak terbukti)",
		"unavailable": "tidak tersedia", "error": "gagal dijalankan", "unclear": "tidak jelas", "asing": "tidak jelas",
	}
	for verdict, want := range labels {
		if got := crossVerifyVerdictLabel(verdict); got != want {
			t.Errorf("label %q = %q, mau %q", verdict, got, want)
		}
	}
}

// --- Unit/Integration: kursi subagent & ringkasan harian ---

func TestSubagentSeatForRoomLockedPriority(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	withSeats := &room{ID: "r1", SeatCodes: []string{"M02", "M01"}}
	if got := f.app.subagentSeatForRoomLocked(withSeats, "M10"); got != "M02" {
		t.Fatalf("kursi ruang harus menang: %q", got)
	}
	noSeats := &room{ID: "r2"}
	f.app.data.Jobs = append(f.app.data.Jobs,
		&job{ID: "j1", RoomID: "r2", Steps: []step{{Seat: "M05"}}},
		&job{ID: "j2", RoomID: "lain", Steps: []step{{Seat: "M03"}}},
		&job{ID: "j3", RoomID: "r2", Steps: []step{{Seat: "M04"}}},
	)
	if got := f.app.subagentSeatForRoomLocked(noSeats, "M10"); got != "M04" {
		t.Fatalf("pekerjaan terakhir ruang harus menang: %q", got)
	}
	if got := f.app.subagentSeatForRoomLocked(&room{ID: "r3"}, "M10"); got != "M10" {
		t.Fatalf("fallback pemanggil: %q", got)
	}
}

func TestCheckDailySummaryLockedNoopWhenClosedOrOff(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.LastDailySummary = ""
	f.app.checkDailySummaryLocked() // ringkasan mati secara bawaan
	if f.app.data.LastDailySummary != "" {
		t.Fatal("ringkasan mati tidak boleh menandai tanggal")
	}
	f.app.closed = true
	f.app.checkDailySummaryLocked()
	if f.app.data.LastDailySummary != "" {
		t.Fatal("app tertutup tidak boleh menandai tanggal")
	}
	f.app.closed = false
	f.app.mu.Unlock()
}

// --- Contract/API: validasi jam jadwal ketat (regresi review 2 Des) ---

func TestComputeNextAtRejectsLooseTimeOfDay(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, bad := range []string{"12abc", "7x", "12:30x", ":30", "12:", "24:00", "12:60", "12:30:45", "abc", "1a:2b"} {
		if _, err := computeNextAt(scheduledMessage{Recur: "daily", TimeOfDay: bad}, from); err == nil {
			t.Errorf("TimeOfDay %q diterima, harus ditolak", bad)
		}
		if _, err := computeNextAt(scheduledMessage{Recur: "weekly", TimeOfDay: bad, Weekday: 1}, from); err == nil {
			t.Errorf("weekly TimeOfDay %q diterima, harus ditolak", bad)
		}
	}
	// Jalur API ikut menolak (validasi yang sama lewat validateScheduledLocked).
	f := setup(t, nil)
	f.api("POST", "/api/scheduled", object{"text": "jam longgar", "recur": "daily", "timeOfDay": "12abc"}, 400)
	// Nilai sah tetap jalan: 07:30 besok bila sudah lewat hari ini.
	next, err := computeNextAt(scheduledMessage{Recur: "daily", TimeOfDay: "07:30"}, from)
	if err != nil || next.Day() != 2 || next.Hour() != 7 || next.Minute() != 30 {
		t.Fatalf("daily sah salah: %v %v", next, err)
	}
	next, err = computeNextAt(scheduledMessage{Recur: "daily", TimeOfDay: "07:30", TzOffsetMinutes: 420}, from)
	if err != nil {
		t.Fatal(err)
	}
	if got := next.In(time.FixedZone("", 7*60*60)); got.Hour() != 7 || got.Minute() != 30 {
		t.Fatalf("daily zona +7 salah: %v", got)
	}
}

// --- Security: npm audit dengan npm palsu ---

func TestRunNpmAuditFakeNpmReportsCounts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	fake := "#!/bin/sh\necho '{\"metadata\":{\"vulnerabilities\":{\"info\":1,\"low\":2,\"moderate\":3,\"high\":4,\"critical\":5,\"total\":15}}}'\n"
	if err := os.WriteFile(filepath.Join(binDir, "npm"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	got := runNpmAudit(context.Background(), dir)
	if !strings.Contains(got, "15 kerentanan") || !strings.Contains(got, "critical 5") {
		t.Fatalf("npm audit palsu salah: %q", got)
	}
	// Keluaran bukan JSON dilaporkan jujur, bukan dikarang nol.
	fakeBad := "#!/bin/sh\necho 'registry tidak terjangkau'\n"
	if err := os.WriteFile(filepath.Join(binDir, "npm"), []byte(fakeBad), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := runNpmAudit(context.Background(), dir); !strings.Contains(got, "npm audit gagal") {
		t.Fatalf("npm audit rusak harus jujur: %q", got)
	}
}

// --- Database/Contract: backup mengosongkan semua rahasia ---

func TestBackupJSONLockedRedactsEverySecret(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Settings.GitHubToken = "gh-token-uji"
	f.app.data.Settings.TelegramBotToken = "tg-token-uji"
	f.app.data.Settings.APIToken = "api-token-uji"
	f.app.data.WorkerToken = "worker-token-uji"
	f.app.data.Settings.MCPServers = []mcpServerConfig{{
		Name: "uji", Command: "x",
		Env:     map[string]string{"KUNCI": "nilai-rahasia-env"},
		Headers: map[string]string{"Authorization": "Bearer rahasia-header"},
	}}
	if len(f.app.data.Providers) == 0 {
		f.app.data.Providers = []gatewayProvider{{ID: "p1", APIKey: "provider-key-uji"}}
	} else {
		f.app.data.Providers[0].APIKey = "provider-key-uji"
	}
	raw, err := f.app.backupJSONLocked()
	f.app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, secretValue := range []string{"gh-token-uji", "tg-token-uji", "api-token-uji", "worker-token-uji", "nilai-rahasia-env", "rahasia-header", "provider-key-uji", secret} {
		if strings.Contains(text, secretValue) {
			t.Fatalf("rahasia %q bocor di cadangan", secretValue)
		}
	}
	// Nama kunci env/header tetap ada (hanya nilainya dikosongkan).
	if !strings.Contains(text, `"KUNCI"`) || !strings.Contains(text, `"Authorization"`) {
		t.Fatal("nama kunci MCP hilang dari cadangan")
	}
	// Data hidup tidak ikut terkosongkan (salinan, bukan mutasi).
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if f.app.data.Settings.GitHubToken != "gh-token-uji" {
		t.Fatal("backupJSONLocked memutasi data hidup")
	}
}

// --- Integration: telegramSend polos lewat mock ---

func TestTelegramSendPlainViaMock(t *testing.T) {
	mock := &telegramMock{}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	defer server.Close()
	previous := telegramBase()
	telegramBaseURL.Store(server.URL)
	defer func() { telegramBaseURL.Store(previous) }()

	f := setup(t, nil)
	f.app.telegramSend("123456789:AAEabcdefghijklmnopqrstuvwxyz123", "424242", "pesan polos uji")
	sent := mock.waitCount(t, 1)
	if sent[0]["chat_id"] != "424242" || !strings.Contains(sent[0]["text"], "pesan polos uji") {
		t.Fatalf("kiriman polos salah: %v", sent[0])
	}
	if mode := sent[0]["parse_mode"]; mode == "MarkdownV2" {
		t.Fatalf("telegramSend harus polos, parse_mode=%q", mode)
	}
}

// --- Performance: benchmark fungsi murni yang baru teruji ---

func BenchmarkPDFEscape(b *testing.B) {
	s := strings.Repeat("Halo (dunia) \\ café — “kutip” 😀 ", 20)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = pdfEscape(s)
	}
}

func BenchmarkMCPSchemaProps(b *testing.B) {
	schema := json.RawMessage(`{"type":"object","properties":{"zeta":{"type":"string"},"alpha":{"type":"number"},"path":{"type":"string"}},"required":["alpha"]}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = mcpSchemaProps(schema)
	}
}

func BenchmarkCrossVerifyVerdict(b *testing.B) {
	rollout := &rolloutRecord{Verified: true, VerifyOK: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = crossVerifyVerdict("selesai\nPUTUSAN: OK", rollout)
	}
}
