package musehood

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// generateImage adalah jalur pipeline gambar engine: satu percobaan
// gateway dengan error mentah, agar fallback antrean Muse tetap bekerja.
func (a *App) generateImage(ctx context.Context, cfg settings, s seat, prompt string) (string, error) {
	start := time.Now()
	image, _, err := a.generateImageGatewayAttempt(ctx, cfg, s, prompt)
	model := ""
	if s.Model != nil {
		model = *s.Model
	}
	a.recordStat(s, cfg, model, err == nil, time.Since(start), 0, 0)
	return image, err
}

// pollinationsImageURL adalah layanan gambar gratis tanpa kunci (fallback
// terakhir bila tidak ada provider gambar yang bisa). Variabel agar tes
// dapat menggantinya dengan server lokal.
var pollinationsImageURL = "https://image.pollinations.ai/prompt/"

var pollinationsClient = &http.Client{Timeout: 90 * time.Second}

// pollinationsRetryDelay adalah jeda dasar antarpercobaan Pollinations
// (dikalikan nomor percobaan); var agar tes bisa mempercepat.
var pollinationsRetryDelay = 5 * time.Second

// generateImageWithSource membuat gambar untuk tool generate_image:
// provider gambar terpisah dari Pengaturan (bila diisi) atau provider
// kursi, lalu layanan gratis Pollinations. Nilai kedua menyebut sumber.
func (a *App) generateImageWithSource(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	start := time.Now()
	image, source, err := a.generateImageInner(ctx, cfg, s, prompt)
	model := ""
	if s.Model != nil {
		model = *s.Model
	}
	a.recordStat(s, cfg, model, err == nil, time.Since(start), 0, 0)
	return image, source, err
}

// generateImageGatewayAttempt mencoba satu jalur gateway: provider gambar
// terpisah bila diatur, selain itu provider kursi. Error dikembalikan apa
// adanya (jalur pipeline gambar engine bergantung pada error mentah ini
// untuk fallback antrean Muse).
func (a *App) generateImageGatewayAttempt(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	if cfg.ImageProviderID != "" {
		p := a.data.findProvider(cfg.ImageProviderID)
		if p == nil {
			return "", "", problem(400, "Provider gambar "+cfg.ImageProviderID+" tidak ditemukan di Pengaturan.")
		}
		if strings.TrimSpace(cfg.ImageModel) == "" {
			return "", "", problem(400, "Model gambar untuk provider "+p.Name+" belum diisi di Pengaturan.")
		}
		pcfg := a.data.providerConfig(cfg, *p)
		image, err := a.generateImageViaGateway(ctx, pcfg, cfg.ImageModel, prompt)
		return image, "provider gambar " + p.Name + " (" + cfg.ImageModel + ")", err
	}
	if protocolOf(cfg) != protoOpenAI {
		return "", "", problem(400, "Pembuatan gambar gateway hanya didukung protokol openai. Gunakan jalur gambar pekerja Muse.")
	}
	if s.Model == nil || *s.Model == "" {
		return "", "", problem(400, fmt.Sprintf("Model gambar %s (%s) belum diisi di Pengaturan.", s.Name, s.Code))
	}
	name := cfg.ProviderName
	if name == "" {
		name = "provider kursi"
	}
	image, err := a.generateImageViaGateway(ctx, cfg, *s.Model, prompt)
	return image, name + " (" + *s.Model + ")", err
}

func (a *App) generateImageInner(ctx context.Context, cfg settings, s seat, prompt string) (string, string, error) {
	image, source, err := a.generateImageGatewayAttempt(ctx, cfg, s, prompt)
	if err == nil {
		return image, source, nil
	}
	tried := []string{source + ": " + err.Error()}
	if source == "" {
		tried = []string{err.Error()}
	}
	if image, perr := a.generateImagePollinations(ctx, prompt); perr == nil {
		return image, "layanan gambar gratis Pollinations", nil
	} else {
		tried = append(tried, "Pollinations: "+perr.Error())
	}
	return "", "", problem(502, "Pembuatan gambar gagal. Dicoba: "+strings.Join(tried, "; ")+". Atur provider/model gambar di Pengaturan, atau aktifkan image generation pada provider (mis. grup xingchiapi).")
}

// generateImageViaGateway memanggil endpoint images/generations satu provider.
func (a *App) generateImageViaGateway(ctx context.Context, cfg settings, model, prompt string) (string, error) {
	if protocolOf(cfg) != protoOpenAI {
		return "", problem(400, "Pembuatan gambar gateway hanya didukung protokol openai.")
	}
	raw, err := a.gateway(ctx, cfg, "images/generations", map[string]any{"model": model, "prompt": prompt, "n": 1, "size": "1024x1024"})
	if err != nil {
		return "", err
	}
	var obj any
	if json.Unmarshal(raw, &obj) != nil {
		return "", problem(502, "HTTP 200: Respons gambar bukan JSON. "+string(raw))
	}
	image := first(field(obj, "data"))
	if data, ok := field(image, "b64_json").(string); ok && data != "" {
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return "", problem(502, "HTTP 200: Gambar Base64 gateway tidak valid.")
		}
		return a.saveImage(decoded, "images")
	}
	if url, ok := field(image, "url").(string); ok && url != "" {
		return a.resolveImage(ctx, url)
	}
	return "", problem(502, "HTTP 200: Respons gateway tidak memuat gambar. "+string(raw))
}

// generateImagePollinations mengambil gambar dari layanan gratis Pollinations.
// Layanan ini sesekali menjawab 402/429/503 saat antrean penuh, jadi
// percobaan diulang sampai 3 kali dengan jeda.
func (a *App) generateImagePollinations(ctx context.Context, prompt string) (string, error) {
	target := pollinationsImageURL + url.PathEscape(prompt) + "?width=1024&height=1024&nologo=true"
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * pollinationsRetryDelay):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", browserUserAgent)
		resp, err := pollinationsClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, imageLimit+1))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		return a.saveImage(raw, "images")
	}
	return "", lastErr
}

// applyImageSettingsPatch menerapkan patch provider/model gambar dari
// updateSettingsLocked (dipindah dari store.go agar ratchet baris terjaga).
func applyImageSettingsPatch(next *data, providerID, model *string) error {
	if providerID != nil {
		id := strings.TrimSpace(*providerID)
		if id != "" && next.findProvider(id) == nil {
			return problem(400, "Provider gambar tidak dikenal.")
		}
		next.Settings.ImageProviderID = id
	}
	if model != nil {
		next.Settings.ImageModel = strings.TrimSpace(*model)
	}
	return nil
}
