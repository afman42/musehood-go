package musehood

// Tes perbaikan audit 21 skill golang (30 Nov 2026):
// - repairLooseJSON tidak mengubah isi literal string (kode utuh).
// - edit_many menghormati replaceAll per edit (JSON maupun blok lama).
// - systemdRunUnavailable hanya mengenali kegagalan systemd-run sendiri.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepairLooseJSONPreservesStringContents(t *testing.T) {
	// JSON longgar: kunci tanpa kutip + koma gantung + literal Python di
	// luar string; isi string memuat kata "True", pola ",}" dan "kunci:"
	// yang tidak boleh diubah.
	loose := "{path: \"a.py\", content: \"x = True\\ny = {1: 2,}\\nz = kunci: nilai\", flag: False,}"
	obj, ok := parseToolArgJSON(loose)
	if !ok {
		t.Fatalf("parseToolArgJSON gagal untuk %q", loose)
	}
	if got := obj["content"]; got != "x = True\ny = {1: 2,}\nz = kunci: nilai" {
		t.Fatalf("isi string berubah: %q", got)
	}
	if obj["flag"] != false {
		t.Fatalf("literal Python di luar string harus jadi false: %v", obj["flag"])
	}
	if obj["path"] != "a.py" {
		t.Fatalf("kunci tanpa kutip harus terurai: %v", obj["path"])
	}
}

func TestEditManyReplaceAll(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	model := "plain"
	s := seat{Code: "M04", Name: "Deepseek", Model: &model}
	cfg := toolCfg(f)

	out, _ := f.app.runTool(ctx, cfg, s, "write", `{"project":"uji-many","path":"a.py","content":"x = 1\nx = 1\nx = 1\n"}`, true)
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("write = %q", out)
	}
	// Tanpa replaceAll: oldString ambigu → gagal, file tidak berubah.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_many", `{"project":"uji-many","path":"a.py","edits":[{"oldString":"x = 1","newString":"x = 2"}]}`, true)
	if !strings.Contains(out, "Error") {
		t.Fatalf("edit_many ambigu harus error: %q", out)
	}
	// Dengan replaceAll: ketiga kemunculan diganti.
	out, _ = f.app.runTool(ctx, cfg, s, "edit_many", `{"project":"uji-many","path":"a.py","edits":[{"oldString":"x = 1","newString":"x = 2","replaceAll":true}]}`, true)
	if strings.Contains(out, "Error") {
		t.Fatalf("edit_many replaceAll = %q", out)
	}
	dir, _ := f.app.ensureProject("uji-many")
	raw, err := os.ReadFile(filepath.Join(dir, "a.py"))
	if err != nil || string(raw) != "x = 2\nx = 2\nx = 2\n" {
		t.Fatalf("hasil edit_many replaceAll = %q err=%v", raw, err)
	}
}

func TestSystemdRunUnavailable(t *testing.T) {
	cases := []struct {
		out  string
		want bool
	}{
		{"Failed to connect to bus: No such file or directory\n", true},
		{"  Failed to start transient scope unit: Permission denied", true},
		{"Failed to compile main.go: syntax error", false}, // keluaran program, bukan systemd-run
		{"build output\nFailed to link\n", false},
		{"semua baik\n", false},
		{"", false},
	}
	for _, c := range cases {
		if got := systemdRunUnavailable([]byte(c.out)); got != c.want {
			t.Errorf("systemdRunUnavailable(%q) = %v, mau %v", c.out, got, c.want)
		}
	}
}
