package musehood

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var toolHTTPClient = &http.Client{Timeout: 25 * time.Second, CheckRedirect: checkRedirectPublic}

// downloadHTTPClient dipakai unduhan file (batas lebih longgar); var agar
// tes dapat menggantinya dengan transport palsu.
var downloadHTTPClient = &http.Client{Timeout: 60 * time.Second, CheckRedirect: checkRedirectPublic}

func toolGet(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	resp, err := toolHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

var (
	scriptStylePattern = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	tagPattern         = regexp.MustCompile(`(?s)<[^>]+>`)
	spacePattern       = regexp.MustCompile(`[ \t]+`)
	blankLinePattern   = regexp.MustCompile(`\n{3,}`)
)

func htmlToText(raw string) string {
	text := scriptStylePattern.ReplaceAllString(raw, " ")
	text = tagPattern.ReplaceAllString(text, "\n")
	text = html.UnescapeString(text)
	text = spacePattern.ReplaceAllString(text, " ")
	text = blankLinePattern.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

// checkPublicURL menolak URL ke alamat privat/loopback (anti-SSRF).
// Catatan: permintaan keluar lewat proxy egress; pemeriksaan DNS di sini
// memblokir target privat yang jelas sebelum permintaan dibuat.
// lookupIP dapat diganti dalam tes agar jalur sukses tool jaringan bisa
// diuji dengan server lokal tanpa melemahkan penjaga SSRF di produksi.
var lookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

func checkPublicURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("URL harus http/https yang valid")
	}
	host := u.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") {
		return fmt.Errorf("host tidak valid")
	}
	ips, err := lookupIP(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("host tidak dapat dijangkau")
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return fmt.Errorf("alamat privat tidak diizinkan")
		}
	}
	return nil
}

// nonPublicPrefixes adalah rentang khusus yang tidak boleh dijangkau
// tool jaringan: bukan hanya privat RFC 1918, tetapi juga CGNAT
// (termasuk metadata cloud 100.100.100.200), 0.0.0.0/8, benchmarking,
// reserved, dokumentasi, dan padanan IPv6-nya. net.IP.IsPrivate dan
// netip.Addr.IsGlobalUnicast sama-sama meloloskan sebagian rentang ini.
var nonPublicPrefixes = func() []netip.Prefix {
	raw := []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
		"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
		"192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b:1::/48", "100::/64",
		"2001::/32", "2001:2::/48", "2001:db8::/32", "2001:20::/28",
		"fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	}
	prefixes := make([]netip.Prefix, 0, len(raw))
	for _, item := range raw {
		prefixes = append(prefixes, netip.MustParsePrefix(item))
	}
	return prefixes
}()

// isPublicIP melaporkan apakah ip alamat publik yang boleh dijangkau.
// IPv4 yang tertanam di NAT64 (64:ff9b::/96) dan 6to4 (2002::/16)
// diperiksa sebagai IPv4-nya, jadi 64:ff9b::7f00:1 tidak menyamar
// sebagai alamat publik padahal menunjuk 127.0.0.1.
func isPublicIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if addr.Is6() {
		bytes := addr.As16()
		switch {
		case bytes[0] == 0x00 && bytes[1] == 0x64 && bytes[2] == 0xff && bytes[3] == 0x9b:
			// NAT64 well-known prefix: 32 bit terakhir adalah IPv4.
			addr = netip.AddrFrom4([4]byte{bytes[12], bytes[13], bytes[14], bytes[15]})
		case bytes[0] == 0x20 && bytes[1] == 0x02:
			// 6to4: bit 16-48 adalah IPv4 relay/tujuan.
			addr = netip.AddrFrom4([4]byte{bytes[2], bytes[3], bytes[4], bytes[5]})
		}
	}
	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// checkRedirectPublic memvalidasi setiap hop redirect dengan penjaga
// SSRF yang sama seperti URL awal. Tanpa ini, URL publik yang
// me-redirect ke alamat privat (127.0.0.1, metadata cloud) lolos dari
// pemeriksaan awal karena klien HTTP mengikuti redirect secara diam-diam.
func checkRedirectPublic(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return fmt.Errorf("terlalu banyak redirect")
	}
	return checkPublicURL(req.Context(), req.URL.String())
}

func (a *App) toolFetchURL(ctx context.Context, raw string) string {
	if err := checkPublicURL(ctx, raw); err != nil {
		return "Error: " + err.Error()
	}
	body, err := toolGet(ctx, strings.TrimSpace(raw))
	if err != nil {
		return "Error: gagal mengambil halaman (" + err.Error() + ")."
	}
	return truncateToolResult(htmlToText(body))
}

var (
	ddgLinkPattern    = regexp.MustCompile(`(?is)<a[^>]+class=['"]result-link['"][^>]+href=['"]([^'"]+)['"][^>]*>(.*?)</a>`)
	ddgSnippetPattern = regexp.MustCompile(`(?is)<td[^>]+class=['"]result-snippet['"][^>]*>(.*?)</td>`)
)

func (a *App) toolWebSearch(ctx context.Context, query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "Error: kata kunci kosong."
	}
	// DuckDuckGo Lite lebih dulu; sebagian IP egress diblokir halaman
	// bot-check (HTTP 202 tanpa hasil) — dalam kasus itu jatuh ke Bing.
	body, err := toolGet(ctx, "https://lite.duckduckgo.com/lite/?q="+url.QueryEscape(query))
	if err == nil && ddgLinkPattern.MatchString(body) {
		return parseDDGResults(body)
	}
	bingBody, bingErr := toolGet(ctx, "https://www.bing.com/search?q="+url.QueryEscape(query))
	if bingErr != nil {
		if err != nil {
			return "Error: pencarian gagal (" + err.Error() + ")."
		}
		return "Tidak ada hasil."
	}
	if results := parseBingResults(bingBody); results != "" {
		return results
	}
	return "Tidak ada hasil."
}

var (
	bingBlockPattern   = regexp.MustCompile(`(?is)<li class="b_algo".*?</li>`)
	bingTitlePattern   = regexp.MustCompile(`(?is)<h2[^>]*>\s*<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	bingSnippetPattern = regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
)

// parseBingResults mengubah HTML hasil Bing menjadi daftar bernomor
// (judul, cuplikan, URL tujuan setelah membuka redirect ck/a).
func parseBingResults(body string) string {
	blocks := bingBlockPattern.FindAllString(body, 5)
	if len(blocks) == 0 {
		return ""
	}
	var lines []string
	for _, block := range blocks {
		m := bingTitlePattern.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		title := strings.TrimSpace(htmlToText(m[2]))
		href := html.UnescapeString(m[1])
		if parsed, err := url.Parse(href); err == nil {
			if u := parsed.Query().Get("u"); strings.HasPrefix(u, "a1") {
				// u="a1" tanpa muatan ter-decode menjadi string kosong;
				// jangan hapus href asli dalam kasus itu.
				if decoded, err := base64.RawURLEncoding.DecodeString(u[2:]); err == nil && len(decoded) > 0 {
					href = string(decoded)
				}
			}
		}
		snippet := ""
		if p := bingSnippetPattern.FindStringSubmatch(block); p != nil {
			snippet = strings.TrimSpace(htmlToText(p[1]))
		}
		lines = append(lines, fmt.Sprintf("%d. %s\n%s\n%s", len(lines)+1, title, snippet, href))
	}
	if len(lines) == 0 {
		return ""
	}
	return truncateToolResult(strings.Join(lines, "\n\n"))
}

// parseDDGResults mengubah HTML DuckDuckGo Lite menjadi daftar hasil
// bernomor (judul, cuplikan, URL tujuan setelah membuka redirect uddg).
func parseDDGResults(body string) string {
	links := ddgLinkPattern.FindAllStringSubmatch(body, 5)
	snippets := ddgSnippetPattern.FindAllStringSubmatch(body, 5)
	if len(links) == 0 {
		text := htmlToText(body)
		if text == "" {
			return "Tidak ada hasil."
		}
		return truncateToolResult(text)
	}
	var lines []string
	for i, link := range links {
		title := strings.TrimSpace(htmlToText(link[2]))
		href := html.UnescapeString(link[1])
		if parsed, err := url.Parse(href); err == nil {
			if target := parsed.Query().Get("uddg"); target != "" {
				href = target
			}
		}
		snippet := ""
		if i < len(snippets) {
			snippet = strings.TrimSpace(htmlToText(snippets[i][1]))
		}
		lines = append(lines, fmt.Sprintf("%d. %s\n%s\n%s", i+1, title, snippet, href))
	}
	return truncateToolResult(strings.Join(lines, "\n\n"))
}

// --- Tool coding (run_code) dengan sandbox + persetujuan pemilik ---

const maxDownloadBytes = 10 * 1024 * 1024

func (a *App) toolDownloadFile(ctx context.Context, arg string) string {
	rawURL, name, _ := strings.Cut(arg, "\n")
	rawURL = strings.TrimSpace(rawURL)
	name = strings.TrimSpace(name)
	if err := checkPublicURL(ctx, rawURL); err != nil {
		return "Error: " + err.Error()
	}
	if name == "" {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return "Error: URL tidak valid."
		}
		name = path.Base(parsed.Path)
	}
	return a.downloadToSandbox(ctx, rawURL, name)
}

func (a *App) downloadToSandbox(ctx context.Context, rawURL, name string) string {
	full, err := a.sandboxPath(name)
	if err != nil {
		return "Error: nama file tujuan tidak valid; tentukan nama file di baris kedua."
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "Error: URL tidak valid."
	}
	req.Header.Set("User-Agent", browserUserAgent)
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return "Error: unduhan gagal: " + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("Error: unduhan gagal (HTTP %d).", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return "Error: unduhan gagal: " + err.Error()
	}
	if len(raw) > maxDownloadBytes {
		return "Error: file melebihi batas 10 MB."
	}
	if err := os.MkdirAll(a.sandboxDir(), 0o755); err != nil {
		return "Error: gagal membuat folder kerja."
	}
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		return "Error: gagal menyimpan file."
	}
	return fmt.Sprintf("File %s terunduh (%d byte).", filepath.Base(full), len(raw))
}
