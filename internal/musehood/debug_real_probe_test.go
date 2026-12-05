package musehood

// Probe ronde semua-tool 4 Des 2026: debug_launch gagal cepat
// (±370ms) di produksi. Tes ini menjalankan delve asli lewat
// jalur runTool untuk menangkap pesan error persisnya.

import (
	"os"
	"strings"
	"testing"
)

func TestDebugLaunchRealProbe(t *testing.T) {
	if os.Getenv("DEEPCHECK") == "" {
		t.Skip("atur DEEPCHECK=1 untuk menjalankan probe delve asli")
	}
	if findDelve() == "" {
		t.Skip("delve tidak terpasang")
	}
	f := setup(t, nil)
	ctx := ompRoomCtx()
	ompWriteProjectFile(t, f, "dbg-probe", "go.mod", "module dbgprobe\n\ngo 1.23\n")
	ompWriteProjectFile(t, f, "dbg-probe", "main.go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"halo debug\")\n}\n")

	out := ompRunApprove(t, f, ctx, "debug_launch", "project:dbg-probe\n.")
	t.Logf("debug_launch: %s", out)
	if strings.Contains(out, "Error") {
		t.Fatalf("debug_launch gagal: %s", out)
	}
	out = ompRun(t, f, ctx, "debug_breakpoint", "project:dbg-probe\nmain.go\n6")
	t.Logf("debug_breakpoint: %s", out)
	out = ompRun(t, f, ctx, "debug_inspect", "")
	t.Logf("debug_inspect: %s", out)
	out = ompRun(t, f, ctx, "debug_step", "continue")
	t.Logf("debug_step: %s", out)
	out = ompRun(t, f, ctx, "debug_stop", "")
	t.Logf("debug_stop: %s", out)
}
