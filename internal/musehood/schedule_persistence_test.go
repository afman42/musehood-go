package musehood

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestDeleteFailurePreservesLists(t *testing.T) {
	for _, kind := range []string{"jadwal", "dokumen"} {
		for _, target := range []string{"awal", "tengah", "akhir"} {
			t.Run(kind+"/"+target, func(t *testing.T) {
				full := errors.New("disk penuh")
				a := &App{dir: t.TempDir(), data: defaultData(), store: failStore{err: full}}
				room := a.data.activeRoom().ID
				for _, id := range []string{"awal", "tengah", "akhir"} {
					a.data.Scheduled = append(a.data.Scheduled, scheduledMessage{ID: id, RoomID: room, Text: id})
					a.data.Documents = append(a.data.Documents, roomDocument{ID: id, RoomID: room, Name: id, Chunks: []string{id}})
				}
				before := a.data.clone()
				var err error
				if kind == "jadwal" {
					err = a.deleteScheduledLocked(target)
				} else {
					err = a.deleteDocumentLocked(room, target)
				}
				if !errors.Is(err, full) {
					t.Fatalf("galat simpan: %v", err)
				}
				check := func(stage string, d data) {
					if !reflect.DeepEqual(before.Scheduled, d.Scheduled) || !reflect.DeepEqual(before.Documents, d.Documents) {
						t.Errorf("%s: isi atau urutan berubah", stage)
					}
				}
				check("memori", a.data)
				a.store = nil
				if err := a.saveLocked(); err != nil {
					t.Fatal(err)
				}
				d, err := loadData(a.dir)
				if err != nil {
					t.Fatal(err)
				}
				check("disk", d)
			})
		}
	}
}

func TestScheduleFailedOnceReload(t *testing.T) {
	a := &App{dir: t.TempDir(), data: defaultData()}
	a.data.Scheduled = []scheduledMessage{{ID: uuid(), RoomID: "hilang", Text: "sekali", Enabled: true, NextAt: formatScheduleTime(time.Now().Add(-time.Hour))}}
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}
	a.runSchedulesLocked()
	d, err := loadData(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Scheduled) != 0 || len(d.Messages) != 0 {
		t.Fatal("jadwal gagal muncul lagi")
	}
}

// Simpan hanya keadaan tepat setelah penulisan pertama untuk simulasi restart.
type firstScheduleSave struct {
	jsonStore
	saved bool
}

func (s *firstScheduleSave) save(d data) error {
	if s.saved {
		return nil
	}
	s.saved = true
	return s.jsonStore.save(d)
}

func TestScheduleRestartAfterFirstSave(t *testing.T) {
	for _, recur := range []string{"", "interval", "daily"} {
		t.Run("ulang-"+recur, func(t *testing.T) {
			dir := t.TempDir()
			store := &firstScheduleSave{jsonStore: jsonStore{dir: dir}}
			// Hentikan pekerja AI agar tes hanya menjalankan penyimpanan.
			a := &App{dir: dir, store: store, data: defaultData(), closed: true}
			a.data.Scheduled = []scheduledMessage{{ID: uuid(), Text: "@M01 satu", RoomID: a.data.activeRoom().ID, Enabled: true, NextAt: formatScheduleTime(time.Now().Add(-time.Hour)), Recur: recur, IntervalMinutes: 30}}
			a.runSchedulesLocked()
			d, err := store.load()
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Messages) != 1 {
				t.Fatal("pesan pertama tidak tersimpan")
			}
			restarted := &App{dir: dir, data: d, closed: true}
			restarted.runSchedulesLocked()
			if len(restarted.data.Messages) != 1 || len(restarted.data.Jobs) != 1 {
				t.Error("restart menggandakan pesan")
			}
			if recur != "" {
				if len(restarted.data.Scheduled) != 1 {
					t.Fatal("jadwal berulang hilang")
				}
				next, err := parseScheduleTime(restarted.data.Scheduled[0].NextAt)
				if err != nil || !next.After(time.Now()) {
					t.Error("waktu berikutnya tidak maju")
				}
			}
		})
	}
}

// failOnceStore gagal menyimpan satu kali lalu meneruskan ke jsonStore.
type failOnceStore struct {
	jsonStore
	failed bool
}

func (s *failOnceStore) save(d data) error {
	if !s.failed {
		s.failed = true
		return errors.New("disk sibuk sesaat")
	}
	return s.jsonStore.save(d)
}

// TestScheduleTransientSaveFailure: gagal simpan sesaat saat mengirim
// tidak boleh menghabiskan jadwal sekali-kirim tanpa pesan. Jadwal
// tetap ada dan tick berikutnya mengirimnya.
func TestScheduleTransientSaveFailure(t *testing.T) {
	dir := t.TempDir()
	store := &failOnceStore{jsonStore: jsonStore{dir: dir}}
	a := &App{dir: dir, store: store, data: defaultData(), closed: true}
	a.data.Scheduled = []scheduledMessage{{ID: uuid(), Text: "@M01 satu", RoomID: a.data.activeRoom().ID, Enabled: true, NextAt: formatScheduleTime(time.Now().Add(-time.Hour))}}
	a.runSchedulesLocked()
	if len(a.data.Scheduled) != 1 || len(a.data.Messages) != 0 {
		t.Fatalf("jadwal harus tetap ada tanpa pesan sesudah gagal simpan: scheduled=%d messages=%d", len(a.data.Scheduled), len(a.data.Messages))
	}
	a.runSchedulesLocked()
	if len(a.data.Scheduled) != 0 || len(a.data.Messages) != 1 {
		t.Fatalf("tick berikutnya harus mengirim sekali: scheduled=%d messages=%d", len(a.data.Scheduled), len(a.data.Messages))
	}
}
