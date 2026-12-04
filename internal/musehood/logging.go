package musehood

import (
	"io"
	"log/slog"
	"os"
)

// Log terstruktur (usulan #5 laporan 16 skill, 4 Des 2026): semua
// log backend lewat slog dengan handler teks ke stderr. Format
// teks (time=... level=... msg=... kunci=nilai) tetap terbaca
// journalctl dan bisa diproses mesin bila perlu.

func newLogHandler(w io.Writer) slog.Handler {
	return slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})
}

func init() {
	slog.SetDefault(slog.New(newLogHandler(os.Stderr)))
}
