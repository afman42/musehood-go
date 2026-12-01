package musehood

// Book 2 (wquguru/harness-books, "The Harness Design Philosophies of
// Claude Code and Codex"): gagasan sisi Codex yang diterapkan ke
// Musehood Go — fragmen konteks teridentifikasi, peristiwa siklus
// hidup hook, protokol tunggu subagent, dan fingerprint skill.
// Peta lengkap: docs/harness-book2.md.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// wrapFragment membungkus satu lapisan konteks dengan penanda eksplisit
// sumber + precedence (pola fragmen Codex, Book 2 bab 2): model tidak
// perlu menebak asal sebuah aturan, dan lapisan bisa dikenali serta
// diatur programatis. Precedence lebih besar = lebih khusus (menang
// bila bertabrakan), mengikuti urutan lapisan di prompts.go.
func wrapFragment(source string, precedence int, body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	return fmt.Sprintf("\n<context-fragment source=%q precedence=%q>\n%s\n</context-fragment>", source, strconv.Itoa(precedence), body)
}

// fireLifecycleHookLocked mengirim peristiwa siklus hidup (pola hook
// Codex, Book 2 bab 5: user_prompt_submit → message.submit,
// stop → message.completed/message.error) ke webhook yang sama dengan
// hook tool. Pemanggil wajib memegang a.mu; pengiriman fire-and-forget.
func (a *App) fireLifecycleHookLocked(event string, payload map[string]any) {
	cfg := a.data.Settings
	if cfg.WebhookEnabled == nil || !*cfg.WebhookEnabled || cfg.WebhookURL == "" {
		return
	}
	payload["event"] = event
	payload["time"] = now()
	url := cfg.WebhookURL
	a.wg.Go(func() { a.fireWebhook(url, payload) })
}

// notifyErrorLocked adalah pasangan notifyCompletedLocked untuk jalur
// berhenti karena error (Book 2 bab 5: stop menyala tepat sekali di
// setiap jalur terminasi). Pemanggil wajib memegang a.mu.
func (a *App) notifyErrorLocked(m *message) {
	if m.Status != "error" || m.AuthorType != "seat" {
		return
	}
	roomName := ""
	if r := a.data.findRoom(m.RoomID); r != nil {
		roomName = r.Name
	}
	a.fireLifecycleHookLocked("message.error", map[string]any{
		"room":  roomName,
		"seat":  m.Seat,
		"error": truncateRunes(m.Error, 1000),
	})
	if !a.telegramMutedLocked("error") {
		a.notifyTelegramText(a.data.Settings, formatTelegramError(seatDisplayName(&a.data, m.Seat), roomName, m.Error))
	}
}

const (
	waitSubagentDefaultSeconds = 60
	waitSubagentMinSeconds     = 5
	waitSubagentMaxSeconds     = 300
)

// parseWaitSubagentArg menerima argumen wait_subagent: id polos, atau
// JSON {"id": "...", "timeoutSeconds": N} (pola wait_agent Codex,
// Book 2 bab 6: timeout terparameter min/default/max).
func parseWaitSubagentArg(arg string) (string, int) {
	arg = strings.TrimSpace(arg)
	timeout := waitSubagentDefaultSeconds
	if strings.HasPrefix(arg, "{") {
		var parsed struct {
			ID             string `json:"id"`
			TimeoutSeconds int    `json:"timeoutSeconds"`
		}
		if err := json.Unmarshal([]byte(arg), &parsed); err == nil && parsed.ID != "" {
			if parsed.TimeoutSeconds > 0 {
				timeout = parsed.TimeoutSeconds
			}
			return parsed.ID, clampWaitTimeout(timeout)
		}
	}
	return arg, clampWaitTimeout(timeout)
}

func clampWaitTimeout(seconds int) int {
	if seconds < waitSubagentMinSeconds {
		return waitSubagentMinSeconds
	}
	if seconds > waitSubagentMaxSeconds {
		return waitSubagentMaxSeconds
	}
	return seconds
}

// toolWaitSubagent menunggu sesi anak selesai sampai timeout, lalu
// mengembalikan hasil yang sama dengan check_subagent. Melengkapi
// protokol delegasi spawn → wait (Book 2 bab 6) agar kursi induk tidak
// perlu polling manual antar-putaran.
func (a *App) toolWaitSubagent(ctx context.Context, arg string) string {
	id, timeoutSeconds := parseWaitSubagentArg(arg)
	if id == "" {
		return "Error: argumen wait_subagent adalah id ruang atau id pekerjaan subagent (atau JSON {\"id\": \"...\", \"timeoutSeconds\": 60})."
	}
	deadline := time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
	for {
		a.mu.Lock()
		result := a.subagentResultLocked(id)
		a.mu.Unlock()
		if !strings.Contains(result, "masih berjalan") {
			return result
		}
		if time.Now().After(deadline) {
			return fmt.Sprintf("Timeout %d detik tercapai; %s Gunakan wait_subagent lagi atau check_subagent nanti.", timeoutSeconds, result)
		}
		select {
		case <-ctx.Done():
			return "Penungguan subagent dibatalkan (konteks berakhir)."
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// skillFingerprint adalah sidik jari isi skill (pola aset skill Codex,
// Book 2 bab 5: skill terpasang terkelola dan terdeteksi perubahannya):
// 12 karakter hex pertama SHA-256 badan skill.
func skillFingerprint(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])[:12]
}
