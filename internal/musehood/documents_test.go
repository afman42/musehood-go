package musehood

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// Fitur 33 (RAG diperdalam): penilaian relevansi beridentitas, sitasi
// yang divalidasi terhadap potongan yang disisipkan, penampil potongan,
// dan pencarian potongan berskor.

func TestRelevantDocumentChunksScored(t *testing.T) {
	d := data{Documents: []roomDocument{
		{ID: "d1", RoomID: "r1", Chunks: []string{"kucing oren tidur di sofa", "anjing cokelat berlari di taman"}},
		{ID: "d2", RoomID: "r1", Chunks: []string{"kucing oren makan ikan", "kucing oren kucing oren kucing"}},
		{ID: "d3", RoomID: "r2", Chunks: []string{"kucing oren kucing oren kucing kucing"}},
	}}
	got := relevantDocumentChunksScored(d, "r1", "ceritakan kucing oren", 2)
	if len(got) != 2 {
		t.Fatalf("mau 2, dapat %d: %+v", len(got), got)
	}
	// Skor tertinggi: chunk d2 kedua ("kucing" 3x + "oren" 2x).
	if got[0].DocID != "d2" || got[0].DocName != "" || got[0].ChunkIndex != 1 || got[0].Score != 5 {
		t.Fatalf("teratas salah: %+v", got[0])
	}
	// Dokumen ruang lain tidak ikut.
	for _, c := range got {
		if c.DocID == "d3" {
			t.Fatalf("dokumen ruang lain ikut: %+v", got)
		}
	}
	// Nama dokumen ikut terbawa.
	d.Documents[0].Name = "kucing.txt"
	d.Documents[1].Name = "campur.txt"
	got = relevantDocumentChunksScored(d, "r1", "ceritakan kucing oren", 3)
	if got[0].DocName != "campur.txt" {
		t.Fatalf("nama dokumen hilang: %+v", got[0])
	}
	// Tanpa kata kunci: tidak ada potongan.
	if got := relevantDocumentChunksScored(d, "r1", "a b c", 3); len(got) != 0 {
		t.Fatalf("tanpa kata kunci mau kosong, dapat %+v", got)
	}
}

func TestExtractCitations(t *testing.T) {
	injected := []scoredChunk{
		{DocID: "d1", DocName: "kucing.txt", ChunkIndex: 0, Text: "kucing oren tidur", Score: 5},
		{DocID: "d1", DocName: "kucing.txt", ChunkIndex: 1, Text: "kucing oren makan", Score: 3},
		{DocID: "d2", DocName: "anjing.txt", ChunkIndex: 0, Text: "anjing berlari", Score: 2},
	}
	text := "Momo tidur di sofa. [kucing.txt#1] Ia juga makan. [kucing.txt#2] " +
		"Anjing itu cepat. [anjing.txt#1] Lagi soal kucing. [kucing.txt#1] " +
		"Karangan soal burung. [burung.txt#1] Nomor di luar jangkauan. [kucing.txt#9]"
	got := extractCitations(text, injected)
	if len(got) != 3 {
		t.Fatalf("mau 3 sitasi valid, dapat %d: %+v", len(got), got)
	}
	if got[0].DocID != "d1" || got[0].Chunk != 1 || got[0].Kind != "sitasi" || got[0].Score != 5 || got[0].Text != "kucing oren tidur" {
		t.Fatalf("sitasi pertama salah: %+v", got[0])
	}
	if got[1].Chunk != 2 || got[2].DocID != "d2" {
		t.Fatalf("urutan/identitas salah: %+v", got)
	}
	// Sitasi karangan (dokumen tidak disisipkan, nomor di luar jangkauan)
	// dibuang; sitasi ganda hanya tercatat sekali.
	if got := extractCitations("Burung terbang. [burung.txt#1] Nomor salah. [kucing.txt#9]", injected); len(got) != 0 {
		t.Fatalf("sitasi karangan harus dibuang, dapat %+v", got)
	}
}

func TestQuotesChunkAndDetectQuoted(t *testing.T) {
	chunk := "Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja dan suka makan ikan."
	// Kutipan kata per kata (jendela 60 rune) terdeteksi.
	if !quotesChunk("Jawabannya: Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja.", chunk) {
		t.Fatal("kutipan verbatim tidak terdeteksi")
	}
	// Parafrasa atau potongan pendek bukan kutipan.
	if quotesChunk("Momo suka tidur di atas keyboard.", chunk) {
		t.Fatal("teks pendek bukan kutipan")
	}
	if quotesChunk("Kucing oren itu manja dan suka makan ikan setiap hari.", chunk) {
		t.Fatal("parafrasa bukan kutipan")
	}
	injected := []scoredChunk{
		{DocID: "d1", DocName: "kucing.txt", ChunkIndex: 0, Text: chunk, Score: 4},
		{DocID: "d2", DocName: "anjing.txt", ChunkIndex: 0, Text: "Anjing cokelat bernama Boni suka berlari di taman setiap pagi.", Score: 1},
	}
	seen := map[string]bool{}
	got := detectQuotedSources("Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja dan suka makan ikan.", injected, seen)
	if len(got) != 1 || got[0].DocID != "d1" || got[0].Kind != "kutipan" {
		t.Fatalf("mau 1 kutipan dari d1, dapat %+v", got)
	}
	// Yang sudah tercatat sebagai sitasi tidak dicatat dua kali.
	seen["d1:0"] = true
	if got := detectQuotedSources("Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja dan suka makan ikan.", injected, seen); len(got) != 0 {
		t.Fatalf("kutipan yang sudah tercatat harus dilewat, dapat %+v", got)
	}
}

func TestDocumentSourcesMerge(t *testing.T) {
	injected := []scoredChunk{
		{DocID: "d1", DocName: "kucing.txt", ChunkIndex: 0, Text: "Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja dan suka makan ikan.", Score: 5},
		{DocID: "d2", DocName: "anjing.txt", ChunkIndex: 0, Text: "Anjing cokelat bernama Boni suka berlari di taman setiap pagi hari.", Score: 1},
	}
	text := "Momo tidur di keyboard. [kucing.txt#1] Anjing cokelat bernama Boni suka berlari di taman setiap pagi hari."
	got := documentSources(text, injected)
	if len(got) != 2 {
		t.Fatalf("mau 2 sumber (1 sitasi + 1 kutipan), dapat %+v", got)
	}
	if got[0].Kind != "sitasi" || got[1].Kind != "kutipan" || got[1].DocID != "d2" {
		t.Fatalf("gabungan salah: %+v", got)
	}
	// Balasan tanpa dokumen: tanpa sumber.
	if got := documentSources("Halo, apa kabar?", injected); len(got) != 0 {
		t.Fatalf("tanpa pemakaian dokumen mau kosong, dapat %+v", got)
	}
}

func uploadTestDocument(t *testing.T, f fixture, roomID, name, content string) object {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	status, _, raw := f.rawRequest("POST", "/api/rooms/"+roomID+"/documents", &buf, mw.FormDataContentType())
	if status != 201 {
		t.Fatalf("unggah %s: %d %s", name, status, raw)
	}
	var doc object
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDocumentDetailAndSearchAPI(t *testing.T) {
	f := setup(t, nil)
	roomID := f.state()["activeRoomId"].(string)
	doc := uploadTestDocument(t, f, roomID, "kucing.txt", "Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja.")
	uploadTestDocument(t, f, roomID, "anjing.txt", "Anjing cokelat bernama Boni suka berlari di taman setiap pagi hari.")
	docID := doc["id"].(string)
	if doc["status"] != "siap" {
		t.Fatalf("status dokumen mau 'siap', dapat %v", doc)
	}
	// Daftar membawa nama + status.
	list := f.api("GET", "/api/rooms/"+roomID+"/documents", nil, 200)
	docs := asObjects(list["documents"])
	if len(docs) != 2 || docs[0]["status"] != "siap" || docs[1]["status"] != "siap" {
		t.Fatalf("daftar dokumen salah: %v", list)
	}
	// Detail: potongan bernomor beserta teksnya.
	detail := f.api("GET", "/api/rooms/"+roomID+"/documents/"+docID, nil, 200)
	chunks := asObjects(detail["chunks"])
	if len(chunks) != 1 || chunks[0]["n"] != float64(1) || !strings.Contains(chunks[0]["text"].(string), "Momo suka tidur") {
		t.Fatalf("detail potongan salah: %v", detail)
	}
	// Pencarian: potongan relevan beserta skor.
	found := f.api("GET", "/api/rooms/"+roomID+"/documents/search?q=kucing+oren", nil, 200)
	results := asObjects(found["results"])
	if len(results) != 1 || results[0]["docName"] != "kucing.txt" || results[0]["chunk"] != float64(1) || results[0]["score"].(float64) <= 0 {
		t.Fatalf("pencarian salah: %v", found)
	}
	// Pencarian tanpa hasil: daftar kosong, bukan error.
	empty := f.api("GET", "/api/rooms/"+roomID+"/documents/search?q=zzzzqqqq", nil, 200)
	if len(asObjects(empty["results"])) != 0 {
		t.Fatalf("pencarian kosong mau 0 hasil, dapat %v", empty)
	}
	// Dokumen/ruang tidak ada: 404.
	f.api("GET", "/api/rooms/"+roomID+"/documents/tidak-ada", nil, 404)
	f.api("GET", "/api/rooms/tidak-ada/documents/search?q=kucing", nil, 404)
}

func TestCitationPipelineEndToEnd(t *testing.T) {
	var systems []string
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path != "POST /v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []struct {
				Role    string
				Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		for _, m := range body.Messages {
			if m.Role == "system" {
				systems = append(systems, m.Content)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		// Kursi menjawab dengan sitasi + kutipan kata per kata.
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": "Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja. [kucing.txt#1]"}}}})
	})
	roomID := f.state()["activeRoomId"].(string)
	doc := uploadTestDocument(t, f, roomID, "kucing.txt", "Kucing oren bernama Momo suka tidur di atas keyboard. Momo adalah kucing oren yang sangat manja.")
	uploadTestDocument(t, f, roomID, "anjing.txt", "Anjing cokelat bernama Boni suka berlari di taman setiap pagi hari.")
	docID := doc["id"].(string)
	f.api("POST", "/api/message", object{"text": "@M01 ceritakan kucing oren Momo"}, 202)
	msgs := f.finish(2)
	reply := msgs[1]
	if reply["seat"] != "M01" || reply["status"] != "completed" {
		t.Fatalf("balasan kursi salah: %v", reply)
	}
	// System prompt yang dikirim ke model memuat label sumber yang benar.
	foundLabel := false
	for _, s := range systems {
		if strings.Contains(s, "[Sumber: kucing.txt#1]") {
			foundLabel = true
		}
		if strings.Contains(s, "[Sumber: anjing.txt") {
			t.Fatalf("dokumen yang tidak relevan ikut disisipkan: %s", s)
		}
	}
	if !foundLabel {
		t.Fatalf("label sumber tidak ada di system prompt: %v", systems)
	}
	// Balasan tercatat membawa sitasi yang menunjuk dokumen + potongan benar.
	sources := asObjects(reply["sources"])
	if len(sources) != 1 {
		t.Fatalf("mau 1 sumber, dapat %v", reply)
	}
	src := sources[0]
	if src["docId"] != docID || src["docName"] != "kucing.txt" || src["chunk"] != float64(1) || src["kind"] != "sitasi" || src["score"].(float64) <= 0 {
		t.Fatalf("sumber salah: %v", src)
	}
	if !strings.Contains(src["text"].(string), "Momo suka tidur") {
		t.Fatalf("teks potongan sumber salah: %v", src)
	}
}
