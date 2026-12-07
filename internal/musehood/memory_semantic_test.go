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

// Tes regresi Fix 7: memory_edit dan GET /api/memories harus
// menghormati scope kursi — memori pribadi kursi lain tidak boleh
// diubah, dihapus, atau diringkas oleh kursi ini.

func TestMemoryEditEnforcesSeatScope(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	// M01 menyimpan satu pribadi + satu bersama; M02 satu pribadi.
	if out := ompRun(t, f, ctx, "memory_retain", "pribadi: rahasia M01\nuji"); !strings.Contains(out, "pribadi") {
		t.Fatalf("retain pribadi M01 = %q", out)
	}
	if out := ompRun(t, f, ctx, "memory_retain", "fakta bersama\nuji"); !strings.Contains(out, "tersimpan") {
		t.Fatalf("retain bersama = %q", out)
	}
	f.app.mu.Lock()
	cfg := f.app.data.Settings
	f.app.mu.Unlock()
	other := seat{Code: "M02", Name: "GLM"}
	if out, _ := f.app.runTool(ctx, cfg, other, "memory_retain", "pribadi: rahasia M02\nuji", true); !strings.Contains(out, "pribadi") {
		t.Fatalf("retain pribadi M02 = %q", out)
	}
	findMem := func(seatCode, scope string) durableMemory {
		f.app.mu.Lock()
		defer f.app.mu.Unlock()
		for _, m := range f.app.data.Memories {
			if m.SeatCode == seatCode && m.Scope == scope {
				return m
			}
		}
		t.Fatalf("memori %s/%s tidak ditemukan: %+v", seatCode, scope, f.app.data.Memories)
		return durableMemory{}
	}
	m01private := findMem("M01", "seat")
	shared := findMem("M01", "")
	m02private := findMem("M02", "seat")

	// M02 tidak boleh menghapus atau mengubah memori pribadi M01.
	if out, _ := f.app.runTool(ctx, cfg, other, "memory_edit", "delete "+m01private.ID, true); !strings.Contains(out, "tidak ditemukan") {
		t.Fatalf("delete memori kursi lain harus ditolak, dapat %q", out)
	}
	if out, _ := f.app.runTool(ctx, cfg, other, "memory_edit", "update "+m01private.ID+"\nteks curian", true); !strings.Contains(out, "tidak ditemukan") {
		t.Fatalf("update memori kursi lain harus ditolak, dapat %q", out)
	}
	if got := findMem("M01", "seat"); got.Text != m01private.Text {
		t.Fatalf("memori pribadi M01 berubah: %q", got.Text)
	}
	// Memori bersama terlihat semua kursi, jadi boleh diubah M02.
	if out, _ := f.app.runTool(ctx, cfg, other, "memory_edit", "update "+shared.ID+"\nfakta bersama diubah M02", true); !strings.Contains(out, "diperbarui") {
		t.Fatalf("update memori bersama harus boleh, dapat %q", out)
	}
	// M02 boleh menghapus memorinya sendiri.
	if out, _ := f.app.runTool(ctx, cfg, other, "memory_edit", "delete "+m02private.ID, true); !strings.Contains(out, "dihapus") {
		t.Fatalf("delete memori sendiri harus boleh, dapat %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	for _, m := range f.app.data.Memories {
		if m.ID == m02private.ID {
			t.Fatal("memori M02 harus sudah terhapus")
		}
	}
}

func TestMemoryEditSummarizeRespectsSeatScope(t *testing.T) {
	oldKeep, oldGroup := memoryKeepRecent, memorySummaryMinGroup
	memoryKeepRecent, memorySummaryMinGroup = 2, 2
	defer func() { memoryKeepRecent, memorySummaryMinGroup = oldKeep, oldGroup }()

	f := setup(t, nil)
	ctx := ompRoomCtx()
	f.app.mu.Lock()
	for i := 0; i < 4; i++ {
		f.app.data.Memories = append(f.app.data.Memories,
			durableMemory{ID: fmt.Sprintf("m01-%d", i), Text: fmt.Sprintf("Catatan lama M01 nomor %d tentang proyek. Detail tambahan.", i), Tags: []string{"uji"}, SeatCode: "M01", Scope: "seat", CreatedAt: "2026-01-01T00:00:00.000Z"},
			durableMemory{ID: fmt.Sprintf("m02-%d", i), Text: fmt.Sprintf("Catatan lama M02 nomor %d tentang proyek. Detail tambahan.", i), Tags: []string{"uji"}, SeatCode: "M02", Scope: "seat", CreatedAt: "2026-01-01T00:00:00.000Z"},
		)
	}
	f.app.data.Memories = append(f.app.data.Memories,
		durableMemory{ID: "segar-1", Text: "fakta segar satu", Tags: []string{"uji"}, CreatedAt: "2026-12-08T00:00:00.000Z"},
		durableMemory{ID: "segar-2", Text: "fakta segar dua", Tags: []string{"uji"}, CreatedAt: "2026-12-08T00:00:00.000Z"},
	)
	f.app.mu.Unlock()
	// Ringkas sebagai M01: hanya kelompok M01 yang boleh diringkas.
	out := ompRun(t, f, ctx, "memory_edit", "summarize")
	if !strings.Contains(out, "diringkas") {
		t.Fatalf("memory_edit summarize = %q", out)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	m02left, m01summary := 0, 0
	for _, m := range f.app.data.Memories {
		if m.SeatCode == "M02" && m.Scope == "seat" {
			m02left++
			if !strings.HasPrefix(m.ID, "m02-") {
				t.Fatalf("memori M02 harus utuh, dapat %+v", m)
			}
		}
		for _, tag := range m.Tags {
			if tag == "ringkasan" && m.SeatCode == "M01" {
				m01summary++
			}
			if tag == "ringkasan" && m.SeatCode == "M02" {
				t.Fatalf("ringkasan M02 tidak boleh dibuat kursi lain: %+v", m)
			}
		}
	}
	if m02left != 4 {
		t.Fatalf("memori lama M02 harus utuh 4, tersisa %d", m02left)
	}
	if m01summary != 1 {
		t.Fatalf("ringkasan M01 harus 1, dapat %d", m01summary)
	}
}

func TestAPIMemoriesSeatFilter(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Memories = []durableMemory{
		{ID: "a", Text: "rahasia M01", SeatCode: "M01", Scope: "seat"},
		{ID: "b", Text: "rahasia M02", SeatCode: "M02", Scope: "seat"},
		{ID: "c", Text: "fakta bersama", SeatCode: "M01", Scope: ""},
	}
	f.app.mu.Unlock()
	// Tanpa param: pemilik melihat semua (perilaku lama).
	all := f.api("GET", "/api/memories", nil, 200)
	if mems, ok := all["memories"].([]any); !ok || len(mems) != 3 {
		t.Fatalf("tanpa seat harus 3 memori, dapat %v", all["memories"])
	}
	// Dengan ?seat=M02: hanya bersama + milik M02.
	out := f.api("GET", "/api/memories?seat=M02", nil, 200)
	mems, ok := out["memories"].([]any)
	if !ok || len(mems) != 2 {
		t.Fatalf("?seat=M02 harus 2 memori, dapat %v", out["memories"])
	}
	for _, item := range mems {
		m := item.(map[string]any)
		if m["id"] == "a" {
			t.Fatalf("memori pribadi M01 bocor ke ?seat=M02: %v", mems)
		}
	}
}
