package musehood

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
)

func (a *App) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		a.writeJSON(w, r, 0, nil, problem(405, "Metode tidak diizinkan."))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if fs.ValidPath(path) {
		folder, filename, _ := strings.Cut(path, "/")
		switch folder {
		case "avatars", "images":
			if uploadName.MatchString(filename) && a.serveUserContent(w, r, folder, filename) {
				return
			}
		case "uploads":
			if storedUpload.MatchString(filename) && a.serveUserContent(w, r, folder, filename) {
				return
			}
		case "exports":
			if exportNamePattern.MatchString(filename) && a.serveUserContent(w, r, folder, filename) {
				return
			}
		}
		if path != "index.html" && a.frontend != nil {
			if raw, err := fs.ReadFile(a.frontend, path); err == nil {
				if strings.HasPrefix(path, "_app/immutable/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					// Nama tetap (style.css, manifest, ikon, sw.js):
					// browser boleh menyimpan tetapi wajib revalidasi;
					// ETag membuat revalidasi murah (304).
					w.Header().Set("Cache-Control", "no-cache")
				}
				if path == "manifest.webmanifest" {
					w.Header().Set("Content-Type", "application/manifest+json")
				}
				if path == "sw.js" {
					w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
					w.Header().Set("Service-Worker-Allowed", "/")
				}
				a.serveEmbedded(w, r, path, raw)
				return
			}
		}
	}
	if len(a.index) == 0 || strings.HasPrefix(path, "images/") || strings.HasPrefix(path, "avatars/") || strings.HasPrefix(path, "uploads/") || strings.HasPrefix(path, "exports/") || strings.HasPrefix(path, "_app/") {
		a.writeJSON(w, r, 0, nil, problem(404, "Halaman tidak ditemukan."))
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	a.serveEmbedded(w, r, "index.html", a.index)
}

// serveUserContent melayani berkas konten pengguna dari direktori data
// (avatar/gambar/unggahan/ekspor). Mengembalikan true bila permintaan
// sudah ditangani. Dengan PIN aktif, berkas ini butuh cookie sesi +
// sesi halaman (?ps= untuk <img>); tanpa PIN, bebas seperti lama.
// Berkas yang tidak ada di direktori data dibiarkan jatuh ke aset
// tertanam frontend (avatar bawaan) atau 404.
func (a *App) serveUserContent(w http.ResponseWriter, r *http.Request, folder, filename string) bool {
	f, err := os.OpenInRoot(filepath.Join(a.dir, folder), filename)
	if err != nil {
		return false
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return false
	}
	if err := a.authorizeAPI(r); err != nil {
		a.writeJSON(w, r, 0, nil, err)
		return true
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, filename, stat.ModTime(), f)
	return true
}

// compressibleAsset melaporkan apakah tipe berkas layak dikompresi.
// Format yang sudah terkompresi (gambar raster, zip, font woff2, video)
// sengaja tidak termasuk.
func compressibleAsset(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".mjs", ".css", ".html", ".htm", ".svg", ".json", ".webmanifest", ".txt", ".xml", ".map":
		return true
	}
	return false
}

// gzippedAsset mengembalikan hasil gzip aset tertanam, dihitung sekali
// lalu disimpan di cache (aset tertanam tidak berubah selama proses).
func (a *App) gzippedAsset(name string, raw []byte) []byte {
	if v, ok := a.gzipCache.Load(name); ok {
		return v.([]byte)
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	gz := buf.Bytes()
	a.gzipCache.Store(name, gz)
	return gz
}

// brotliedAsset mengembalikan hasil brotli aset tertanam (level
// terbaik; aset statis dikompresi sekali lalu di-cache).
func (a *App) brotliedAsset(name string, raw []byte) []byte {
	if v, ok := a.brotliCache.Load(name); ok {
		return v.([]byte)
	}
	var buf bytes.Buffer
	bw := brotli.NewWriterLevel(&buf, brotli.BestCompression)
	_, _ = bw.Write(raw)
	_ = bw.Close()
	br := buf.Bytes()
	a.brotliCache.Store(name, br)
	return br
}
func contentETag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}
func matchETag(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == etag {
			return true
		}
	}
	return false
}

// serveEmbedded melayani aset frontend tertanam (index.html dan isi
// build/) dengan kompresi brotli/gzip — hanya bila klien menerima,
// tipe kompresibel, ukuran >1 KB, dan tanpa header Range — plus ETag
// agar revalidasi murah (304). Jalur tanpa kompresi memakai
// http.ServeContent sehingga Range/HEAD/precondition tetap benar.
func (a *App) serveEmbedded(w http.ResponseWriter, r *http.Request, name string, raw []byte) {
	w.Header().Add("Vary", "Accept-Encoding")
	encoding := negotiateEncoding(r)
	if compressibleAsset(name) && len(raw) > 1024 && r.Header.Get("Range") == "" && encoding != "" {
		var compressed []byte
		if encoding == "br" {
			compressed = a.brotliedAsset(name, raw)
		} else {
			compressed = a.gzippedAsset(name, raw)
		}
		etag := contentETag(compressed)
		w.Header().Set("ETag", etag)
		if matchETag(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if w.Header().Get("Content-Type") == "" {
			if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); ct != "" {
				w.Header().Set("Content-Type", ct)
			} else {
				w.Header().Set("Content-Type", http.DetectContentType(raw))
			}
		}
		w.Header().Set("Content-Encoding", encoding)
		w.Header().Set("Content-Length", strconv.Itoa(len(compressed)))
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write(compressed)
		return
	}
	w.Header().Set("ETag", contentETag(raw))
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(raw))
}
