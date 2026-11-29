package musehood

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- Pendalaman tes 8 kategori (30 Nov 2026): Unit ---

// TestParseOllamaText: parser protokol Ollama (sebelumnya 0% coverage) —
// NDJSON digabung, JSON tunggal, baris non-JSON diteruskan apa adanya,
// error provider diteruskan sebagai error, dan hasil tanpa teks sama
// sekali adalah error (kontrak finishParsed agar fallback bekerja).
func TestParseOllamaText(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    string
		wantErr bool
	}{
		{"ndjson digabung", "{\"message\":{\"content\":\"Halo \"}}\n{\"message\":{\"content\":\"dunia\"}}\n", "Halo dunia", false},
		{"json tunggal", "{\"message\":{\"content\":\"satu\"}}", "satu", false},
		{"baris non-json diteruskan", "teks polos", "teks polos", false},
		{"campuran", "awalan\n{\"message\":{\"content\":\"tengah\"}}\n", "awalantengah", false},
		{"kosong", "", "", true},
		{"error provider", "{\"error\":\"model tidak ditemukan\"}", "", true},
		{"tanpa message", "{\"done\":true}", "", true},
		{"content bukan string", "{\"message\":{\"content\":42}}", "", true},
	}
	for _, c := range cases {
		got, err := parseOllamaText(c.body)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: mau error, dapat %q", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: error tak terduga: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: = %q, mau %q", c.name, got, c.want)
		}
	}
}

// TestNpmScript: deteksi script npm dari package.json mentah
// (sebelumnya 0% coverage).
func TestNpmScript(t *testing.T) {
	dir := t.TempDir()
	if npmScript(dir, "build") {
		t.Fatal("tanpa package.json harus false")
	}
	pkg := `{"name":"x","scripts":{"build":"tsc","test":"vitest"}}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	if !npmScript(dir, "build") {
		t.Fatal("script build harus terdeteksi")
	}
	if !npmScript(dir, "test") {
		t.Fatal("script test harus terdeteksi")
	}
	if npmScript(dir, "deploy") {
		t.Fatal("script yang tidak ada harus false")
	}
}

// TestStopSessionsUnknownKey: menghentikan sesi eval/debug yang tidak
// ada mengembalikan false tanpa panic (sebelumnya 0% coverage).
func TestStopSessionsUnknownKey(t *testing.T) {
	if stopEvalSession("kunci-tidak-ada-9") {
		t.Fatal("stopEvalSession kunci gaib harus false")
	}
	if stopDebugSession("kunci-tidak-ada-9") {
		t.Fatal("stopDebugSession kunci gaib harus false")
	}
	if stopEvalSession("") || stopDebugSession("") {
		t.Fatal("kunci kosong harus false")
	}
}

// TestRunNpmAuditNoLockfile: tanpa lockfile npm audit dilewati dengan
// pesan jujur, bukan error (sebelumnya 0% coverage).
func TestRunNpmAuditNoLockfile(t *testing.T) {
	out := runNpmAudit(t.Context(), t.TempDir())
	if !strings.Contains(out, "dilewati") || !strings.Contains(out, "lockfile") {
		t.Fatalf("pesan npm audit tanpa lockfile = %q", out)
	}
}

// FuzzParseToolBlock: parser blok tool menerima teks model yang tidak
// tepercaya — tidak boleh panic untuk input apa pun, dan nama tool
// hasil parse tidak boleh kosong/mengandung spasi atau kurung sudut.
func FuzzParseToolBlock(f *testing.F) {
	seeds := []string{
		"<<TOOL:write_file>>{\"filePath\":\"a.txt\",\"content\":\"x\"}<</TOOL>>",
		"<<TOOL:read_file>>a.txt",
		"prosa biasa tanpa blok",
		"<<TOOL:>>",
		"<<TOOL:nama tool>>arg<</TOOL>>",
		"<<TOOL:eval>>{\"code\":\"print(1)\"}",
		"",
		"<<TOOL:bash>>{\"command\":\"ls\",}",
		strings.Repeat("<<TOOL:x>>", 50),
		"<<TOOL:write_file>>{\"content\":\"<<TOOL:palsu>>\"}<</TOOL>>",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		name, _, found := parseToolBlock(text)
		if !found {
			return
		}
		if name == "" {
			t.Fatalf("found=true tapi nama kosong untuk %q", text)
		}
		if strings.ContainsAny(name, " \t\r\n<>") {
			t.Fatalf("nama tool mengandung karakter terlarang %q dari %q", name, text)
		}
	})
}

// FuzzRepairLooseJSON: perbaikan JSON longgar tidak boleh panic dan
// tidak boleh mengubah JSON yang sudah valid (perbaikan hanya menyentuh
// pola longgar di luar literal string).
func FuzzRepairLooseJSON(f *testing.F) {
	seeds := []string{
		`{"a":1}`,
		`{a: True, b: "True,}",}`,
		`{"content":"kode True dan ,} di dalam string"}`,
		`{'kunci': None}`,
		`{"nested":{"x":[1,2,3,]}}`,
		``,
		`bukan json sama sekali`,
		`{"a":"belum tertutup`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := repairLooseJSON(s)
		if json.Valid([]byte(s)) && out != s {
			t.Fatalf("JSON valid berubah: %q -> %q", s, out)
		}
	})
}
