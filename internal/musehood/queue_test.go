package musehood

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadWorkerReply(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		missing   bool
		directory bool
		invalidID bool
		status    int
		readError bool
	}{
		{name: "invalid ID", invalidID: true, status: 400},
		{name: "missing reply", missing: true},
		{name: "partial JSON", body: `{"text":"still writing`},
		{name: "complete reply", body: `{"text":"done"}`},
		{name: "oversized reply", body: strings.Repeat(" ", 16*1024*1024+1), status: 413},
		{name: "unreadable reply", directory: true, readError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{dir: t.TempDir()}
			id := uuid()
			if tc.invalidID {
				id = "../../outside"
			} else {
				file := a.queuePath("responses", id)
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				if tc.directory {
					if err := os.Mkdir(file, 0700); err != nil {
						t.Fatal(err)
					}
				} else if !tc.missing {
					if err := os.WriteFile(file, []byte(tc.body), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			raw, err := a.readWorkerReply(id)
			if tc.status != 0 {
				var apiErr *apiError
				if !errors.As(err, &apiErr) || apiErr.status != tc.status || raw != nil {
					t.Fatalf("want HTTP %d with no reply; got %q, %v", tc.status, raw, err)
				}
				return
			}
			if tc.readError {
				if err == nil {
					t.Fatal("expected a filesystem read error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "complete reply" {
				if string(raw) != tc.body {
					t.Fatalf("reply=%q, want %q", raw, tc.body)
				}
			} else if raw != nil {
				t.Fatalf("reply not ready: got %q, want nil", raw)
			}
			if tc.name == "partial JSON" {
				// A later poll must consume the completed file, not lose the reply.
				complete := tc.body + `"}`
				if err := os.WriteFile(a.queuePath("responses", id), []byte(complete), 0600); err != nil {
					t.Fatal(err)
				}
				raw, err := a.readWorkerReply(id)
				if err != nil || string(raw) != complete {
					t.Fatalf("completed reply=%q, error=%v", raw, err)
				}
			}
		})
	}
}

func TestReadWorkerReplyConsumedOnce(t *testing.T) {
	dir := t.TempDir()
	a := &App{dir: dir}
	id := uuid()
	file := a.queuePath("responses", id)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"text":"done"}`), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := a.readWorkerReply(id)
	if err != nil || string(raw) != `{"text":"done"}` {
		t.Fatalf("baca pertama: raw=%q, error=%v", raw, err)
	}
	// Balasan sudah dipakai: berkas pindah ke arsip consumed/.
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("berkas respons masih di responses/: %v", err)
	}
	if _, err := os.Stat(a.queuePath("consumed", id)); err != nil {
		t.Fatalf("arsip consumed/ tidak ada: %v", err)
	}
	// Baca kedua (balasan ganda) ditolak, bukan dieksekusi lagi.
	raw, err = a.readWorkerReply(id)
	if !errors.Is(err, errQueueReplyConsumed) || raw != nil {
		t.Fatalf("baca kedua: raw=%q, error=%v, mau ditolak %v", raw, err, errQueueReplyConsumed)
	}
	// Server dimulai ulang: App baru di direktori yang sama tetap menolak.
	b := &App{dir: dir}
	raw, err = b.readWorkerReply(id)
	if !errors.Is(err, errQueueReplyConsumed) || raw != nil {
		t.Fatalf("baca sesudah restart: raw=%q, error=%v, mau ditolak %v", raw, err, errQueueReplyConsumed)
	}
}

func TestReadWorkerReplyInvalidJSONBounded(t *testing.T) {
	a := &App{dir: t.TempDir()}
	id := uuid()
	file := a.queuePath("responses", id)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"text":"still writing`), 0600); err != nil {
		t.Fatal(err)
	}
	// Selama batas percobaan: baca ulang tanpa error (pekerja masih menulis).
	for i := 0; i < maxQueueInvalidReads; i++ {
		raw, err := a.readWorkerReply(id)
		if err != nil || raw != nil {
			t.Fatalf("percobaan %d: raw=%q, error=%v, mau ditunggu", i+1, raw, err)
		}
	}
	// Sesudah batas: dead-letter, bukan dibaca ulang selamanya.
	raw, err := a.readWorkerReply(id)
	if !errors.Is(err, errQueueInvalidReply) || raw != nil {
		t.Fatalf("lewat batas: raw=%q, error=%v, mau %v", raw, err, errQueueInvalidReply)
	}
	if _, err := os.Stat(a.queuePath(filepath.Join("dead", "responses"), id)); err != nil {
		t.Fatalf("berkas tidak masuk dead-letter: %v", err)
	}
}

func TestReadWorkerReplyTimeoutDeadLetters(t *testing.T) {
	dir := t.TempDir()
	a := &App{dir: dir, museWait: time.Millisecond}
	oldID := uuid()
	a.data.Jobs = []*job{{
		ID: uuid(), Status: "waiting",
		Steps: []step{{Seat: "M01", Kind: "chat", Status: "running", QueueID: oldID,
			QueuedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}},
	}}
	reqFile := a.queuePath("requests", oldID)
	if err := os.MkdirAll(filepath.Dir(reqFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqFile, []byte(`{"id":"`+oldID+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := a.readWorkerReply(oldID)
	if !errors.Is(err, errQueueTimeout) || raw != nil {
		t.Fatalf("request kedaluwarsa: raw=%q, error=%v, mau %v", raw, err, errQueueTimeout)
	}
	if _, err := os.Stat(a.queuePath(filepath.Join("dead", "requests"), oldID)); err != nil {
		t.Fatalf("request tidak masuk dead-letter: %v", err)
	}
	// Request baru (belum lewat batas) tetap ditunggu.
	freshID := uuid()
	a.data.Jobs[0].Steps[0].QueueID = freshID
	a.data.Jobs[0].Steps[0].QueuedAt = time.Now().UTC().Format(time.RFC3339Nano)
	raw, err = a.readWorkerReply(freshID)
	if err != nil || raw != nil {
		t.Fatalf("request baru: raw=%q, error=%v, mau ditunggu", raw, err)
	}
}

func TestPendingSkipsConsumedReply(t *testing.T) {
	a := &App{dir: t.TempDir()}
	id := uuid()
	a.data.Jobs = []*job{{
		ID: uuid(), Status: "waiting",
		Steps: []step{{Seat: "M01", Kind: "chat", Status: "running", QueueID: id}},
	}}
	reqFile := a.queuePath("requests", id)
	if err := os.MkdirAll(filepath.Dir(reqFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqFile, []byte(`{"id":"`+id+`","seat":"M01","kind":"chat"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := a.pendingLocked(); len(got) != 1 {
		t.Fatalf("sebelum balasan: pending=%d, mau 1", len(got))
	}
	respFile := a.queuePath("responses", id)
	if err := os.MkdirAll(filepath.Dir(respFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(respFile, []byte(`{"text":"done"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.readWorkerReply(id); err != nil {
		t.Fatal(err)
	}
	// Balasan sudah dipakai: request tidak ditawarkan lagi ke pekerja
	// (langkah masih berjalan di memori — jendela restart).
	if got := a.pendingLocked(); len(got) != 0 {
		t.Fatalf("sesudah dipakai: pending=%d, mau 0", len(got))
	}
}

func TestValidateWorkerLimits(t *testing.T) {
	t.Parallel()
	atLimit := strings.Repeat("😀", 50000) // 100,000 UTF-16 code units.
	for _, tc := range []struct {
		name  string
		reply workerReply
		want  workerReply
		fail  bool
	}{
		{name: "text at UTF-16 limit", reply: workerReply{Text: atLimit}, want: workerReply{Text: atLimit}},
		{name: "text over UTF-16 limit", reply: workerReply{Text: atLimit + "x"}, fail: true},
		{name: "blank text", reply: workerReply{Text: " \n\t "}, fail: true},
		{name: "invalid image URL", reply: workerReply{ImageURL: "file:///outside.png"}, fail: true},
		{
			name:  "error truncated by rune and takes precedence",
			reply: workerReply{Error: strings.Repeat("😀", 30001), Text: atLimit + "x", ImageURL: "file:///outside.png"},
			want:  workerReply{Error: strings.Repeat("😀", 30000)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := (&App{}).validateWorker(context.Background(), "chat", tc.reply)
			if tc.fail {
				var apiErr *apiError
				if !errors.As(err, &apiErr) || apiErr.status != 400 || !reflect.DeepEqual(got, workerReply{}) {
					t.Fatalf("want HTTP 400 and empty reply; error=%v", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("worker reply differs: text bytes=%d, error runes=%d, error=%v", len(got.Text), len([]rune(got.Error)), err)
			}
		})
	}
}
