package musehood

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// allowPublicLookup membuat checkPublicURL lolos untuk server tes lokal.
func allowPublicLookup(t *testing.T) {
	t.Helper()
	old := lookupIP
	lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	t.Cleanup(func() { lookupIP = old })
}

func writeSandboxPNG(t *testing.T, app *App, name string) {
	t.Helper()
	if err := os.MkdirAll(app.sandboxDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.White)
	f, err := os.Create(filepath.Join(app.sandboxDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordGen(t *testing.T) {
	out := toolPasswordGen("")
	if !strings.HasPrefix(out, "Password: ") || len(strings.TrimPrefix(out, "Password: ")) != 16 {
		t.Fatalf("password bawaan = %q", out)
	}
	out = toolPasswordGen("24 nosymbol")
	pw := strings.TrimPrefix(out, "Password: ")
	if len(pw) != 24 || strings.ContainsAny(pw, "!@#$%^&*") {
		t.Fatalf("password nosymbol = %q", out)
	}
	if !strings.ContainsAny(pw, "0123456789") || !strings.ContainsAny(pw, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		t.Fatalf("password harus memuat digit + huruf besar: %q", pw)
	}
	if got := len(strings.TrimPrefix(toolPasswordGen("2"), "Password: ")); got != 8 {
		t.Fatalf("panjang minimum harus 8, dapat %d", got)
	}
}

func TestTranslateText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("langpair") != "id|en" {
			t.Errorf("langpair = %q", r.URL.Query().Get("langpair"))
		}
		io.WriteString(w, `{"responseData":{"translatedText":"good morning"},"responseStatus":200}`)
	}))
	defer server.Close()
	old := translateAPIURL
	translateAPIURL = server.URL
	defer func() { translateAPIURL = old }()

	app := &App{dir: t.TempDir()}
	if out := app.toolTranslateText(context.Background(), settings{}, seat{Code: "M01"}, "id>en\nselamat pagi"); out != "good morning" {
		t.Fatalf("translate = %q", out)
	}
	if out := app.toolTranslateText(context.Background(), settings{}, seat{Code: "M01"}, "selamat pagi"); !strings.Contains(out, "Error") {
		t.Fatalf("tanpa pasangan bahasa harus error: %q", out)
	}
}

// translateGatewayMock adalah gateway palsu yang menjawab terjemahan tetap.
func translateGatewayMock(t *testing.T, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"`+reply+`"}}]}`)
	}))
}

func TestTranslateTextFallbackGateway(t *testing.T) {
	gateway := translateGatewayMock(t, "good morning")
	defer gateway.Close()
	model := "model-uji"
	s := seat{Code: "M01", Name: "Plamo", Provider: "gateway", Model: &model}
	cfg := settings{BaseURL: gateway.URL, APIKey: "kunci", GatewayProtocol: "openai"}

	cases := map[string]http.HandlerFunc{
		"quota habis (200 berisi peringatan)": func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"responseData":{"translatedText":"MYMEMORY WARNING: YOU USED ALL AVAILABLE FREE TRANSLATIONS FOR TODAY."},"responseStatus":200}`)
		},
		"HTTP 429": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"error":"rate limited"}`)
		},
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			old := translateAPIURL
			translateAPIURL = server.URL
			defer func() { translateAPIURL = old }()

			app := &App{dir: t.TempDir(), client: &http.Client{Timeout: 10 * time.Second}}
			out := app.toolTranslateText(context.Background(), cfg, s, "id>en\nselamat pagi")
			if !strings.Contains(out, "good morning") {
				t.Fatalf("fallback gateway harus menerjemahkan: %q", out)
			}
			if !strings.Contains(out, "model kursi") {
				t.Fatalf("hasil fallback harus berpenanda model kursi: %q", out)
			}
			if strings.Contains(out, "MYMEMORY WARNING") {
				t.Fatalf("peringatan kuota tidak boleh lolos sebagai terjemahan: %q", out)
			}
		})
	}
}

func TestTranslateTextAllFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	old := translateAPIURL
	translateAPIURL = server.URL
	defer func() { translateAPIURL = old }()

	app := &App{dir: t.TempDir()}
	out := app.toolTranslateText(context.Background(), settings{}, seat{Code: "M01", Name: "Plamo"}, "id>en\nselamat pagi")
	if !strings.Contains(out, "Error") || !strings.Contains(out, "MyMemory") {
		t.Fatalf("semua jalur gagal harus error menyebut layanan: %q", out)
	}
}

func TestCurrencyConvert(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"amount":100,"base":"USD","date":"2026-11-27","rates":{"IDR":1666500}}`)
	}))
	defer server.Close()
	old := currencyAPIURL
	currencyAPIURL = server.URL
	defer func() { currencyAPIURL = old }()

	app := &App{dir: t.TempDir()}
	out := app.toolCurrencyConvert(context.Background(), "100 USD IDR")
	if !strings.Contains(out, "100 USD = 1666500 IDR") || !strings.Contains(out, "2026-11-27") {
		t.Fatalf("currency = %q", out)
	}
	if out := app.toolCurrencyConvert(context.Background(), "USD"); !strings.Contains(out, "Error") {
		t.Fatalf("format salah harus error: %q", out)
	}
}

func TestRSSFeed(t *testing.T) {
	allowPublicLookup(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "atom") {
			io.WriteString(w, `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>Contoh</title><entry><title>Entri Atom</title><link href="https://example.com/a"/><updated>2026-11-27T00:00:00Z</updated></entry></feed>`)
			return
		}
		io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Contoh</title><item><title>Berita Satu</title><link>https://example.com/1</link><pubDate>Fri, 27 Nov 2026 00:00:00 GMT</pubDate></item><item><title>Berita Dua</title><link>https://example.com/2</link></item></channel></rss>`)
	}))
	defer server.Close()

	app := &App{dir: t.TempDir()}
	out := app.toolRSSFeed(context.Background(), server.URL+"/feed.xml")
	if !strings.Contains(out, "Berita Satu") || !strings.Contains(out, "Berita Dua") {
		t.Fatalf("rss = %q", out)
	}
	out = app.toolRSSFeed(context.Background(), server.URL+"/atom.xml\n1")
	if !strings.Contains(out, "Entri Atom") {
		t.Fatalf("atom = %q", out)
	}
	if out := app.toolRSSFeed(context.Background(), "http://127.0.0.1/feed"); !strings.Contains(out, "Error") {
		t.Fatalf("localhost harus ditolak: %q", out)
	}
}

func TestQRCode(t *testing.T) {
	pngBytes, _ := base64PNG()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("data") != "https://example.com" {
			t.Errorf("data QR = %q", r.URL.Query().Get("data"))
		}
		w.Write(pngBytes)
	}))
	defer server.Close()
	old := qrAPIURL
	qrAPIURL = server.URL + "/"
	defer func() { qrAPIURL = old }()

	app := &App{dir: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(app.dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	msg, imageURL := app.toolQRCode(context.Background(), "https://example.com")
	if !strings.Contains(msg, "berhasil") || !strings.HasPrefix(imageURL, "/images/") {
		t.Fatalf("qr = %q %q", msg, imageURL)
	}
	if _, err := os.Stat(filepath.Join(app.dir, strings.TrimPrefix(imageURL, "/"))); err != nil {
		t.Fatalf("file QR tidak ada: %v", err)
	}
	if msg, _ := app.toolQRCode(context.Background(), ""); !strings.Contains(msg, "Error") {
		t.Fatalf("teks kosong harus error: %q", msg)
	}
}

func base64PNG() ([]byte, error) {
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82"), nil
}

func TestYouTubeTranscript(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><script>var ytInitialPlayerResponse = {"captions":{"playerCaptionsTracklistRenderer":{"captionTracks":[{"baseUrl":"`+server.URL+`/timedtext?v=abc","languageCode":"en"},{"baseUrl":"`+server.URL+`/timedtext?v=id","languageCode":"id"}]}}};</script></html>`)
	})
	mux.HandleFunc("/timedtext", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><transcript><text start="0" dur="2">Halo &amp; selamat</text><text start="2" dur="2">datang</text></transcript>`)
	})
	old := youtubeBaseURL
	youtubeBaseURL = server.URL
	defer func() { youtubeBaseURL = old }()

	app := &App{dir: t.TempDir()}
	out := app.toolYouTubeTranscript(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if out != "Halo & selamat datang" {
		t.Fatalf("transkrip = %q", out)
	}
	if out := app.toolYouTubeTranscript(context.Background(), "bukan url"); !strings.Contains(out, "Error") {
		t.Fatalf("input salah harus error: %q", out)
	}
}

// fakeYtDlp menulis skrip yt-dlp palsu; perilaku diatur FAKE_YTDLP_MODE.
func fakeYtDlp(t *testing.T, mode string) {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out="$a"; fi
  prev="$a"
done
case "` + mode + `" in
  ok)
    file=$(echo "$out" | sed 's/%(ext)s/en.srv1/')
    printf '<?xml version="1.0"?><transcript><text start="0" dur="2">Halo dari yt-dlp</text></transcript>' > "$file"
    echo "[info] Writing video subtitles to: $file"
    ;;
  none)
    echo "aqz-KE-bpKQ has no automatic captions" >&2
    echo "aqz-KE-bpKQ has no subtitles" >&2
    ;;
  bot)
    echo "ERROR: [youtube] Sign in to confirm you're not a bot" >&2
    exit 1
    ;;
  ratelimit)
    echo "ERROR: Unable to download video subtitles for 'id': HTTP Error 429: Too Many Requests" >&2
    exit 1
    ;;
esac
`
	path := filepath.Join(dir, "yt-dlp")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := ytDlpPathOverride
	ytDlpPathOverride = path
	t.Cleanup(func() { ytDlpPathOverride = old })
}

func youtubeNoCaptionServer(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><script>var ytInitialPlayerResponse = {"playabilityStatus":{"status":"OK"}};</script></html>`)
	}))
	t.Cleanup(server.Close)
	old := youtubeBaseURL
	youtubeBaseURL = server.URL
	t.Cleanup(func() { youtubeBaseURL = old })
}

func TestYouTubeTranscriptYtDlpFallback(t *testing.T) {
	youtubeNoCaptionServer(t)
	fakeYtDlp(t, "ok")
	app := &App{dir: t.TempDir()}
	out := app.toolYouTubeTranscript(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if out != "Halo dari yt-dlp" {
		t.Fatalf("fallback yt-dlp harus mengembalikan transkrip: %q", out)
	}
}

func TestYouTubeTranscriptNoCaptionsHonest(t *testing.T) {
	youtubeNoCaptionServer(t)
	fakeYtDlp(t, "none")
	app := &App{dir: t.TempDir()}
	out := app.toolYouTubeTranscript(context.Background(), "https://www.youtube.com/watch?v=aqz-KE-bpKQ")
	if !strings.Contains(out, "tidak memiliki caption") {
		t.Fatalf("video tanpa caption harus dinyatakan apa adanya: %q", out)
	}
}

func TestYouTubeTranscriptBotRejectedHonest(t *testing.T) {
	youtubeNoCaptionServer(t)
	fakeYtDlp(t, "bot")
	app := &App{dir: t.TempDir()}
	out := app.toolYouTubeTranscript(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if !strings.Contains(out, "menolak") {
		t.Fatalf("penolakan bot harus dibedakan dari tanpa caption: %q", out)
	}
	if strings.Contains(out, "tidak memiliki caption") {
		t.Fatalf("penolakan bot tidak boleh diklaim tanpa caption: %q", out)
	}
}

func TestYouTubeTranscriptRateLimitHonest(t *testing.T) {
	youtubeNoCaptionServer(t)
	fakeYtDlp(t, "ratelimit")
	app := &App{dir: t.TempDir()}
	out := app.toolYouTubeTranscript(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if !strings.Contains(out, "menolak") {
		t.Fatalf("HTTP 429 dari YouTube harus dilaporkan sebagai penolakan, bukan kegagalan umum: %q", out)
	}
	if strings.Contains(out, "tidak memiliki caption") {
		t.Fatalf("HTTP 429 tidak boleh diklaim tanpa caption: %q", out)
	}
}

func TestHTTPPostApproval(t *testing.T) {
	allowPublicLookup(t)
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	app := &App{dir: t.TempDir()}
	s := seat{Code: "M01", Name: "Plamo"}
	// JSON tidak valid ditolak sebelum persetujuan.
	if out := app.toolHTTPPost(context.Background(), s, server.URL+"\nbukan json"); !strings.Contains(out, "Error") {
		t.Fatalf("JSON invalid harus error: %q", out)
	}
	done := make(chan string, 1)
	go func() { done <- app.toolHTTPPost(context.Background(), s, server.URL+"/hook\n{\"halo\":1}") }()
	deadline := time.Now().Add(10 * time.Second)
	for len(app.pendingApprovals()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("persetujuan tidak muncul")
		}
		time.Sleep(20 * time.Millisecond)
	}
	pending := app.pendingApprovals()[0]
	if pending.Kind != "http" || !strings.Contains(pending.Detail, "POST ") {
		t.Fatalf("approval = %+v", pending)
	}
	app.decideApproval(pending.ID, true)
	out := <-done
	if !strings.Contains(out, "HTTP 200") || !strings.Contains(out, `"ok":true`) {
		t.Fatalf("http_post = %q", out)
	}
	if gotBody != `{"halo":1}` {
		t.Fatalf("body terkirim = %q", gotBody)
	}
}

func TestOCRImage(t *testing.T) {
	app := &App{dir: t.TempDir()}
	if out := app.toolOCRImage(context.Background(), "tidak-ada.png"); !strings.Contains(out, "Error") {
		t.Fatalf("file hilang harus error: %q", out)
	}
	writeSandboxPNG(t, app, "kosong.png")
	out := app.toolOCRImage(context.Background(), "kosong.png")
	if _, err := exec.LookPath("tesseract"); err != nil {
		if !strings.Contains(out, "tidak terpasang") {
			t.Fatalf("tanpa tesseract harus jelas: %q", out)
		}
		return
	}
	if strings.HasPrefix(out, "Error:") {
		t.Fatalf("OCR gambar kosong tidak boleh error: %q", out)
	}
}

func TestTextToSpeech(t *testing.T) {
	app := &App{dir: t.TempDir()}
	if out := app.toolTextToSpeech(context.Background(), "lang=xx-!;rm\nHalo"); !strings.Contains(out, "Error") {
		t.Fatalf("kode bahasa jahat harus error: %q", out)
	}
	out := app.toolTextToSpeech(context.Background(), "lang=id\nHalo Arman, ini tes.")
	if _, err := exec.LookPath("espeak-ng"); err != nil {
		if !strings.Contains(out, "tidak terpasang") {
			t.Fatalf("tanpa espeak-ng harus jelas: %q", out)
		}
		return
	}
	if !strings.Contains(out, "Audio tersimpan") {
		t.Fatalf("tts = %q", out)
	}
	entries, _ := os.ReadDir(app.sandboxDir())
	found := false
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".wav") {
			raw, _ := os.ReadFile(filepath.Join(app.sandboxDir(), e.Name()))
			if len(raw) > 12 && string(raw[:4]) == "RIFF" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("file WAV RIFF tidak ditemukan")
	}
}

func TestImageCaption(t *testing.T) {
	var sawImage bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) > 0 && strings.Contains(string(body.Messages[0].Content), "image_url") {
			sawImage = true
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"Gambar putih polos."}}]}`)
	}))
	defer server.Close()

	app := &App{dir: t.TempDir(), client: &http.Client{Timeout: 10 * time.Second}}
	writeSandboxPNG(t, app, "putih.png")
	model := "vision-model"
	s := seat{Code: "M01", Name: "Plamo", Model: &model}
	cfg := settings{BaseURL: server.URL, APIKey: "kunci", GatewayProtocol: "openai"}
	out := app.toolImageCaption(context.Background(), cfg, s, "putih.png")
	if out != "Gambar putih polos." || !sawImage {
		t.Fatalf("caption = %q sawImage=%v", out, sawImage)
	}
	if out := app.toolImageCaption(context.Background(), cfg, seat{Code: "M01", Name: "Plamo"}, "putih.png"); !strings.Contains(out, "belum diisi") {
		t.Fatalf("tanpa model harus error jelas: %q", out)
	}
}

func TestNewToolsRegistered(t *testing.T) {
	names := []string{"translate_text", "ocr_image", "image_caption", "qr_code", "rss_feed",
		"youtube_transcript", "currency_convert", "text_to_speech", "http_post", "password_gen"}
	for _, name := range names {
		if !builtinToolNames[name] {
			t.Fatalf("tool %s belum terdaftar di builtinToolNames", name)
		}
		if !strings.Contains(toolInstructions, "- "+name+":") {
			t.Fatalf("tool %s belum ada di instruksi", name)
		}
	}
	app := &App{dir: t.TempDir()}
	out, _ := app.runTool(context.Background(), settings{}, seat{Code: "M01"}, "password_gen", "12", true)
	if !strings.HasPrefix(out, "Password: ") {
		t.Fatalf("dispatch password_gen = %q", out)
	}
}
