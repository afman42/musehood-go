package musehood

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// --- Pendalaman tes 8 kategori (29 Nov 2026): Unit + Performance ---
// Fungsi murni jalur pendalaman (stemming TF-IDF, kondisi rantai,
// negosiasi encoding, kosinus) + benchmark jalur panas baru dan
// stress ringan (SSE banyak pelanggan, cap antrean hub, ringkasan
// memori skala ambang bawaan).

// TestUnitStemWordIDEN: stemming awalan/akhiran Indonesia + Inggris
// bertemu di akar yang sama; akar minimum 4 huruf menjaga kata pendek.
func TestUnitStemWordIDEN(t *testing.T) {
	cases := []struct{ in, want string }{
		{"menyimpan", "impan"},
		{"penyimpanan", "impan"},
		{"penggunanya", "guna"},
		{"berlari", "lari"},
		{"dimasak", "masak"},
		{"running", "runn"},
		{"tested", "test"},
		{"kucing", "kucing"}, // akhiran "ing" ditolak: sisa < 4 huruf
		{"cats", "cats"},     // akhiran "s" ditolak: sisa < 4 huruf
		{"arsip", "arsip"},
		{"sebuah", "buah"},
	}
	for _, tc := range cases {
		if got := stemWord(tc.in); got != tc.want {
			t.Errorf("stemWord(%q) = %q, mau %q", tc.in, got, tc.want)
		}
	}
	// Bentuk berbeda dari akar yang sama harus bertemu.
	if stemWord("menyimpan") != stemWord("penyimpanan") {
		t.Fatal("menyimpan/penyimpanan tidak bertemu di akar sama")
	}
}

// TestUnitMemoryFeaturesTrigrams: fitur berisi stem berawalan "w:"
// dan trigram karakter berawalan "t:"; token < 2 huruf dilewati.
func TestUnitMemoryFeaturesTrigrams(t *testing.T) {
	feats := memoryFeatures("simpan arsip")
	want := map[string]bool{"w:simp": true, "t:sim": true, "t:imp": true, "w:arsip": true, "t:ars": true, "t:sip": true}
	for _, f := range feats {
		delete(want, f)
	}
	if len(want) > 0 {
		t.Fatalf("fitur hilang %v dari %v", want, feats)
	}
	short := memoryFeatures("a b cd")
	if len(short) != 1 || short[0] != "w:cd" {
		t.Fatalf("fitur token pendek = %v, mau [w:cd]", short)
	}
	if got := memoryFeatures(""); len(got) != 0 {
		t.Fatalf("fitur teks kosong = %v", got)
	}
}

// TestUnitValidChainCondition: format kondisi rantai yang diterima
// dan ditolak (melengkapi TestChainConditionEval yang menguji
// evaluasinya).
func TestUnitValidChainCondition(t *testing.T) {
	valid := []string{"notempty", "empty", "contains:x", "contains: halo dunia ", "notcontains:galat", "equals:", "equals:persis"}
	for _, c := range valid {
		if !validChainCondition(c) {
			t.Errorf("validChainCondition(%q) = false, mau true", c)
		}
	}
	invalid := []string{"", "contains:", "contains:   ", "notcontains:", "bogus", "contains", "equals", "NOTEMPTY"}
	for _, c := range invalid {
		if validChainCondition(c) {
			t.Errorf("validChainCondition(%q) = true, mau false", c)
		}
	}
	// Kondisi tak dikenal dievaluasi false (langkah dilewati).
	if chainConditionMet("bogus", "apa saja") {
		t.Fatal("kondisi tak dikenal harus false")
	}
	// equals membandingkan sesudah trim di kedua sisi.
	if !chainConditionMet("equals:  halo ", "halo") {
		t.Fatal("equals dengan spasi harus true")
	}
}

// TestUnitNegotiateEncodingEdges: kasus tepi negosiasi encoding di
// luar tabel TestNegotiateEncoding (huruf besar, q rusak, wildcard
// berbobot).
func TestUnitNegotiateEncodingEdges(t *testing.T) {
	cases := []struct{ header, want string }{
		{"GZIP", "gzip"},
		{"Br", "br"},
		{"br;q=abc", "br"},                  // q rusak -> q=1 bawaan
		{"*;q=0, gzip", "gzip"},             // wildcard 0 tidak menimpa eksplisit
		{"gzip;q=0.5, *;q=0.9", "br"},       // wildcard memberi br q lebih tinggi
		{"br;q=0.0, gzip;q=0.0", ""},        // keduanya nol
		{"gzip ; q=0.2 , br ; q=0.2", "br"}, // seri -> br menang
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", tc.header)
		if got := negotiateEncoding(req); got != tc.want {
			t.Errorf("Accept-Encoding %q -> %q, mau %q", tc.header, got, tc.want)
		}
	}
	if got := negotiateEncoding(nil); got != "" {
		t.Fatalf("negotiateEncoding(nil) = %q, mau kosong", got)
	}
}

// TestUnitFirstSentenceExcerptRunes: cuplikan kalimat pertama aman
// UTF-8 dan berhenti di tanda akhir kalimat.
func TestUnitFirstSentenceExcerptRunes(t *testing.T) {
	if got := firstSentenceExcerpt("Satu kalimat. Dua kalimat.", 120); got != "Satu kalimat." {
		t.Fatalf("excerpt = %q", got)
	}
	if got := firstSentenceExcerpt("Tanpa titik sama sekali", 120); got != "Tanpa titik sama sekali" {
		t.Fatalf("excerpt tanpa titik = %q", got)
	}
	long := strings.Repeat("é", 50) // 2 byte per rune
	got := firstSentenceExcerpt(long, 10)
	if !utf8.ValidString(got) {
		t.Fatalf("excerpt merusak UTF-8: %q", got)
	}
	if n := len([]rune(got)); n != 11 { // 10 rune + elipsis
		t.Fatalf("panjang excerpt = %d rune, mau 11", n)
	}
}

// TestUnitMemoryCosineVectors: kosinus atas vektor ternormalisasi
// (dot product); vektor nol dan beda panjang menghasilkan 0.
func TestUnitMemoryCosineVectors(t *testing.T) {
	if got := memoryCosine([]float64{1, 0}, []float64{1, 0}); got != 1 {
		t.Fatalf("cosine identik = %v, mau 1", got)
	}
	if got := memoryCosine([]float64{1, 0}, []float64{0, 1}); got != 0 {
		t.Fatalf("cosine ortogonal = %v, mau 0", got)
	}
	if got := memoryCosine([]float64{0, 0}, []float64{1, 0}); got != 0 {
		t.Fatalf("cosine vektor nol = %v, mau 0", got)
	}
	// Skor sparse harus sama dengan jalur padat untuk dokumen sama.
	feats := memoryFeatures("penyimpanan cadangan arsip malam")
	idf := map[string]float64{}
	for _, f := range feats {
		idf[f] = 1.5
	}
	qFeats := memoryFeatures("menyimpan arsip")
	qVec := memoryVector(qFeats, idf, 1.5)
	dense := memoryCosine(qVec, memoryVector(feats, idf, 1.5))
	sparse := memorySparseScore(qVec, feats, idf, 1.5)
	if diff := dense - sparse; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("sparse %v != dense %v", sparse, dense)
	}
	if sparse <= 0 {
		t.Fatal("skor dokumen terkait harus > 0")
	}
}

// --- Performance / load / stress ---

func BenchmarkSSEBroadcastFanout64(b *testing.B) {
	app := &App{sseSubs: map[*sseSubscriber]bool{}}
	for i := 0; i < 64; i++ {
		app.sseSubs[&sseSubscriber{ch: make(chan string, 1024)}] = true
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		app.sseMu.Lock()
		app.sendEventLocked("state", "room-utama")
		app.sseMu.Unlock()
	}
}

func BenchmarkChainConditionEval(b *testing.B) {
	prev := strings.Repeat("keluaran langkah sebelumnya yang cukup panjang ", 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chainConditionMet("contains:panjang", prev)
	}
}

func BenchmarkMemorySparseScore(b *testing.B) {
	feats := memoryFeatures("penyimpanan cadangan dilakukan setiap malam ke folder arsip bersama")
	idf := map[string]float64{}
	for _, f := range feats {
		idf[f] = 1.5
	}
	qVec := memoryVector(memoryFeatures("menyimpan arsip"), idf, 1.5)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		memorySparseScore(qVec, feats, idf, 1.5)
	}
}

func BenchmarkHubInboxScan200(b *testing.B) {
	app := &App{}
	for i := 0; i < maxHubMessages; i++ {
		app.data.HubMessages = append(app.data.HubMessages, hubMessageRecord{
			ID: fmt.Sprintf("m%d", i), FromSeat: "M01", ToSeat: "M02",
			Text: "pesan hub", Delivered: true,
		})
	}
	s := seat{Code: "M02", Name: "GLM"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		app.toolHubInbox(s)
	}
}

// TestStressSSEManySubscribers: 40 pelanggan SSE konkuren menerima
// event yang sama; broadcast tidak memblokir walau satu pelanggan
// lambat (kanalnya penuh).
func TestStressSSEManySubscribers(t *testing.T) {
	f := setup(t, nil)
	const n = 40
	readers := make([]*bufio.Reader, 0, n)
	cancels := make([]func(), 0, n)
	for i := 0; i < n; i++ {
		r, cancel := sseConnect(t, f)
		readers = append(readers, r)
		cancels = append(cancels, cancel)
		defer cancel()
	}
	if got := f.app.sseSubscriberCount(); got != n {
		t.Fatalf("pelanggan SSE = %d, mau %d", got, n)
	}
	start := time.Now()
	f.app.broadcastEvent("state", "room-utama")
	if d := time.Since(start); d > time.Second {
		t.Fatalf("broadcast ke %d pelanggan memblokir %v", n, d)
	}
	for i, r := range readers {
		got := sseReadUntil(t, r, `"type":"state"`, 5*time.Second)
		if !strings.Contains(got, `"roomId":"room-utama"`) {
			t.Fatalf("pelanggan %d payload = %q", i, got)
		}
	}
}

// TestStressHubQueueCap: antrean hub dibatasi 200; yang tertua
// dibuang, yang terbaru dipertahankan.
func TestStressHubQueueCap(t *testing.T) {
	f := setup(t, nil)
	ctx := ompRoomCtx()
	f.app.mu.Lock()
	for i := 0; i < maxHubMessages-1; i++ {
		f.app.data.HubMessages = append(f.app.data.HubMessages, hubMessageRecord{
			ID: fmt.Sprintf("lama-%d", i), FromSeat: "M01", ToSeat: "M02",
			Text: fmt.Sprintf("pesan lama %d", i), CreatedAt: now(),
		})
	}
	f.app.mu.Unlock()
	for i := 0; i < 5; i++ {
		out := ompRun(t, f, ctx, "hub_message", fmt.Sprintf("M02\npesan baru %d", i))
		if !strings.Contains(out, "terkirim") {
			t.Fatalf("hub_message %d = %q", i, out)
		}
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	if len(f.app.data.HubMessages) != maxHubMessages {
		t.Fatalf("antrean hub = %d, mau %d", len(f.app.data.HubMessages), maxHubMessages)
	}
	last := f.app.data.HubMessages[len(f.app.data.HubMessages)-1]
	if last.Text != "pesan baru 4" {
		t.Fatalf("pesan terakhir = %q, mau pesan baru 4", last.Text)
	}
	for _, m := range f.app.data.HubMessages {
		if m.Text == "pesan lama 0" || m.Text == "pesan lama 3" {
			t.Fatalf("pesan tertua %q seharusnya sudah dibuang", m.Text)
		}
	}
}

// TestStressMemorySummarizeDefaultScale: ringkasan otomatis pada
// ambang bawaan (300/200/5) — 305 memori se-tag diringkas, 200
// terbaru tidak disentuh.
func TestStressMemorySummarizeDefaultScale(t *testing.T) {
	if memorySummarizeThreshold != 300 || memoryKeepRecent != 200 || memorySummaryMinGroup != 5 {
		t.Fatalf("ambang bawaan berubah: %d/%d/%d", memorySummarizeThreshold, memoryKeepRecent, memorySummaryMinGroup)
	}
	app := &App{dir: t.TempDir()}
	for i := 0; i < 305; i++ {
		app.data.Memories = append(app.data.Memories, durableMemory{
			ID: fmt.Sprintf("m%d", i), Text: fmt.Sprintf("catatan arsip nomor %d tentang penyimpanan", i),
			Tags: []string{"arsip"}, CreatedAt: "2026-11-01T00:00:00.000Z",
		})
	}
	n := app.summarizeMemoriesLocked()
	if n == 0 {
		t.Fatal("ringkasan tidak jalan pada 305 memori")
	}
	if len(app.data.Memories) >= 305 {
		t.Fatalf("jumlah memori sesudah ringkasan = %d, mau < 305", len(app.data.Memories))
	}
	// 200 terbaru utuh: m304..m105 masih ada sebagai entri asli.
	ids := map[string]bool{}
	summaries := 0
	for _, m := range app.data.Memories {
		ids[m.ID] = true
		for _, tag := range m.Tags {
			if tag == "ringkasan" {
				summaries++
			}
		}
	}
	if summaries == 0 {
		t.Fatal("tidak ada entri ringkasan bertag ringkasan")
	}
	for _, id := range []string{"m304", "m200", "m105"} {
		if !ids[id] {
			t.Fatalf("memori segar %s ikut diringkas", id)
		}
	}
	if ids["m0"] {
		t.Fatal("memori tertua m0 seharusnya sudah diringkas")
	}
}
