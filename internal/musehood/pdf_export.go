package musehood

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// parseStamp membaca cap waktu pesan; nol bila tidak terbaca.
func parseStamp(created string) time.Time {
	stamp, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return time.Time{}
	}
	return stamp
}

// Penulis PDF minimal murni Go (tanpa dependensi baru): halaman A4,
// font bawaan Helvetica/Helvetica-Bold (Type1, tidak perlu ditanam),
// aliran isi tanpa kompresi agar hasil mudah diperiksa. Teks di luar
// WinAnsi diganti "?" — cukup untuk riwayat chat teks biasa.

const (
	pdfPageW   = 595.0
	pdfPageH   = 842.0
	pdfMargin  = 48.0
	pdfTopY    = pdfPageH - pdfMargin
	pdfBottomY = pdfMargin
)

type exportPDFLine struct {
	text string
	size float64
	bold bool
	gap  float64 // jarak sesudah baris (pt)
}

// pdfText mengubah teks menjadi string aman WinAnsi untuk PDF:
// karakter di luar Latin-1 dan kontrol diganti "?", dan \ ( ) di-escape.
func pdfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '—', '–':
			b.WriteByte('-')
			continue
		case '“', '”':
			b.WriteByte('"')
			continue
		case '‘', '’':
			b.WriteByte('\'')
			continue
		case '…':
			b.WriteString("...")
			continue
		}
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r > 0xFF:
			b.WriteByte('?')
		case r == '\\' || r == '(' || r == ')':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// wrapPDFText memotong teks menjadi baris-baris selebar kira-kira
// maxChars karakter (lebar rata-rata Helvetica ±0,5 × ukuran font).
func wrapPDFText(s string, size float64) []string {
	maxChars := int((pdfPageW - 2*pdfMargin) / (0.5 * size))
	if maxChars < 10 {
		maxChars = 10
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		line := ""
		appendWord := func(w string) {
			// Kata tunggal yang lebih panjang dari lebar baris
			// (URL/token tanpa spasi) dipecah paksa per maxChars
			// agar tidak meluber keluar halaman.
			for len([]rune(w)) > maxChars {
				runes := []rune(w)
				chunk := string(runes[:maxChars])
				if line != "" {
					lines = append(lines, line)
					line = ""
				}
				lines = append(lines, chunk)
				w = string(runes[maxChars:])
			}
			if line == "" {
				line = w
			} else if len([]rune(line))+1+len([]rune(w)) > maxChars {
				lines = append(lines, line)
				line = w
			} else {
				line += " " + w
			}
		}
		for _, w := range words {
			appendWord(w)
		}
		lines = append(lines, line)
	}
	return lines
}

// renderPDF menyusun dokumen PDF dari baris-baris teks dengan
// pemotongan halaman otomatis.
func renderPDF(lines []exportPDFLine) []byte {
	// Bagi baris ke halaman.
	type page struct{ content bytes.Buffer }
	var pages []*page
	cur := &page{}
	y := pdfTopY
	newPage := func() {
		pages = append(pages, cur)
		cur = &page{}
		y = pdfTopY
	}
	for _, ln := range lines {
		leading := ln.size * 1.35
		if y-leading < pdfBottomY {
			newPage()
		}
		font := "F1"
		if ln.bold {
			font = "F2"
		}
		fmt.Fprintf(&cur.content, "BT /%s %.1f Tf %.1f %.1f Td (%s) Tj ET\n", font, ln.size, pdfMargin, y-leading, pdfText(ln.text))
		y -= leading + ln.gap
	}
	pages = append(pages, cur)

	// Objek: 1 katalog, 2 halaman, 3 font reguler, 4 font tebal,
	// lalu pasangan (halaman, isi) per halaman.
	var buf bytes.Buffer
	offsets := []int{0}
	writeObj := func(body string) int {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offsets)-1, body)
		return len(offsets) - 1
	}
	buf.WriteString("%PDF-1.4\n")
	pageObjNums := []int{}
	contentObjNums := []int{}
	// Placeholder katalog + pages diisi sesudah nomor halaman diketahui:
	// tulis font dulu (nomor 3,4), halaman mulai 5.
	offsets = append(offsets, 0, 0) // 1, 2 diisi belakangan
	writeObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	writeObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	for _, pg := range pages {
		stream := pg.content.String()
		contentNum := writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
		contentObjNums = append(contentObjNums, contentNum)
	}
	for i := range pages {
		pageNum := writeObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", pdfPageW, pdfPageH, contentObjNums[i]))
		pageObjNums = append(pageObjNums, pageNum)
	}
	// Sekarang tulis katalog (1) dan pages (2) di akhir; offset dicatat
	// apa adanya, xref menunjuk ke posisi nyata.
	kids := make([]string, len(pageObjNums))
	for i, n := range pageObjNums {
		kids[i] = fmt.Sprintf("%d 0 R", n)
	}
	offsets[1] = buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	offsets[2] = buf.Len()
	fmt.Fprintf(&buf, "2 0 obj\n<< /Type /Pages /Kids [%s] /Count %d >>\nendobj\n", strings.Join(kids, " "), len(pageObjNums))

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, off := range offsets[1:] {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xrefPos)
	return buf.Bytes()
}

// exportPDFLines menyusun baris PDF dari pesan ter-redaksi (bentuk
// []any hasil marshal state, sama seperti jalur HTML/Markdown).
func exportPDFLines(groupName, roomName, ownerName string, messages []any, authorName func(map[string]any) string) []exportPDFLine {
	lines := []exportPDFLine{
		{text: "Riwayat " + groupName + " — Ruang " + roomName, size: 16, bold: true, gap: 6},
		{text: "Pemilik: " + ownerName, size: 10, gap: 10},
	}
	currentDay := ""
	for _, raw := range messages {
		m, _ := raw.(map[string]any)
		created, _ := m["createdAt"].(string)
		stamp := parseStamp(created)
		if day := stamp.Format("2006-01-02"); day != currentDay {
			currentDay = day
			lines = append(lines, exportPDFLine{text: day, size: 12, bold: true, gap: 4})
		}
		meta := authorName(m) + " — " + stamp.Format("15:04")
		if label, ok := m["label"].(string); ok && label != "" {
			meta += " [" + label + "]"
		}
		lines = append(lines, exportPDFLine{text: meta, size: 9, bold: true, gap: 2})
		if image, ok := m["imageUrl"].(string); ok && image != "" {
			lines = append(lines, exportPDFLine{text: "[gambar: " + image + "]", size: 10, gap: 2})
		}
		if text, ok := m["text"].(string); ok && text != "" {
			for _, l := range wrapPDFText(text, 10) {
				lines = append(lines, exportPDFLine{text: l, size: 10})
			}
		}
		if errorText, ok := m["error"].(string); ok && errorText != "" {
			for _, l := range wrapPDFText("Error: "+errorText, 10) {
				lines = append(lines, exportPDFLine{text: l, size: 10})
			}
		}
		lines = append(lines, exportPDFLine{text: "", size: 6, gap: 4})
	}
	return lines
}
