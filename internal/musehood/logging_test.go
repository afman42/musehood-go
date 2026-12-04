package musehood

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestLogHandlerFormat(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(newLogHandler(&buf))
	logger.Warn("gateway gagal sementara; reconnect", "target", "rs", "error", errors.New("putus"), "attempt", 2)
	out := buf.String()
	for _, want := range []string{"level=WARN", `msg="gateway gagal sementara; reconnect"`, "target=rs", "error=putus", "attempt=2"} {
		if !strings.Contains(out, want) {
			t.Errorf("keluaran log tidak memuat %q: %q", want, out)
		}
	}
}
