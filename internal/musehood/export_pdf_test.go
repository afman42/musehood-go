package musehood

import (
	"bytes"
	"strings"
	"testing"
)

// Ekspor PDF langsung dari server + ekspor per topik (filter pencarian).

func TestExportPDF(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/message", object{"text": "@Opus halo pdf dunia"}, 202)
	f.finish(2)
	status, raw, headers := f.raw("GET", "/api/export?format=pdf", nil, "")
	if status != 200 {
		t.Fatalf("export pdf = %d: %s", status, raw)
	}
	if ct := headers.Get("Content-Type"); !strings.HasPrefix(ct, "application/pdf") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		t.Fatalf("bukan PDF: %q", raw[:min(20, len(raw))])
	}
	if !bytes.Contains(raw, []byte("%%EOF")) {
		t.Fatal("PDF tanpa penanda EOF")
	}
	if !bytes.Contains(raw, []byte("halo pdf dunia")) {
		t.Fatal("teks pesan tidak ada di PDF")
	}
	if !bytes.Contains(raw, []byte("/Type /Page")) {
		t.Fatal("PDF tanpa halaman")
	}
}

func TestExportPerTopic(t *testing.T) {
	f := setup(t, nil)
	f.api("POST", "/api/message", object{"text": "@Opus topik kucing oren"}, 202)
	f.finish(2)
	f.api("POST", "/api/message", object{"text": "@Opus topik anjing coklat"}, 202)
	f.finish(4)

	// Ekspor per topik: hanya pesan yang cocok kata kunci.
	status, raw, _ := f.raw("GET", "/api/export?format=md&q=kucing", nil, "")
	if status != 200 {
		t.Fatalf("export topik = %d: %s", status, raw)
	}
	if !strings.Contains(string(raw), "kucing oren") {
		t.Fatalf("hasil topik tidak memuat kucing: %s", raw)
	}
	if strings.Contains(string(raw), "anjing coklat") {
		t.Fatalf("hasil topik bocor memuat anjing: %s", raw)
	}

	// Filter pengirim: hanya pesan pemilik.
	status, raw, _ = f.raw("GET", "/api/export?format=json&seat=owner", nil, "")
	if status != 200 {
		t.Fatalf("export seat=owner = %d: %s", status, raw)
	}
	if strings.Contains(string(raw), `"authorType": "seat"`) {
		t.Fatalf("export seat=owner memuat pesan kursi: %s", raw)
	}
	if !strings.Contains(string(raw), "topik kucing oren") {
		t.Fatalf("export seat=owner kehilangan pesan pemilik: %s", raw)
	}
}

// TestWrapPDFTextLongWord: kata tunggal tanpa spasi yang lebih
// panjang dari lebar baris (URL/token) harus dipecah, bukan meluber.
func TestWrapPDFTextLongWord(t *testing.T) {
	long := strings.Repeat("a", 300)
	lines := wrapPDFText("awal "+long+" akhir", 10)
	size := 10.0
	maxChars := int((pdfPageW - 2*pdfMargin) / (0.5 * size))
	joined := strings.Join(lines, "")
	for _, line := range lines {
		if len([]rune(line)) > maxChars {
			t.Fatalf("baris meluber: %d rune > %d: %.40q", len([]rune(line)), maxChars, line)
		}
	}
	if !strings.Contains(joined, long[:50]) || !strings.Contains(joined, "akhir") {
		t.Fatalf("isi hilang sesudah pemecahan: %q", joined[:80])
	}
}
