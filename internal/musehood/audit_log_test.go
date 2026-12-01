package musehood

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func auditCtx() context.Context {
	return context.WithValue(context.Background(), toolRunInfoKey{}, toolRunInfo{RoomID: "room-utama"})
}

func auditEntries(t *testing.T, f fixture, query string) []object {
	t.Helper()
	out := f.api("GET", "/api/tool-log"+query, nil, 200)
	return asObjects(out["entries"])
}

// TestAuditLogRecordsToolWithRoom: menjalankan tool lewat runTool
// menghasilkan entri audit dengan kursi, ruang, status, dan durasi.
func TestAuditLogRecordsToolWithRoom(t *testing.T) {
	f := setup(t, nil)
	result, _ := f.app.runTool(auditCtx(), settings{}, seat{Code: "M01", Name: "Plamo"}, "current_time", "", false)
	if result == "" {
		t.Fatal("current_time tidak menghasilkan keluaran")
	}
	entries := auditEntries(t, f, "?tool=current_time")
	if len(entries) != 1 {
		t.Fatalf("entri audit = %d, mau 1: %v", len(entries), entries)
	}
	entry := entries[0]
	if entry["seatCode"] != "M01" || entry["seatName"] != "Plamo" || entry["room"] != "Utama" || entry["ok"] != true {
		t.Fatalf("entri audit salah: %v", entry)
	}
	if entry["time"] == "" || entry["durationMs"] == nil {
		t.Fatalf("waktu/durasi kosong: %v", entry)
	}
}

// TestAuditLogRedactsSecrets: pola rahasia pada argumen tool apa pun
// disensor sebelum masuk log; jalur env_file lama tetap berlaku.
func TestAuditLogRedactsSecrets(t *testing.T) {
	f := setup(t, nil)
	s := seat{Code: "M02", Name: "GLM"}
	f.app.recordToolLog(auditCtx(), s, "run_shell", "curl -H 'Authorization: Bearer abcdefghijklmnop' https://contoh.test?api_key=sk-1234567890abcdef", "ok", time.Millisecond)
	f.app.recordToolLog(auditCtx(), s, "env_file", "set API_TOKEN=nilairahasia", "ok", time.Millisecond)
	entries := auditEntries(t, f, "?seat=M02")
	if len(entries) != 2 {
		t.Fatalf("entri = %d, mau 2", len(entries))
	}
	for _, entry := range entries {
		arg := entry["arg"].(string)
		for _, secret := range []string{"abcdefghijklmnop", "sk-1234567890abcdef", "nilairahasia"} {
			if strings.Contains(arg, secret) {
				t.Fatalf("rahasia %q bocor ke log audit: %q", secret, arg)
			}
		}
		if !strings.Contains(arg, "***") {
			t.Fatalf("argumen tidak disensor: %q", arg)
		}
	}
}

// TestAuditLogFilters: filter per kursi (kode atau nama) dan per tool.
func TestAuditLogFilters(t *testing.T) {
	f := setup(t, nil)
	f.app.recordToolLog(auditCtx(), seat{Code: "M01", Name: "Plamo"}, "read_file", "a.txt", "ok", time.Millisecond)
	f.app.recordToolLog(auditCtx(), seat{Code: "M02", Name: "GLM"}, "read_file", "b.txt", "ok", time.Millisecond)
	f.app.recordToolLog(auditCtx(), seat{Code: "M01", Name: "Plamo"}, "web_search", "berita", "ok", time.Millisecond)
	if got := auditEntries(t, f, "?seat=M01"); len(got) != 2 {
		t.Fatalf("filter seat=M01: %d entri, mau 2", len(got))
	}
	if got := auditEntries(t, f, "?seat=plamo"); len(got) != 2 {
		t.Fatalf("filter seat=plamo (nama): %d entri, mau 2", len(got))
	}
	if got := auditEntries(t, f, "?tool=web_search"); len(got) != 1 {
		t.Fatalf("filter tool=web_search: %d entri, mau 1", len(got))
	}
	if got := auditEntries(t, f, "?seat=M01&tool=read_file"); len(got) != 1 {
		t.Fatalf("filter gabungan: %d entri, mau 1", len(got))
	}
	if got := auditEntries(t, f, ""); len(got) != 3 {
		t.Fatalf("tanpa filter: %d entri, mau 3", len(got))
	}
}

// TestAuditLogRetention: log dibatasi 5.000 entri terakhir (FIFO).
func TestAuditLogRetention(t *testing.T) {
	f := setup(t, nil)
	s := seat{Code: "M01", Name: "Plamo"}
	for i := 0; i < maxToolLogEntries+5; i++ {
		f.app.recordToolLog(auditCtx(), s, "read_file", fmt.Sprint(i), "ok", time.Millisecond)
	}
	f.app.mu.Lock()
	total := len(f.app.data.ToolLog)
	first := f.app.data.ToolLog[0].Arg
	last := f.app.data.ToolLog[total-1].Arg
	f.app.mu.Unlock()
	if total != maxToolLogEntries {
		t.Fatalf("total entri = %d, mau %d", total, maxToolLogEntries)
	}
	if first != "5" || last != fmt.Sprint(maxToolLogEntries+4) {
		t.Fatalf("FIFO salah: pertama %q terakhir %q", first, last)
	}
}
