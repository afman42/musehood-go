package musehood

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// --- SSE /api/events (item 6) ---

// sseConnect membuka koneksi /api/events dan mengembalikan pembaca
// baris + fungsi tutup.
func sseConnect(t *testing.T, f fixture) (*bufio.Reader, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.server.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("status /api/events = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		cancel()
		t.Fatalf("Content-Type = %q", ct)
	}
	t.Cleanup(func() { res.Body.Close() })
	return bufio.NewReader(res.Body), cancel
}

// sseReadUntil membaca baris sampai menemukan substring atau timeout.
func sseReadUntil(t *testing.T, reader *bufio.Reader, want string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var got strings.Builder
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("baca SSE gagal (%q): %v", got.String(), err)
		}
		got.WriteString(line)
		if strings.Contains(got.String(), want) {
			return got.String()
		}
	}
	t.Fatalf("tidak menemukan %q dalam %v; diterima: %q", want, timeout, got.String())
	return ""
}

func TestSSEEventDeliveredOnStateChange(t *testing.T) {
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	// Komentar pembuka membuktikan koneksi terbuka.
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)
	if n := f.app.sseSubscriberCount(); n != 1 {
		t.Fatalf("pelanggan SSE = %d, mau 1", n)
	}
	// Perubahan state (pesan baru) menyiarkan event.
	f.api("POST", "/api/message", map[string]any{"text": "halo sse"}, 202)
	got := sseReadUntil(t, reader, `"type":"state"`, 5*time.Second)
	if !strings.Contains(got, "event: state") {
		t.Fatalf("event SSE tidak lengkap: %q", got)
	}
}

func TestSSEDisconnectCleanup(t *testing.T) {
	f := setup(t, nil)
	_, cancel := sseConnect(t, f)
	if n := f.app.sseSubscriberCount(); n != 1 {
		t.Fatalf("pelanggan SSE = %d, mau 1", n)
	}
	cancel()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if f.app.sseSubscriberCount() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("pelanggan tidak dibersihkan sesudah putus: %d", f.app.sseSubscriberCount())
}

func TestSSEHeartbeat(t *testing.T) {
	old := sseHeartbeatInterval
	sseHeartbeatInterval = 60 * time.Millisecond
	defer func() { sseHeartbeatInterval = old }()
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": ping", 3*time.Second)
}

func TestSSEBroadcastThrottle(t *testing.T) {
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)
	// Ledakan broadcast rapat: pelanggan menerima event (digabung),
	// server tidak memblokir.
	for i := 0; i < 50; i++ {
		f.app.broadcastEvent("state", "room-utama")
	}
	sseReadUntil(t, reader, "event: state", 3*time.Second)
	// Event susulan (trailing) juga tiba.
	sseReadUntil(t, reader, "event: state", 3*time.Second)
}
