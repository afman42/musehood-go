package musehood

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Tes pendalaman memori: pencarian semantik lokal (stemming +
// trigram TF-IDF), ringkasan otomatis memori lama, dan isolasi
// memori per kursi (scope seat).

func TestMemorySemanticRecallDifferentWords(t *testing.T) {
	memories := []durableMemory{
		{ID: "a", Text: "Penyimpanan cadangan dilakukan setiap malam ke folder arsip.", CreatedAt: "2026-11-01T00:00:00.000Z"},
		{ID: "b", Text: "Resep rendang dimasak delapan jam dengan santan kental.", CreatedAt: "2026-11-02T00:00:00.000Z"},
		{ID: "c", Text: "Jadwal rapat tim digeser ke hari Kamis pagi.", CreatedAt: "2026-11-03T00:00:00.000Z"},
	}
	// Query memakai bentuk kata berbeda: "menyimpan" (akar simpan)
	// vs "penyimpanan" di memori; tidak ada kata persis yang sama
	// selain kata fungsi.
	hits := semanticSearchMemories(memories, "bagaimana cara menyimpan berkas arsip", "M01", 3)
	if len(hits) == 0 || hits[0].ID != "a" {
		t.Fatalf("semantic hits = %+v, mau memori a teratas", hits)
	}
	// recallMemories (gabungan) juga menemukan lewat jalur semantik.
	hits = recallMemories(memories, "menyimpan berkas", "M01", 3)
	found := false
	for _, m := range hits {
		if m.ID == "a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("recallMemories tidak menemukan memori a: %+v", hits)
	}
}

func TestMemorySeatScopeIsolation(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	// Kursi M01 menyimpan memori pribadi.
	out := ompRun(t, f, ctx, "memory_retain", "pribadi: kata sandi wifi kantor adalah kucingoren")
	if !strings.Contains(out, "pribadi") {
		t.Fatalf("retain pribadi = %q", out)
	}
	out = ompRun(t, f, ctx, "memory_retain", "alamat kantor di Jalan Merdeka nomor sepuluh")
	if !strings.Contains(out, "tersimpan") {
		t.Fatalf("retain bersama = %q", out)
	}
	// Pemilik (M01) bisa recall keduanya.
	out = ompRun(t, f, ctx, "memory_recall", "wifi kantor")
	if !strings.Contains(out, "kucingoren") {
		t.Fatalf("recall pemilik = %q", out)
	}
	// Kursi lain (M02) tidak melihat memori pribadi M01, tetapi
	// tetap melihat memori bersama.
	f.app.mu.Lock()
	cfg := f.app.data.Settings
	f.app.mu.Unlock()
	other := seat{Code: "M02", Name: "GLM"}
	outOther, _ := f.app.runTool(ctx, cfg, other, "memory_recall", "wifi kantor", true)
	if strings.Contains(outOther, "kucingoren") {
		t.Fatalf("memori pribadi bocor ke kursi lain: %q", outOther)
	}
	outOther, _ = f.app.runTool(ctx, cfg, other, "memory_recall", "alamat kantor", true)
	if !strings.Contains(outOther, "Merdeka") {
		t.Fatalf("memori bersama tidak terlihat kursi lain: %q", outOther)
	}
}

func TestMemoryAutoSummaryKeepsFresh(t *testing.T) {
	oldThreshold, oldKeep, oldGroup := memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup
	memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = 10, 5, 3
	defer func() {
		memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup = oldThreshold, oldKeep, oldGroup
	}()

	app := &App{dir: t.TempDir()}
	// 15 memori lama bertag sama + 5 memori segar.
	for i := 0; i < 15; i++ {
		app.data.Memories = append(app.data.Memories, durableMemory{
			ID: fmt.Sprintf("lama-%02d", i), Text: fmt.Sprintf("Catatan lama nomor %d tentang proyek. Detail tambahan.", i),
			Tags: []string{"proyek"}, CreatedAt: "2026-01-01T00:00:00.000Z",
		})
	}
	for i := 0; i < 5; i++ {
		app.data.Memories = append(app.data.Memories, durableMemory{
			ID: fmt.Sprintf("segar-%d", i), Text: fmt.Sprintf("Catatan segar %d.", i),
			Tags: []string{"proyek"}, CreatedAt: now(),
		})
	}
	app.mu.Lock()
	n := app.summarizeMemoriesLocked()
	app.mu.Unlock()
	if n != 15 {
		t.Fatalf("diringkas = %d, mau 15", n)
	}
	// Segar utuh, lama terganti satu ringkasan.
	fresh, summaries := 0, 0
	for _, m := range app.data.Memories {
		if strings.HasPrefix(m.ID, "segar-") {
			fresh++
		}
		if strings.HasPrefix(m.ID, "lama-") {
			t.Fatalf("memori lama %s tidak terganti ringkasan", m.ID)
		}
		for _, tag := range m.Tags {
			if tag == "ringkasan" {
				summaries++
				if !strings.Contains(m.Text, "Ringkasan 15 memori lama") {
					t.Fatalf("teks ringkasan = %q", m.Text)
				}
			}
		}
	}
	if fresh != 5 || summaries != 1 {
		t.Fatalf("segar=%d ringkasan=%d, mau 5 dan 1", fresh, summaries)
	}
	// Di bawah ambang: tidak ada ringkasan.
	app2 := &App{dir: t.TempDir()}
	app2.data.Memories = app.data.Memories[:3]
	app2.mu.Lock()
	if got := app2.summarizeMemoriesLocked(); got != 0 {
		t.Fatalf("di bawah ambang diringkas %d", got)
	}
	app2.mu.Unlock()
}

func TestMemoryEditSummarizeCommand(t *testing.T) {
	oldKeep, oldGroup := memoryKeepRecent, memorySummaryMinGroup
	memoryKeepRecent, memorySummaryMinGroup = 2, 2
	defer func() { memoryKeepRecent, memorySummaryMinGroup = oldKeep, oldGroup }()

	f := setup(t, nil)
	ctx := ompRoomCtx()
	for i := 0; i < 4; i++ {
		ompRun(t, f, ctx, "memory_retain", fmt.Sprintf("fakta lama %d untuk diringkas\nuji", i))
	}
	ompRun(t, f, ctx, "memory_retain", "fakta segar satu\nuji")
	ompRun(t, f, ctx, "memory_retain", "fakta segar dua\nuji")
	out := ompRun(t, f, ctx, "memory_edit", "summarize")
	if !strings.Contains(out, "diringkas") {
		t.Fatalf("memory_edit summarize = %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	summaries := 0
	for _, m := range f.app.data.Memories {
		for _, tag := range m.Tags {
			if tag == "ringkasan" {
				summaries++
			}
		}
	}
	if summaries != 1 {
		t.Fatalf("jumlah ringkasan = %d, mau 1 (memori: %+v)", summaries, f.app.data.Memories)
	}
}

// BenchmarkSemanticSearch500 mengukur recall semantik atas korpus
// maksimum 500 memori (jalur panas memory_recall sesudah pendalaman).
func BenchmarkSemanticSearch500(b *testing.B) {
	memories := make([]durableMemory, 0, 500)
	for i := 0; i < 500; i++ {
		memories = append(memories, durableMemory{
			ID:        fmt.Sprintf("mem-%04d", i),
			Text:      fmt.Sprintf("memori bench token%04d tentang penyimpanan cadangan dan pengguna sistem", i),
			Tags:      []string{"bench"},
			CreatedAt: time.Unix(int64(i), 0).UTC().Format(time.RFC3339),
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		hits := semanticSearchMemories(memories, "menyimpan arsip pengguna", "M01", 5)
		if len(hits) == 0 {
			b.Fatal("tidak ada hit semantik")
		}
	}
}
