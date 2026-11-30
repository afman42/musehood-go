package musehood

import (
	"context"
	"os"
	"regexp"
	"strings"
)

// Referensi berkas @file dan shell passthrough !cmd ala opencode/pi,
// dipetakan ke chat multi-kursi:
//   - Token @<nama> yang cocok dengan berkas nyata di folder sandbox
//     diperluas: isi berkas (dipotong) dilampirkan ke pesan. Token
//     @<NamaKursi> tetap mention kursi (tidak disentuh bila tidak ada
//     berkas bernama itu).
//   - Pesan yang diawali "!" menjalankan perintah lewat allowlist
//     shell yang sama dengan tool allowlist_shell (tanpa metakarakter,
//     tanpa persetujuan karena pemilik sendiri yang mengetiknya dan
//     daftarnya hanya perintah baca-aman), lalu keluarannya
//     dilampirkan ke pesan agar kursi melihat hasilnya.

var fileRefPattern = regexp.MustCompile(`@([A-Za-z0-9][A-Za-z0-9._\-]{0,120})`)

const maxFileRefChars = 8000

func (a *App) expandOwnerMessage(ctx context.Context, text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "!") && len(trimmed) > 1 {
		command := strings.TrimSpace(strings.TrimPrefix(trimmed, "!"))
		if command != "" {
			out := a.toolAllowlistShell(ctx, command)
			return text + "\n\nKeluaran perintah `!" + command + "`:\n```\n" + truncateRunes(out, maxFileRefChars) + "\n```"
		}
	}
	seen := map[string]bool{}
	var blocks []string
	for _, match := range fileRefPattern.FindAllStringSubmatch(text, -1) {
		name := match[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		full, err := a.sandboxPath(name)
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		blocks = append(blocks, "Isi berkas @"+name+":\n```\n"+truncateRunes(string(raw), maxFileRefChars)+"\n```")
		if len(blocks) >= 5 {
			break
		}
	}
	if len(blocks) == 0 {
		return text
	}
	return text + "\n\n" + strings.Join(blocks, "\n\n")
}
