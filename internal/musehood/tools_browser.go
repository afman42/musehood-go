package musehood

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// --- Tool browser headless (Chromium CLI, server-side) ---
//
// browser_open me-render halaman dengan Chromium headless lalu
// mengembalikan teks DOM hasil render (termasuk konten yang dibangun
// JavaScript); browser_screenshot mengambil PNG halaman ter-render;
// browser_links mendaftar tautan dari DOM ter-render. Semua melewati
// penjaga SSRF checkPublicURL. Klik/form/Lighthouse tidak didukung
// (membutuhkan protokol CDP interaktif) — batas jujur yang dicatat di
// README. Bila Chromium tidak ditemukan, tool mengembalikan error
// jelas berbahasa Indonesia (degradasi anggun seperti ocr_image).

const browserTimeout = 45 * time.Second
const maxBrowserLinks = 50

// chromiumProxyArgs mengembalikan argumen --proxy-server dari variabel
// lingkungan proxy bila ada (egress VM hanya lewat proxy; Chromium
// tidak membaca variabel lingkungan proxy sendiri). Bila proxy butuh
// kredensial, Chromium diarahkan ke proxy penerus lokal
// (localForwardProxy) yang menambahkan Proxy-Authorization: Chromium
// menolak URL proxy ber-userinfo (ERR_NO_SUPPORTED_PROXIES) dan tidak
// punya cara CLI lain untuk kredensial proxy.
func chromiumProxyArgs() []string {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			if u, err := url.Parse(value); err == nil && u.Host != "" {
				if u.User != nil {
					if addr := localForwardProxy(u); addr != "" {
						return []string{"--proxy-server=http://" + addr}
					}
				}
				scheme := u.Scheme
				if scheme == "" {
					scheme = "http"
				}
				return []string{"--proxy-server=" + scheme + "://" + u.Host}
			}
			return []string{"--proxy-server=" + value}
		}
	}
	return nil
}

var (
	localProxyOnce sync.Once
	localProxyAddr string
)

// localForwardProxy menjalankan proxy HTTP lokal sekali (127.0.0.1:0)
// yang meneruskan CONNECT + request HTTP polos ke proxy egress dengan
// header Proxy-Authorization dari userinfo URL proxy. Mengembalikan
// alamat lokal, atau "" bila gagal.
func localForwardProxy(upstream *url.URL) string {
	localProxyOnce.Do(func() {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
		localProxyAddr = listener.Addr().String()
		upstreamHost := upstream.Host
		auth := ""
		if upstream.User != nil {
			pass, _ := upstream.User.Password()
			auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(upstream.User.Username()+":"+pass))
		}
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				go forwardProxyConn(conn, upstreamHost, auth)
			}
		}()
	})
	return localProxyAddr
}

// forwardProxyConn meneruskan satu koneksi proxy lokal ke proxy egress.
func forwardProxyConn(client net.Conn, upstreamHost, auth string) {
	defer client.Close()
	reader := bufio.NewReader(client)
	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	upstream, err := net.DialTimeout("tcp", upstreamHost, 15*time.Second)
	if err != nil {
		return
	}
	defer upstream.Close()
	if req.Method == http.MethodConnect {
		fmt.Fprintf(upstream, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", req.Host, req.Host)
		if auth != "" {
			fmt.Fprintf(upstream, "Proxy-Authorization: %s\r\n", auth)
		}
		fmt.Fprintf(upstream, "\r\n")
		uresp, err := http.ReadResponse(bufio.NewReader(upstream), req)
		if err != nil || uresp.StatusCode != 200 {
			_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
			return
		}
		_, _ = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		go func() { _, _ = io.Copy(upstream, reader) }()
		_, _ = io.Copy(client, upstream)
		return
	}
	// HTTP polos: tulis ulang request dengan URI absolut + auth.
	req.RequestURI = req.URL.String()
	if auth != "" {
		req.Header.Set("Proxy-Authorization", auth)
	}
	if err := req.Write(upstream); err != nil {
		return
	}
	go func() { _, _ = io.Copy(upstream, reader) }()
	_, _ = io.Copy(client, upstream)
}

// proxyCredentials mengambil user/pass dari variabel lingkungan proxy
// untuk autentikasi proxy Chromium via CDP. Kosong bila proxy tidak
// memakai kredensial.
func proxyCredentials() (user, pass string) {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			if u, err := url.Parse(value); err == nil && u.User != nil {
				p, _ := u.User.Password()
				return u.User.Username(), p
			}
			return "", ""
		}
	}
	return "", ""
}

func chromiumBaseArgs() []string {
	args := []string{
		"--headless=new", "--disable-gpu", "--no-sandbox",
		"--ignore-certificate-errors", "--disable-dev-shm-usage",
		"--window-size=1280,800", "--virtual-time-budget=8000",
	}
	return append(args, chromiumProxyArgs()...)
}

// browserDumpDOM menjalankan Chromium headless dan mengembalikan DOM
// hasil render. Dipisah dari tool agar dapat diuji dengan URL lokal
// (data:/file:) tanpa melemahkan penjaga SSRF pada jalur tool.
func (a *App) browserDumpDOM(ctx context.Context, rawURL string) (string, error) {
	chrome := findChromium()
	if chrome == "" {
		return "", fmt.Errorf("chromium tidak ditemukan")
	}
	// Jalur CDP dulu: bisa autentikasi proxy egress (Fetch.authRequired)
	// yang tidak bisa dilakukan one-shot --dump-dom.
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		if browser, err := startCDPBrowser(); err == nil {
			if target, err := browser.tabForURL(rawURL); err == nil {
				if value, err := browser.evaluate(target, rawURL, "document.documentElement.outerHTML"); err == nil {
					if html, ok := value.(string); ok && html != "" {
						return html, nil
					}
				}
			}
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, browserTimeout)
	defer cancel()
	args := append(chromiumBaseArgs(), "--dump-dom", rawURL)
	cmd := exec.CommandContext(runCtx, chrome, args...)
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (a *App) toolBrowserOpen(ctx context.Context, arg string) string {
	raw := strings.TrimSpace(arg)
	if err := checkPublicURL(ctx, raw); err != nil {
		return "Error: " + err.Error()
	}
	if findChromium() == "" {
		return chromiumMissingError
	}
	dom, err := a.browserDumpDOM(ctx, raw)
	if err != nil {
		return "Error: gagal me-render halaman dengan Chromium: " + err.Error()
	}
	text := htmlToText(dom)
	if text == "" {
		return "Halaman ter-render tanpa teks yang terbaca."
	}
	return truncateToolResult(text)
}

func (a *App) toolBrowserScreenshot(ctx context.Context, arg string) (string, string) {
	raw := strings.TrimSpace(arg)
	if err := checkPublicURL(ctx, raw); err != nil {
		return "Error: " + err.Error(), ""
	}
	if findChromium() == "" {
		return chromiumMissingError, ""
	}
	// Jalur CDP dulu: satu-satunya jalur yang bisa autentikasi proxy
	// egress (Fetch.authRequired). Fallback one-shot --screenshot bila
	// CDP tidak tersedia.
	if browser, err := startCDPBrowser(); err == nil {
		if target, err := browser.tabForURL(raw); err == nil {
			if rawImage, err := browser.captureScreenshot(target, raw, false); err == nil {
				imageURL, err := a.saveImage(rawImage, "images")
				if err != nil {
					return "Error: " + err.Error(), ""
				}
				return "Screenshot halaman ter-render " + raw + " terlampir pada balasan.", imageURL
			}
		}
	}
	chrome := findChromium()
	dir := a.sandboxDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "Error: folder kerja tidak tersedia.", ""
	}
	shotPath := filepath.Join(dir, "browser-"+uuid()+".png")
	runCtx, cancel := context.WithTimeout(ctx, browserTimeout)
	defer cancel()
	args := append(chromiumBaseArgs(), "--screenshot="+shotPath, raw)
	cmd := exec.CommandContext(runCtx, chrome, args...)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return truncateToolResult("Error: screenshot browser gagal: " + strings.TrimSpace(string(out))), ""
	}
	rawImage, err := os.ReadFile(shotPath)
	if err != nil {
		return "Error: file screenshot tidak terbentuk.", ""
	}
	defer os.Remove(shotPath)
	imageURL, err := a.saveImage(rawImage, "images")
	if err != nil {
		return "Error: " + err.Error(), ""
	}
	return "Screenshot halaman ter-render " + raw + " terlampir pada balasan.", imageURL
}

var anchorPattern = regexp.MustCompile(`(?is)<a\s[^>]*href\s*=\s*["']([^"']+)["'][^>]*>(.*?)</a>`)

// extractLinks mendaftar tautan dari HTML/DOM: "teks → URL absolut".
func extractLinks(dom, base string) []string {
	baseURL, _ := url.Parse(base)
	seen := map[string]bool{}
	var lines []string
	for _, match := range anchorPattern.FindAllStringSubmatch(dom, -1) {
		href := html.UnescapeString(strings.TrimSpace(match[1]))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "javascript:") || strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "tel:") {
			continue
		}
		absolute := href
		if baseURL != nil {
			if resolved, err := baseURL.Parse(href); err == nil {
				absolute = resolved.String()
			}
		}
		if seen[absolute] {
			continue
		}
		seen[absolute] = true
		text := strings.TrimSpace(htmlToText(match[2]))
		if text == "" {
			text = "(tanpa teks)"
		}
		lines = append(lines, fmt.Sprintf("%s → %s", truncateRunes(text, 80), absolute))
		if len(lines) >= maxBrowserLinks {
			break
		}
	}
	return lines
}

func (a *App) toolBrowserLinks(ctx context.Context, arg string) string {
	raw := strings.TrimSpace(arg)
	if err := checkPublicURL(ctx, raw); err != nil {
		return "Error: " + err.Error()
	}
	if findChromium() == "" {
		return chromiumMissingError
	}
	dom, err := a.browserDumpDOM(ctx, raw)
	if err != nil {
		return "Error: gagal me-render halaman dengan Chromium: " + err.Error()
	}
	lines := extractLinks(dom, raw)
	if len(lines) == 0 {
		return "Tidak ada tautan ditemukan pada halaman ter-render."
	}
	return truncateToolResult(strings.Join(lines, "\n"))
}
