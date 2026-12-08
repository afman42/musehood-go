package musehood

import (
	"bufio"
	"context"
	"encoding/json"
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

// sseEventPayload adalah bentuk JSON event SSE yang diterima klien.
type sseEventPayload struct {
	Type   string `json:"type"`
	RoomID string `json:"roomId"`
	Seq    uint64 `json:"seq"`
	Missed bool   `json:"missed,omitempty"`
}

// sseReadEvent membaca baris SSE sampai satu payload data, lalu mengurainya.
func sseReadEvent(t *testing.T, reader *bufio.Reader, timeout time.Duration) sseEventPayload {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("baca SSE gagal: %v", err)
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var payload sseEventPayload
			if err := json.Unmarshal([]byte(strings.TrimSpace(data)), &payload); err != nil {
				t.Fatalf("payload SSE bukan JSON: %q (%v)", data, err)
			}
			return payload
		}
	}
	t.Fatal("tidak ada event SSE dalam batas waktu")
	return sseEventPayload{}
}

func TestSSEEventHasSequence(t *testing.T) {
	f := setup(t, nil)
	reader, cancel := sseConnect(t, f)
	defer cancel()
	sseReadUntil(t, reader, ": terhubung", 3*time.Second)
	f.api("POST", "/api/message", map[string]any{"text": "halo seq"}, 202)
	first := sseReadEvent(t, reader, 5*time.Second)
	if first.Type != "state" || first.Seq == 0 {
		t.Fatalf("event pertama: %+v, mau type=state dengan seq > 0", first)
	}
	// Lewati jeda throttle (200 ms) agar siaran berikut tidak digabung.
	time.Sleep(300 * time.Millisecond)
	f.api("POST", "/api/message", map[string]any{"text": "halo seq dua"}, 202)
	second := sseReadEvent(t, reader, 5*time.Second)
	if second.Seq <= first.Seq {
		t.Fatalf("nomor urut tidak naik: %d lalu %d", first.Seq, second.Seq)
	}
}

func TestSSESequenceMonotonic(t *testing.T) {
	a := &App{}
	sub := &sseSubscriber{ch: make(chan string, 16)}
	a.sseSubs = map[*sseSubscriber]bool{sub: true}
	a.sendEventLocked("state", "r1")
	a.sendEventLocked("state", "r1")
	var seqs []uint64
	for i := 0; i < 2; i++ {
		var payload sseEventPayload
		if err := json.Unmarshal([]byte(<-sub.ch), &payload); err != nil {
			t.Fatal(err)
		}
		seqs = append(seqs, payload.Seq)
	}
	if seqs[0] == 0 || seqs[1] <= seqs[0] {
		t.Fatalf("nomor urut tidak naik monotonik: %v", seqs)
	}
}

func TestSSESlowSubscriberMarkedMissed(t *testing.T) {
	a := &App{}
	sub := &sseSubscriber{ch: make(chan string, 1)}
	a.sseSubs = map[*sseSubscriber]bool{sub: true}
	sub.ch <- "penuh"
	a.sendEventLocked("state", "r1")
	if !sub.missed {
		t.Fatal("pelanggan lambat (buffer penuh) tidak ditandai ketinggalan")
	}
	// Kosongkan buffer: event berikutnya yang terkirim membawa tanda.
	<-sub.ch
	a.sendEventLocked("state", "r1")
	if sub.missed {
		t.Fatal("tanda ketinggalan tidak dibersihkan sesudah event terkirim")
	}
	var payload sseEventPayload
	if err := json.Unmarshal([]byte(<-sub.ch), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Missed {
		t.Fatalf("event tidak membawa missed=true: %+v", payload)
	}
	if payload.Seq == 0 {
		t.Fatalf("event tanpa nomor urut: %+v", payload)
	}
}

func TestSSEDisconnectCleanup(t *testing.T) {
	f := setup(t, nil)
	_, cancel := sseConnect(t, f)
	if n := f.app.sseSubscriberCount(); n != 1 {
		t.Fatalf("pelanggan SSE = %d, mau 1", n)
	}
	cancel()
	waitForTimeout(t, "pelanggan dibersihkan sesudah putus", 3*time.Second, func() bool {
		return f.app.sseSubscriberCount() == 0
	})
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
