package musehood

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

// --- Negosiasi kompresi HTTP (gzip + brotli) ---
//
// Klien yang menerima brotli (Accept-Encoding: br) dilayani brotli
// karena hasilnya lebih kecil dari gzip untuk teks/JSON; klien lain
// jatuh ke gzip; tanpa keduanya badan dikirim apa adanya. Negosiasi
// menghormati nilai q per token (q=0 berarti ditolak) dan token "*".
// Bila q brotli dan gzip sama, brotli dipilih.

// encodingQ mengembalikan nilai q satu token Accept-Encoding.
func encodingQ(header, token string) (float64, bool) {
	starQ, starOK := 0.0, false
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(p), "q="); ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					q = f
				}
			}
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case token:
			return q, true
		case "*":
			starQ, starOK = q, true
		}
	}
	return starQ, starOK
}

// negotiateEncoding memilih encoding respons: "br", "gzip", atau ""
// (tanpa kompresi). Brotli menang bila q-nya >= q gzip dan > 0.
func negotiateEncoding(r *http.Request) string {
	if r == nil {
		return ""
	}
	header := r.Header.Get("Accept-Encoding")
	brQ, _ := encodingQ(header, "br")
	gzQ, _ := encodingQ(header, "gzip")
	switch {
	case brQ > 0 && brQ >= gzQ:
		return "br"
	case gzQ > 0:
		return "gzip"
	default:
		return ""
	}
}

var brotliWriterPool = sync.Pool{New: func() any {
	return brotli.NewWriterLevel(io.Discard, brotli.DefaultCompression)
}}

// compressBody mengompresi badan utuh dengan encoding terpilih.
// Mengembalikan nil bila hasil tidak lebih kecil dari aslinya.
func compressBody(encoding string, body []byte) []byte {
	var buf bytes.Buffer
	switch encoding {
	case "br":
		bw := brotliWriterPool.Get().(*brotli.Writer)
		bw.Reset(&buf)
		_, werr := bw.Write(body)
		cerr := bw.Close()
		brotliWriterPool.Put(bw)
		if werr != nil || cerr != nil {
			return nil
		}
	case "gzip":
		zw := gzipWriterPool.Get().(*gzip.Writer)
		zw.Reset(&buf)
		_, werr := zw.Write(body)
		cerr := zw.Close()
		gzipWriterPool.Put(zw)
		if werr != nil || cerr != nil {
			return nil
		}
	default:
		return nil
	}
	if buf.Len() >= len(body) {
		return nil
	}
	return buf.Bytes()
}

// compressJSONBody mengompresi badan JSON utuh (brotli bila diterima,
// selain itu gzip) bila ukurannya melewati ambang. Hanya dipakai untuk
// respons yang badannya sudah lengkap (writeJSON, cadangan): jalur
// streaming gateway→server dan polling frontend tidak melewati fungsi
// ini, jadi tidak ada event yang tertahan buffer.
func compressJSONBody(w http.ResponseWriter, r *http.Request, body []byte) []byte {
	if r == nil || len(body) <= apiGzipThreshold {
		return body
	}
	encoding := negotiateEncoding(r)
	if encoding == "" {
		return body
	}
	compressed := compressBody(encoding, body)
	if compressed == nil {
		return body
	}
	h := w.Header()
	h.Set("Content-Encoding", encoding)
	h.Add("Vary", "Accept-Encoding")
	h.Set("Content-Length", strconv.Itoa(len(compressed)))
	return compressed
}
