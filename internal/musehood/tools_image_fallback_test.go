package musehood

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func imageTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &App{dir: dir, client: &http.Client{Timeout: 10 * time.Second}}
}

func TestGenerateImageFallbackPollinations(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"code":"not_found","message":"route unknown"}}`)
	}))
	defer gateway.Close()
	pngBytes := testPNGBytes(t)
	pollinations := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(pngBytes)
	}))
	defer pollinations.Close()
	old := pollinationsImageURL
	pollinationsImageURL = pollinations.URL + "/prompt/"
	defer func() { pollinationsImageURL = old }()

	app := imageTestApp(t)
	model := "model-chat"
	s := seat{Code: "M01", Name: "Plamo", Provider: "gateway", Model: &model}
	cfg := settings{BaseURL: gateway.URL, APIKey: "kunci", GatewayProtocol: "openai", ProviderName: "rs-uji"}
	text, image := app.toolGenerateImage(context.Background(), cfg, s, "kucing oranye")
	if !strings.HasPrefix(image, "/images/") || !strings.HasSuffix(image, ".png") {
		t.Fatalf("fallback pollinations harus menghasilkan gambar: text=%q image=%q", text, image)
	}
	if !strings.Contains(text, "Pollinations") {
		t.Fatalf("hasil fallback harus menyebut sumbernya: %q", text)
	}
}

func TestGenerateImagePollinationsRetry(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"code":"not_found","message":"route unknown"}}`)
	}))
	defer gateway.Close()
	pngBytes := testPNGBytes(t)
	attempts := 0
	pollinations := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(pngBytes)
	}))
	defer pollinations.Close()
	old := pollinationsImageURL
	pollinationsImageURL = pollinations.URL + "/prompt/"
	defer func() { pollinationsImageURL = old }()
	oldDelay := pollinationsRetryDelay
	pollinationsRetryDelay = time.Millisecond
	defer func() { pollinationsRetryDelay = oldDelay }()

	app := imageTestApp(t)
	model := "model-chat"
	s := seat{Code: "M01", Name: "Plamo", Provider: "gateway", Model: &model}
	cfg := settings{BaseURL: gateway.URL, APIKey: "kunci", GatewayProtocol: "openai", ProviderName: "rs-uji"}
	text, image := app.toolGenerateImage(context.Background(), cfg, s, "kucing oranye")
	if attempts != 3 {
		t.Fatalf("Pollinations harus dicoba 3 kali, dapat %d", attempts)
	}
	if !strings.HasPrefix(image, "/images/") || !strings.Contains(text, "Pollinations") {
		t.Fatalf("percobaan ketiga harus menghasilkan gambar: text=%q image=%q", text, image)
	}
}

func TestGenerateImageUsesImageProviderSetting(t *testing.T) {
	pngBytes := testPNGBytes(t)
	var gotModel string
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		io.WriteString(w, `{"data":[{"b64_json":"`+base64.StdEncoding.EncodeToString(pngBytes)+`"}]}`)
	}))
	defer imageServer.Close()
	chatServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"message":"route unknown"}}`)
	}))
	defer chatServer.Close()

	app := imageTestApp(t)
	app.data.Providers = []gatewayProvider{
		{ID: "prov-img", Name: "gambar-uji", Alias: "img", BaseURL: imageServer.URL, APIKey: "kunci", Protocol: "openai"},
	}
	model := "model-chat"
	s := seat{Code: "M01", Name: "Plamo", Provider: "gateway", Model: &model}
	cfg := settings{BaseURL: chatServer.URL, APIKey: "kunci", GatewayProtocol: "openai", ProviderName: "rs-uji",
		ImageProviderID: "prov-img", ImageModel: "gpt-image-1"}
	text, image := app.toolGenerateImage(context.Background(), cfg, s, "kucing oranye")
	if !strings.HasPrefix(image, "/images/") {
		t.Fatalf("provider gambar terpisah harus dipakai: text=%q image=%q", text, image)
	}
	if gotModel != "gpt-image-1" {
		t.Fatalf("model gambar harus dari pengaturan, dapat %q", gotModel)
	}
}

func TestGenerateImageAllFailError(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"message":"route unknown"}}`)
	}))
	defer gateway.Close()
	pollinations := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer pollinations.Close()
	old := pollinationsImageURL
	pollinationsImageURL = pollinations.URL + "/prompt/"
	defer func() { pollinationsImageURL = old }()

	app := imageTestApp(t)
	model := "model-chat"
	s := seat{Code: "M01", Name: "Plamo", Provider: "gateway", Model: &model}
	cfg := settings{BaseURL: gateway.URL, APIKey: "kunci", GatewayProtocol: "openai", ProviderName: "rs-uji"}
	text, image := app.toolGenerateImage(context.Background(), cfg, s, "kucing oranye")
	if image != "" || !strings.Contains(text, "Error") {
		t.Fatalf("semua jalur gagal harus error tanpa gambar: text=%q image=%q", text, image)
	}
	if !strings.Contains(text, "rs-uji") || !strings.Contains(text, "Pengaturan") {
		t.Fatalf("error harus menyebut provider yang dicoba + saran Pengaturan: %q", text)
	}
}
