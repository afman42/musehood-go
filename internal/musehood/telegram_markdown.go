package musehood

import (
	"regexp"
	"strings"

	tgbot "github.com/go-telegram/bot"
)

// Konversi Markdown biasa (yang ditulis model) ke MarkdownV2 Telegram.
//
// Telegram tidak punya judul, daftar, atau tabel, jadi:
//   - judul (# .. ######)      -> baris tebal
//   - daftar - / * / +         -> baris berawalan •
//   - daftar nomor 1.          -> nomor polos (titik di-escape)
//   - **tebal** / __tebal__    -> *tebal*
//   - *miring* / _miring_      -> _miring_
//   - ~~coret~~                -> ~coret~
//   - `kode` dan blok ```      -> apa adanya (di dalam kode hanya
//     backtick dan backslash yang di-escape, sesuai aturan Telegram)
//   - [teks](url)              -> tautan MarkdownV2
//   - > kutipan                -> kutipan MarkdownV2
//
// Teks di luar entitas di-escape dengan helper library
// (tgbot.EscapeMarkdown). Penanda yang tidak berpasangan diperlakukan
// sebagai teks biasa. Bila hasil konversi tetap ditolak Telegram,
// telegramSendFormatted mengirim ulang sebagai teks polos.

var (
	mdHeadingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	mdBulletRe   = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	mdNumberedRe = regexp.MustCompile(`^(\s*)(\d+)[.)]\s+(.*)$`)
	mdQuoteRe    = regexp.MustCompile(`^>\s?(.*)$`)
)

// markdownToTelegramV2 mengonversi satu balasan kursi utuh.
func markdownToTelegramV2(text string) string {
	lines := strings.Split(text, "\n")
	var out []string
	inFence := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inFence {
				out = append(out, "```")
				inFence = false
			} else {
				// Bahasa sesudah ``` dipertahankan (huruf/angka saja).
				lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				if !isCodeLang(lang) {
					lang = ""
				}
				out = append(out, "```"+lang)
				inFence = true
			}
			continue
		}
		if inFence {
			out = append(out, escapeCodeText(line))
			continue
		}
		// Tabel Markdown: Telegram tidak mendukung tabel di parse_mode
		// mana pun, jadi render sebagai blok kode monospace (kolom
		// diratakan spasi) atau daftar per baris bila terlalu lebar.
		if header, rows, consumed, ok := parseTable(lines[i:]); ok {
			out = append(out, renderTable(header, rows)...)
			i += consumed - 1
			continue
		}
		if m := mdHeadingRe.FindStringSubmatch(line); m != nil {
			out = append(out, "*"+inlineMarkdownV2(m[2])+"*")
			continue
		}
		if m := mdBulletRe.FindStringSubmatch(line); m != nil {
			out = append(out, m[1]+"• "+inlineMarkdownV2(m[2]))
			continue
		}
		if m := mdNumberedRe.FindStringSubmatch(line); m != nil {
			out = append(out, m[1]+m[2]+"\\. "+inlineMarkdownV2(m[3]))
			continue
		}
		if m := mdQuoteRe.FindStringSubmatch(line); m != nil {
			out = append(out, ">"+inlineMarkdownV2(m[1]))
			continue
		}
		out = append(out, inlineMarkdownV2(line))
	}
	if inFence {
		out = append(out, "```")
	}
	return strings.Join(out, "\n")
}

func isCodeLang(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '#' || r == '-') {
			return false
		}
	}
	return true
}

// escapeCodeText meng-escape isi kode sebaris/blok: Telegram hanya
// mewajibkan escape backtick dan backslash di dalam entitas kode.
func escapeCodeText(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "`", "\\`")
	return s
}

// inlineMarkdownV2 memproses format sebaris dalam satu baris teks.
func inlineMarkdownV2(s string) string {
	var b strings.Builder
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		// Kode sebaris: `...`
		if runes[i] == '`' {
			if j := indexRune(runes, i+1, '`'); j > i+1 {
				b.WriteString("`" + escapeCodeText(string(runes[i+1:j])) + "`")
				i = j + 1
				continue
			}
		}
		// Tautan: [teks](url)
		if runes[i] == '[' {
			if text, url, n, ok := parseLink(runes[i:]); ok {
				b.WriteString("[" + inlineMarkdownV2(text) + "](" + escapeLinkURL(url) + ")")
				i += n
				continue
			}
		}
		// Tebal: **...** atau __...__
		if i+1 < len(runes) && ((runes[i] == '*' && runes[i+1] == '*') || (runes[i] == '_' && runes[i+1] == '_')) {
			marker := runes[i]
			if j := indexPair(runes, i+2, marker); j > i+2 {
				b.WriteString("*" + inlineMarkdownV2(string(runes[i+2:j])) + "*")
				i = j + 2
				continue
			}
		}
		// Coret: ~~...~~
		if i+1 < len(runes) && runes[i] == '~' && runes[i+1] == '~' {
			if j := indexPair(runes, i+2, '~'); j > i+2 {
				b.WriteString("~" + inlineMarkdownV2(string(runes[i+2:j])) + "~")
				i = j + 2
				continue
			}
		}
		// Spoiler: ||...|| (sama di MarkdownV2)
		if i+1 < len(runes) && runes[i] == '|' && runes[i+1] == '|' {
			if j := indexPair(runes, i+2, '|'); j > i+2 {
				b.WriteString("||" + inlineMarkdownV2(string(runes[i+2:j])) + "||")
				i = j + 2
				continue
			}
		}
		// Miring: *...* (bukan **, sudah ditangani di atas)
		if runes[i] == '*' {
			if j := indexRune(runes, i+1, '*'); j > i+1 {
				b.WriteString("_" + inlineMarkdownV2(string(runes[i+1:j])) + "_")
				i = j + 1
				continue
			}
		}
		// Miring: _..._ hanya di batas kata (snake_case tetap polos)
		if runes[i] == '_' && (i == 0 || !isWordRune(runes[i-1])) {
			if j := indexRune(runes, i+1, '_'); j > i+1 && (j+1 >= len(runes) || !isWordRune(runes[j+1])) {
				b.WriteString("_" + inlineMarkdownV2(string(runes[i+1:j])) + "_")
				i = j + 1
				continue
			}
		}
		b.WriteString(tgbot.EscapeMarkdown(string(runes[i])))
		i++
	}
	return b.String()
}

func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func indexRune(runes []rune, from int, target rune) int {
	for i := from; i < len(runes); i++ {
		if runes[i] == target {
			return i
		}
	}
	return -1
}

// indexPair mencari penanda ganda (mis. **) mulai dari from.
func indexPair(runes []rune, from int, marker rune) int {
	for i := from; i+1 < len(runes); i++ {
		if runes[i] == marker && runes[i+1] == marker {
			return i
		}
	}
	return -1
}

// parseLink membaca [teks](url) di awal runes; n = jumlah rune terpakai.
func parseLink(runes []rune) (text, url string, n int, ok bool) {
	close := indexRune(runes, 1, ']')
	if close <= 1 || close+1 >= len(runes) || runes[close+1] != '(' {
		return "", "", 0, false
	}
	end := indexRune(runes, close+2, ')')
	if end <= close+2 {
		return "", "", 0, false
	}
	return string(runes[1:close]), string(runes[close+2 : end]), end + 1, true
}

// escapeLinkURL meng-escape ) dan backslash di dalam URL tautan.
func escapeLinkURL(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ")", "\\)")
	return s
}

// parseTable membaca tabel Markdown di awal lines: baris header berisi
// '|', baris berikutnya pemisah (---), lalu baris data. consumed =
// jumlah baris yang dipakai tabel.
func parseTable(lines []string) (header []string, rows [][]string, consumed int, ok bool) {
	if len(lines) < 2 || !strings.Contains(lines[0], "|") || !isTableSeparator(lines[1]) {
		return nil, nil, 0, false
	}
	header = splitTableRow(lines[0])
	if len(header) == 0 {
		return nil, nil, 0, false
	}
	consumed = 2
	for consumed < len(lines) && strings.Contains(lines[consumed], "|") && strings.TrimSpace(lines[consumed]) != "" {
		rows = append(rows, splitTableRow(lines[consumed]))
		consumed++
	}
	return header, rows, consumed, true
}

// isTableSeparator mengenali baris pemisah tabel: sel-sel berisi
// tanda hubung dengan titik dua opsional di ujung (penanda rata).
func isTableSeparator(line string) bool {
	cells := splitTableRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.Trim(c, ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

// splitTableRow memecah satu baris tabel menjadi sel-sel ter-trim;
// pipa di ujung baris opsional.
func splitTableRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// renderTable menggambar tabel untuk Telegram: blok kode monospace
// dengan kolom diratakan spasi bila lebar total ≤ 40 karakter; bila
// lebih lebar, daftar per baris "Kolom: nilai".
func renderTable(header []string, rows [][]string) []string {
	cols := len(header)
	widths := make([]int, cols)
	for i, h := range header {
		widths[i] = len([]rune(h))
	}
	for _, row := range rows {
		for i := 0; i < cols && i < len(row); i++ {
			if w := len([]rune(row[i])); w > widths[i] {
				widths[i] = w
			}
		}
	}
	total := 0
	for _, w := range widths {
		total += w
	}
	if cols > 1 {
		total += 3 * (cols - 1) // pemisah " | "
	}
	if total > 40 {
		var out []string
		for ri, row := range rows {
			if ri > 0 {
				out = append(out, "")
			}
			for i := 0; i < cols && i < len(row); i++ {
				out = append(out, tgbot.EscapeMarkdown(header[i])+": "+inlineMarkdownV2(row[i]))
			}
		}
		return out
	}
	pad := func(cells []string) string {
		parts := make([]string, cols)
		for i := 0; i < cols; i++ {
			v := ""
			if i < len(cells) {
				v = cells[i]
			}
			parts[i] = v + strings.Repeat(" ", widths[i]-len([]rune(v)))
		}
		return escapeCodeText(strings.TrimRight(strings.Join(parts, " | "), " "))
	}
	sepParts := make([]string, cols)
	for i, w := range widths {
		sepParts[i] = strings.Repeat("-", w)
	}
	out := []string{"```", pad(header), strings.Join(sepParts, "-+-")}
	for _, row := range rows {
		out = append(out, pad(row))
	}
	out = append(out, "```")
	return out
}
