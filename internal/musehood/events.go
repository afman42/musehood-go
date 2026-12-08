package musehood

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// --- SSE (Server-Sent Events) untuk sinkronisasi state ---
//
// Endpoint /api/events menjaga koneksi terbuka; server menyiarkan
// event kecil {"type":"state","roomId":...} tiap state berubah
// (hook di saveLocked, dibatasi maks ~5/dtk dengan trailing flush).
// Frontend menerima event lalu me-refetch /api/state; polling lama
// tetap ada sebagai fallback dan melambat saat SSE sehat. Detak
// jantung komentar SSE tiap 20 dtk menjaga tunnel/proxy tidak
// memutus koneksi. Auth mengikuti authorizeAPI endpoint lain.
//
// Tiap event membawa nomor urut monotonik "seq" (kontrak
// docs/queue-sse-contract.md §6): pelanggan yang menerima nomor lompat
// tahu ia ketinggalan dan harus refetch. Pelanggan lambat yang buffernya
// penuh tidak dilewati diam-diam — ia ditandai ketinggalan ("missed")
// dan event berikutnya yang terkirim padanya membawa tanda itu.

var sseHeartbeatInterval = 20 * time.Second

const sseMinInterval = 200 * time.Millisecond

// sseMaxSubscribers membatasi koneksi SSE serentak agar klien yang
// membuka koneksi tanpa henti tidak menghabiskan goroutine server.
const sseMaxSubscribers = 64

// sseSeq adalah nomor urut event SSE, naik 1 tiap event yang dikirim,
// dihitung per proses (mulai dari 1 tiap server dimulai ulang).
// Penghitung sengaja di tingkat paket: field App tinggal di http.go,
// di luar item ini. Monotonik per proses cukup — tiap pelanggan melihat
// nomor yang terus naik, dan event pertama sesudah sambung adalah
// patokan, bukan perbandingan.
var sseSeq uint64

type sseSubscriber struct {
	ch chan string
	// missed: pelanggan ketinggalan event karena buffer penuh.
	// Dibersihkan sesudah satu event bertanda terkirim padanya.
	missed bool
}

// sseEvent adalah bentuk JSON satu event SSE.
type sseEvent struct {
	Type   string `json:"type"`
	RoomID string `json:"roomId"`
	At     string `json:"at"`
	Seq    uint64 `json:"seq"`
	// Missed: pelanggan ini ketinggalan event sebelumnya.
	Missed bool `json:"missed,omitempty"`
}

// broadcastEvent menyiarkan event state ke semua pelanggan SSE.
// Aman dipanggil selagi a.mu dipegang (mutex terpisah, kirim
// non-blocking). Event yang terlalu rapat digabung: satu event
// susulan dikirim setelah jeda minimum.
func (a *App) broadcastEvent(eventType, roomID string) {
	a.sseMu.Lock()
	defer a.sseMu.Unlock()
	if len(a.sseSubs) == 0 {
		return
	}
	now := time.Now()
	if now.Sub(a.sseLast) < sseMinInterval {
		a.ssePendingType, a.ssePendingRoom = eventType, roomID
		if !a.sseTimerOn {
			a.sseTimerOn = true
			time.AfterFunc(sseMinInterval, a.flushPendingEvent)
		}
		return
	}
	a.sseLast = now
	a.sendEventLocked(eventType, roomID)
}

func (a *App) flushPendingEvent() {
	a.sseMu.Lock()
	defer a.sseMu.Unlock()
	a.sseTimerOn = false
	if a.ssePendingType == "" {
		return
	}
	eventType, roomID := a.ssePendingType, a.ssePendingRoom
	a.ssePendingType, a.ssePendingRoom = "", ""
	a.sseLast = time.Now()
	a.sendEventLocked(eventType, roomID)
}

// sendEventLocked mengirim payload ke semua pelanggan; pelanggan
// yang lambat (buffer penuh) tidak memblokir server — ia ditandai
// ketinggalan, dan event berikutnya yang berhasil terkirim padanya
// membawa "missed":true agar frontend refetch. Caller memegang sseMu.
func (a *App) sendEventLocked(eventType, roomID string) {
	seq := atomic.AddUint64(&sseSeq, 1)
	for sub := range a.sseSubs {
		payload, _ := json.Marshal(sseEvent{
			Type:   eventType,
			RoomID: roomID,
			At:     time.Now().UTC().Format(time.RFC3339),
			Seq:    seq,
			Missed: sub.missed,
		})
		select {
		case sub.ch <- string(payload):
			sub.missed = false
		default:
			sub.missed = true
		}
	}
}

// sseSubscriberCount mengembalikan jumlah pelanggan SSE aktif (tes).
func (a *App) sseSubscriberCount() int {
	a.sseMu.Lock()
	defer a.sseMu.Unlock()
	return len(a.sseSubs)
}

// serveEvents menangani GET /api/events (sudah melewati authorizeAPI).
func (a *App) serveEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming tidak didukung", http.StatusInternalServerError)
		return
	}
	sub := &sseSubscriber{ch: make(chan string, 16)}
	a.sseMu.Lock()
	if a.sseSubs == nil {
		a.sseSubs = map[*sseSubscriber]bool{}
	}
	if len(a.sseSubs) >= sseMaxSubscribers {
		a.sseMu.Unlock()
		http.Error(w, "terlalu banyak koneksi events", http.StatusServiceUnavailable)
		return
	}
	a.sseSubs[sub] = true
	a.sseMu.Unlock()
	defer func() {
		a.sseMu.Lock()
		delete(a.sseSubs, sub)
		a.sseMu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, ": terhubung\n\n")
	flusher.Flush()

	ticker := time.NewTicker(sseHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.ctx.Done():
			return
		case payload := <-sub.ch:
			fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
