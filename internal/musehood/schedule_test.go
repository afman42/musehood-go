package musehood

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// countScheduledText menghitung pesan pemilik dengan teks persis tertentu.
func countScheduledText(f fixture, text string) int {
	count := 0
	for _, m := range messages(f.state()) {
		if m["authorType"] == "owner" && m["text"] == text {
			count++
		}
	}
	return count
}

func waitScheduledText(t *testing.T, f fixture, text string, want int) {
	t.Helper()
	waitForTimeout(t, "pesan terjadwal terkirim", 4*time.Second, func() bool {
		return countScheduledText(f, text) >= want
	})
}

// TestScheduleOnceFiresExactlyOnce: jadwal sekali kirim yang sudah jatuh
// tempo terkirim tepat sekali lalu hilang dari daftar.
func TestScheduleOnceFiresExactlyOnce(t *testing.T) {
	f := setup(t, nil)
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	created := f.api("POST", "/api/scheduled", object{"text": "pengingat sekali", "sendAt": past}, 201)
	if created["id"] == nil || created["id"] == "" {
		t.Fatalf("jadwal tidak dibuat: %v", created)
	}
	waitScheduledText(t, f, "pengingat sekali", 1)
	// Asersi negatif: beri jeda untuk membuktikan tidak terkirim dobel.
	time.Sleep(300 * time.Millisecond)
	if got := countScheduledText(f, "pengingat sekali"); got != 1 {
		t.Fatalf("jadwal sekali terkirim %d kali, mau tepat 1", got)
	}
	list := f.api("GET", "/api/scheduled", nil, 200)
	if items := asObjects(list["scheduled"]); len(items) != 0 {
		t.Fatalf("jadwal sekali masih tersisa sesudah terkirim: %v", items)
	}
}

// TestScheduleCronMinuteFiresOncePerOccurrence: pola tiap menit yang
// jatuh tempo terkirim sekali, NextAt maju ke kemunculan berikutnya,
// dan tick berikutnya tidak mengirim ulang.
func TestScheduleCronMinuteFiresOncePerOccurrence(t *testing.T) {
	f := setup(t, nil)
	created := f.api("POST", "/api/scheduled", object{"text": "cron menit", "repeat": "*/1 * * * *"}, 201)
	id := created["id"].(string)
	// Paksa jatuh tempo sekarang agar tes tidak menunggu batas menit.
	f.app.mu.Lock()
	for i := range f.app.data.Scheduled {
		if f.app.data.Scheduled[i].ID == id {
			f.app.data.Scheduled[i].NextAt = formatScheduleTime(time.Now().Add(-time.Second))
		}
	}
	f.app.mu.Unlock()
	waitScheduledText(t, f, "cron menit", 1)
	// Asersi negatif: beri jeda untuk membuktikan tidak terkirim dobel.
	time.Sleep(300 * time.Millisecond)
	if got := countScheduledText(f, "cron menit"); got != 1 {
		t.Fatalf("cron menit terkirim %d kali dalam satu kemunculan, mau 1", got)
	}
	list := f.api("GET", "/api/scheduled", nil, 200)
	items := asObjects(list["scheduled"])
	if len(items) != 1 {
		t.Fatalf("jadwal cron hilang sesudah terkirim: %v", items)
	}
	next, err := parseScheduleTime(items[0]["nextAt"].(string))
	if err != nil || !next.After(time.Now()) {
		t.Fatalf("NextAt tidak maju ke masa depan: %v (%v)", items[0]["nextAt"], err)
	}
	if items[0]["lastSentAt"] == nil || items[0]["lastSentAt"] == "" {
		t.Fatalf("lastSentAt tidak tercatat: %v", items[0])
	}
}

// TestScheduleDisabledDoesNotFire: jadwal nonaktif tidak terkirim walau
// sudah jatuh tempo.
func TestScheduleDisabledDoesNotFire(t *testing.T) {
	f := setup(t, nil)
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	f.api("POST", "/api/scheduled", object{"text": "jadwal mati", "sendAt": past, "enabled": false}, 201)
	// Asersi negatif: beri jeda untuk membuktikan jadwal mati tidak terkirim.
	time.Sleep(400 * time.Millisecond)
	if got := countScheduledText(f, "jadwal mati"); got != 0 {
		t.Fatalf("jadwal nonaktif terkirim %d kali", got)
	}
}

// TestScheduleIntervalMinutes: interval menit dihitung benar dan
// tervalidasi rentangnya.
func TestScheduleIntervalMinutes(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	next, err := computeNextAt(scheduledMessage{Recur: "interval", IntervalMinutes: 15}, from)
	if err != nil || !next.Equal(from.Add(15*time.Minute)) {
		t.Fatalf("interval 15 menit: %v %v", next, err)
	}
	if _, err := computeNextAt(scheduledMessage{Recur: "interval", IntervalMinutes: 10081}, from); err == nil {
		t.Fatal("interval menit di luar rentang diterima")
	}
	f := setup(t, nil)
	created := f.api("POST", "/api/scheduled", object{"text": "tiap lima menit", "recur": "interval", "intervalMinutes": 5}, 201)
	nextAt, err := parseScheduleTime(created["nextAt"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if delta := time.Until(nextAt); delta < 4*time.Minute || delta > 6*time.Minute {
		t.Fatalf("nextAt interval menit meleset: %v lagi", delta)
	}
}

// TestScheduleNoDuplicateAfterRestart: sesudah terkirim dan server
// dimulai ulang, jadwal yang sama tidak terkirim lagi.
func TestScheduleNoDuplicateAfterRestart(t *testing.T) {
	f := setup(t, nil)
	created := f.api("POST", "/api/scheduled", object{"text": "cron restart", "repeat": "*/1 * * * *"}, 201)
	id := created["id"].(string)
	f.app.mu.Lock()
	for i := range f.app.data.Scheduled {
		if f.app.data.Scheduled[i].ID == id {
			f.app.data.Scheduled[i].NextAt = formatScheduleTime(time.Now().Add(-time.Second))
		}
	}
	f.app.mu.Unlock()
	waitScheduledText(t, f, "cron restart", 1)

	f.server.Close()
	f.app.Close()
	app, err := New(Options{DataDir: f.dir, PollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	f.server = server
	f.app = app
	// Asersi negatif: beri jeda untuk membuktikan tidak terkirim dobel sesudah restart.
	time.Sleep(500 * time.Millisecond)
	if got := countScheduledText(f, "cron restart"); got != 1 {
		t.Fatalf("sesudah restart pesan terkirim %d kali, mau tetap 1", got)
	}
	if !strings.Contains(f.state()["activeRoomId"].(string), "room") {
		t.Fatal("state sesudah restart tidak wajar")
	}
}

// TestScheduleIntervalTextEditKeepsNextAt: edit teks saja tidak boleh
// mengulang timer interval dari nol.
func TestScheduleIntervalTextEditKeepsNextAt(t *testing.T) {
	a := &App{dir: t.TempDir(), data: defaultData()}
	next := formatScheduleTime(time.Now().Add(time.Minute))
	a.data.Scheduled = []scheduledMessage{{ID: "s1", RoomID: a.data.activeRoom().ID, Text: "lama", Enabled: true, Recur: "interval", IntervalMinutes: 60, NextAt: next}}
	text := "baru"
	updated, err := a.updateScheduledLocked("s1", scheduledInput{Text: &text})
	if err != nil {
		t.Fatal(err)
	}
	if updated.NextAt != next {
		t.Fatalf("NextAt bergeser karena edit teks: %s -> %s", next, updated.NextAt)
	}
}

// TestScheduleTzOffsetRange: offset zona di luar rentang nyata
// (-720..840 menit) ditolak, bukan diterima diam-diam.
func TestScheduleTzOffsetRange(t *testing.T) {
	a := &App{dir: t.TempDir(), data: defaultData()}
	text, recur, timeOfDay := "harian", "daily", "09:00"
	for _, offset := range []int{-721, 841, 100000} {
		_, err := a.createScheduledLocked(scheduledInput{Text: &text, Recur: &recur, TimeOfDay: &timeOfDay, TzOffsetMinutes: &offset})
		if err == nil {
			t.Errorf("tzOffsetMinutes=%d harus ditolak", offset)
		}
	}
	for _, offset := range []int{-720, 0, 420, 840} {
		if _, err := a.createScheduledLocked(scheduledInput{Text: &text, Recur: &recur, TimeOfDay: &timeOfDay, TzOffsetMinutes: &offset}); err != nil {
			t.Errorf("tzOffsetMinutes=%d harus diterima: %v", offset, err)
		}
	}
}
