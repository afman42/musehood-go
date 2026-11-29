package musehood

import (
	"encoding/json"
	"fmt"
	"net/http"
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

var sseHeartbeatInterval = 20 * time.Second

const sseMinInterval = 200 * time.Millisecond

// sseMaxSubscribers membatasi koneksi SSE serentak agar klien yang
// membuka koneksi tanpa henti tidak menghabiskan goroutine server.
const sseMaxSubscribers = 64

type sseSubscriber struct {
	ch chan string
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
// yang lambat (buffer penuh) dilewati agar tidak memblokir server.
// Caller memegang sseMu.
func (a *App) sendEventLocked(eventType, roomID string) {
	payload, _ := json.Marshal(map[string]string{
		"type":   eventType,
		"roomId": roomID,
		"at":     time.Now().UTC().Format(time.RFC3339),
	})
	for sub := range a.sseSubs {
		select {
		case sub.ch <- string(payload):
		default:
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
