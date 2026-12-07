package musehood

import (
	"cmp"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// --- Pencarian semantik lokal + ringkasan otomatis memori ---
//
// Pencarian semantik tanpa API eksternal: tiap memori dan query
// diubah menjadi vektor TF-IDF ter-hash (1024 dimensi) dari fitur
// kata yang sudah di-stem (awalan/akhiran Indonesia + Inggris
// dilepas) ditambah trigram karakter kata. Kemiripan kosinus
// menemukan memori terkait walau kata-katanya berbeda bentuk
// (mis. "menyimpan" ~ "penyimpanan", "pengguna" ~ "penggunanya").
// Memori ber-Scope "seat" hanya terlihat oleh kursi pemiliknya.

const memoryVectorDims = 1024

var memoryStemPrefixes = []string{
	"meng", "meny", "mem", "men", "me", "peng", "peny", "pem", "pen",
	"ber", "ter", "per", "pe", "di", "ke", "se",
}

var memoryStemSuffixes = []string{
	"kan", "nya", "lah", "kah", "ing", "an", "ed", "es", "ku", "mu", "i", "s",
}

// stemWord melepas awalan/akhiran umum agar bentuk kata berbeda
// bertemu di akar yang sama. Akar minimum 4 huruf agar pelepasan
// ganda tidak memangkas akar asli (mis. "menyimpan" dan
// "penyimpanan" sama-sama menjadi "impan", bukan "imp").
func stemWord(word string) string {
	w := word
	for _, p := range memoryStemPrefixes {
		if strings.HasPrefix(w, p) && len(w)-len(p) >= 4 {
			w = w[len(p):]
			break
		}
	}
	for _, s := range memoryStemSuffixes {
		if strings.HasSuffix(w, s) && len(w)-len(s) >= 4 {
			w = w[:len(w)-len(s)]
			break
		}
	}
	return w
}

// memoryTokens memecah teks menjadi token huruf/angka kecil.
func memoryTokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

// memoryFeatures mengembalikan fitur satu dokumen: stem kata +
// trigram karakter stem (bobot lebih rendah ditangani pemanggil
// lewat awalan fitur "t:").
func memoryFeatures(text string) []string {
	var feats []string
	for _, tok := range memoryTokens(text) {
		if len(tok) < 2 {
			continue
		}
		stem := stemWord(tok)
		feats = append(feats, "w:"+stem)
		runes := []rune(stem)
		for i := 0; i+3 <= len(runes); i++ {
			feats = append(feats, "t:"+string(runes[i:i+3]))
		}
	}
	return feats
}

// memoryFeatureCache menyimpan fitur per memori (fungsi murni dari
// teks+tag) agar recall berulang tidak mengulang tokenisasi/stemming
// seluruh korpus. Kunci menyertakan teks sehingga edit memori tidak
// menyajikan fitur basi; cache dikosongkan bila membesar.
var memoryFeatureCache sync.Map // map[string][]string

func memoryFeaturesCached(m durableMemory) []string {
	key := m.ID + "\x00" + m.Text + "\x00" + strings.Join(m.Tags, " ")
	if v, ok := memoryFeatureCache.Load(key); ok {
		return v.([]string)
	}
	feats := memoryFeatures(m.Text + " " + strings.Join(m.Tags, " "))
	count := 0
	memoryFeatureCache.Range(func(_, _ any) bool { count++; return count <= 2000 })
	if count > 2000 {
		memoryFeatureCache.Clear()
	}
	memoryFeatureCache.Store(key, feats)
	return feats
}

// memorySparseScore menghitung kosinus query (vektor padat ternormalisasi)
// terhadap satu dokumen secara sparse: bobot fitur digabung per slot
// hash lalu dinormalisasi, tanpa membangun vektor padat 1024 per dokumen.
// Hasilnya identik dengan jalur padat (memoryVector + memoryCosine).
func memorySparseScore(queryVec []float64, features []string, idf map[string]float64, maxIDF float64) float64 {
	if len(features) == 0 {
		return 0
	}
	counts := map[string]int{}
	for _, f := range features {
		counts[f]++
	}
	slots := map[int]float64{}
	for f, n := range counts {
		weight, ok := idf[f]
		if !ok {
			weight = maxIDF
		}
		if strings.HasPrefix(f, "t:") {
			weight *= 0.5
		}
		slots[memoryFeatureIndex(f)] += (1 + math.Log(float64(n))) * weight
	}
	var norm, dot float64
	for idx, w := range slots {
		norm += w * w
		dot += w * queryVec[idx]
	}
	if norm == 0 {
		return 0
	}
	return dot / math.Sqrt(norm)
}

func memoryFeatureIndex(feature string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(feature))
	return int(h.Sum32() % memoryVectorDims)
}

// memoryVector membangun vektor TF-IDF ter-hash untuk satu dokumen
// memakai idf korpus (fitur tak dikenal memakai idf maksimum).
func memoryVector(features []string, idf map[string]float64, maxIDF float64) []float64 {
	vec := make([]float64, memoryVectorDims)
	if len(features) == 0 {
		return vec
	}
	counts := map[string]int{}
	for _, f := range features {
		counts[f]++
	}
	for f, n := range counts {
		weight, ok := idf[f]
		if !ok {
			weight = maxIDF
		}
		if strings.HasPrefix(f, "t:") {
			weight *= 0.5
		}
		vec[memoryFeatureIndex(f)] += (1 + math.Log(float64(n))) * weight
	}
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	if norm > 0 {
		norm = math.Sqrt(norm)
		for i := range vec {
			vec[i] /= norm
		}
	}
	return vec
}

func memoryCosine(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}

// memoryVisible melaporkan apakah memori boleh dilihat kursi ini.
func memoryVisible(m durableMemory, seatCode string) bool {
	return m.Scope != "seat" || m.SeatCode == seatCode
}

// semanticSearchMemories mencari memori paling terkait secara
// semantik (TF-IDF + stemming + trigram), menghormati scope kursi.
// Hasil diurutkan skor menurun; skor di bawah ambang dibuang.
func semanticSearchMemories(memories []durableMemory, query, seatCode string, limit int) []durableMemory {
	var visible []durableMemory
	for _, m := range memories {
		if memoryVisible(m, seatCode) {
			visible = append(visible, m)
		}
	}
	if len(visible) == 0 {
		return nil
	}
	docs := make([][]string, len(visible))
	df := map[string]int{}
	for i, m := range visible {
		docs[i] = memoryFeaturesCached(m)
		seen := map[string]bool{}
		for _, f := range docs[i] {
			if !seen[f] {
				seen[f] = true
				df[f]++
			}
		}
	}
	n := float64(len(visible))
	idf := make(map[string]float64, len(df))
	maxIDF := math.Log(n+1) + 1
	for f, count := range df {
		idf[f] = math.Log(n/float64(count)) + 1
	}
	queryVec := memoryVector(memoryFeatures(query), idf, maxIDF)
	type scored struct {
		mem   durableMemory
		score float64
	}
	var hits []scored
	for i, m := range visible {
		score := memorySparseScore(queryVec, docs[i], idf, maxIDF)
		if score > 0.05 {
			hits = append(hits, scored{m, score})
		}
	}
	slices.SortFunc(hits, func(a, b scored) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(b.mem.CreatedAt, a.mem.CreatedAt)
	})
	out := make([]durableMemory, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.mem)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// --- Ringkasan otomatis memori lama ---

var (
	// memorySummarizeThreshold: ringkasan jalan bila jumlah memori
	// melewati ambang ini (dipanggil sesudah retain/learn).
	memorySummarizeThreshold = 300
	// memoryKeepRecent: N memori terbaru tidak pernah diringkas.
	memoryKeepRecent = 200
	// memorySummaryMinGroup: kelompok minimum agar layak diringkas.
	memorySummaryMinGroup = 5
)

// firstSentenceExcerpt mengambil cuplikan kalimat pertama (maks
// maxRunes rune) untuk bahan ringkasan ekstraktif.
func firstSentenceExcerpt(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if idx := strings.IndexAny(text, ".!?"); idx > 0 {
		text = text[:idx+1]
	}
	runes := []rune(text)
	if len(runes) > maxRunes {
		text = string(runes[:maxRunes]) + "…"
	}
	return text
}

// summarizeMemoriesLocked mengompresi memori lama (di luar
// memoryKeepRecent terbaru) menjadi entri ringkasan per kelompok
// tag+scope. Memori segar tidak pernah disentuh. Mengembalikan
// jumlah memori asli yang diringkas. Pemanggil memegang a.mu.
func (a *App) summarizeMemoriesLocked() int {
	return a.summarizeMemoriesLockedAt(memorySummarizeThreshold, nil)
}

// summarizeMemoriesLockedForce sama seperti summarizeMemoriesLocked
// tetapi tanpa ambang jumlah (perintah manual memory_edit summarize);
// batas memoryKeepRecent tetap dihormati.
func (a *App) summarizeMemoriesLockedForce() int {
	return a.summarizeMemoriesLockedAt(0, nil)
}

// summarizeMemoriesLockedForceForSeat sama seperti
// summarizeMemoriesLockedForce tetapi hanya merangkum memori yang
// terlihat kursi itu (Fix 7); memori kursi lain tidak disentuh.
func (a *App) summarizeMemoriesLockedForceForSeat(seatCode string) int {
	return a.summarizeMemoriesLockedAt(0, func(m durableMemory) bool {
		return memoryVisible(m, seatCode)
	})
}

func (a *App) summarizeMemoriesLockedAt(threshold int, keep func(durableMemory) bool) int {
	if len(a.data.Memories) <= threshold {
		return 0
	}
	cut := len(a.data.Memories) - memoryKeepRecent
	if cut <= 0 {
		return 0
	}
	old := a.data.Memories[:cut]
	fresh := a.data.Memories[cut:]
	groups := map[string][]durableMemory{}
	var order []string
	for _, m := range old {
		if keep != nil && !keep(m) {
			continue // bukan untuk kursi ini (Fix 7)
		}
		if slices.Contains(m.Tags, "ringkasan") {
			continue // ringkasan lama dibiarkan apa adanya
		}
		tag := "umum"
		if len(m.Tags) > 0 {
			tag = m.Tags[0]
		}
		key := m.Scope + "|" + m.SeatCode + "|" + tag
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], m)
	}
	var summaries []durableMemory
	summarized := map[string]bool{}
	count := 0
	for _, key := range order {
		group := groups[key]
		if len(group) < memorySummaryMinGroup {
			continue
		}
		parts := strings.SplitN(key, "|", 3)
		scope, seatCode, tag := parts[0], parts[1], parts[2]
		var excerpts []string
		for _, m := range group {
			excerpts = append(excerpts, firstSentenceExcerpt(m.Text, 120))
			summarized[m.ID] = true
		}
		text := "Ringkasan " + strconv.Itoa(len(group)) + " memori lama (" + datePart(group[0].CreatedAt) + " s.d. " + datePart(group[len(group)-1].CreatedAt) + "): " + strings.Join(excerpts, " ")
		if runes := []rune(text); len(runes) > 2000 {
			text = string(runes[:2000])
		}
		summaries = append(summaries, durableMemory{
			ID: uuid(), Text: text, Tags: []string{"ringkasan", tag},
			SeatCode: seatCode, Scope: scope, CreatedAt: now(),
		})
		count += len(group)
	}
	if count == 0 {
		return 0
	}
	kept := make([]durableMemory, 0, len(old)-count+len(summaries)+len(fresh))
	for _, m := range old {
		if !summarized[m.ID] {
			kept = append(kept, m)
		}
	}
	kept = append(kept, summaries...)
	kept = append(kept, fresh...)
	a.data.Memories = kept
	return count
}

func datePart(createdAt string) string {
	if len(createdAt) >= 10 {
		return createdAt[:10]
	}
	return createdAt
}
