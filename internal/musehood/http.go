package musehood

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Options adalah konfigurasi konstruktor App. Nilai kosong memakai bawaan:
// DataDir direktori kerja, PollInterval/MuseWait bawaan internal,
// TrustedHosts hanya host loopback. TrustedHosts menerima daftar dipisah koma berisi hostname, IP literal, pola "*.domain" (subdomain mana pun), atau "*" (host apa pun); port diabaikan.
type Options struct {
	DataDir      string
	Frontend     fs.FS
	TrustedHosts string
	// TrustedProxies adalah daftar IP/CIDR proxy yang header
	// X-Forwarded-For/Proto-nya boleh dipercaya, dipisahkan koma.
	// Kosong berarti hanya loopback (127.0.0.0/8 dan ::1) — nginx
	// VPS dan tunnel lokal sama-sama loopback, jadi bawaan ini aman
	// tanpa mengubah perilaku produksi.
	TrustedProxies string
	PollInterval   time.Duration
	MuseWait       time.Duration
	// Version adalah versi aplikasi (dari ldflags) untuk cek update.
	Version string
	// Port adalah port dengar aplikasi; dipakai http_test/run_server
	// untuk menolak port aplikasi sendiri. 0 = tidak diketahui.
	Port int
}

// App adalah instance Musehood Go yang berjalan: state, mesin
// pekerjaan, dan handler HTTP. Buat dengan New, hentikan dengan Close.
type App struct {
	dir      string
	frontend fs.FS
	index    []byte
	csp      string
	hosts    map[string]bool
	// hostPatterns adalah pola wildcard TRUSTED_HOSTS: "*" berarti
	// host apa pun, "*.contoh.com" berarti subdomain dari contoh.com.
	hostPatterns []string
	// trustedProxies adalah jaringan proxy yang header
	// X-Forwarded-For/Proto-nya dipercaya (lihat Options).
	trustedProxies []*net.IPNet
	client         *http.Client
	// gatewayClient adalah klien untuk panggilan gateway/model dan
	// unduhan besar: tanpa Timeout total klien (batasnya konteks
	// per panggilan), agar balasan model lambat/stream >60 detik
	// tidak terpotong di tengah.
	gatewayClient   *http.Client
	ctx             context.Context
	stop            context.CancelFunc
	wg              sync.WaitGroup
	museWait        time.Duration
	mu              sync.Mutex
	submitting      map[string]bool // Dilindungi mu selama perluasan teks di luar kunci.
	skillsMu        sync.Mutex
	skillsCache     []skillDef
	skillsCacheAt   time.Time
	humansMu        sync.Mutex
	humansCache     *humansProfile
	humansCacheAt   time.Time
	data            data
	secrets         []string
	redactor        *strings.Replacer
	mentionPatterns []seatMentionPattern
	running         map[*job]context.CancelFunc
	closed          bool
	approvalMu      sync.Mutex
	approvals       map[string]*approval
	// sandboxOnce/sandboxOK/sandboxReason adalah cache deteksi
	// ketersediaan bubblewrap (sandbox.go); hanya di memori.
	sandboxOnce   sync.Once
	sandboxOK     bool
	sandboxReason string
	// questionMu/questions adalah pertanyaan kursi yang menunggu
	// jawaban pemilik (tool ask_question), hanya di memori.
	questionMu sync.Mutex
	questions  map[string]*question
	// mcpMu/mcpCache/mcpRefreshing adalah cache daftar tool server
	// MCP (60 dtk), hanya di memori.
	mcpMu         sync.Mutex
	mcpCache      map[string]mcpCacheEntry
	mcpRefreshing map[string]bool
	cacheMu       sync.Mutex
	cache         map[string]cacheEntry
	cacheHits     int64
	healthMu      sync.Mutex
	health        map[string]providerHealth
	// modelHealth adalah kesehatan per model (kunci providerID+"\x00"+model)
	// dari cek berkala; dijaga healthMu, hanya di memori.
	modelHealth map[string]providerHealth
	// workerLastPoll adalah waktu poll terakhir pekerja antrean Muse
	// (status kursi Muse); healthRecheckAt membatasi cek ulang sesudah
	// kegagalan gateway. Keduanya dijaga healthMu, hanya di memori.
	workerLastPoll  time.Time
	healthRecheckAt map[string]time.Time
	// budgetNoted menandai catatan budget "sekali per pekerjaan" yang
	// sudah ditampilkan (fitur 5), kunci "jobID|kodeKursi".
	budgetNoted map[string]bool
	// compactFailures menghitung kegagalan ringkasan ruang (kompaksi)
	// berurutan per ruang; circuit breaker kompaksi otomatis (Book 1
	// bab 6): sesudah 3 kegagalan berurutan, kompaksi otomatis berhenti
	// untuk ruang itu sampai ringkasan berhasil lagi. Dijaga mu.
	compactFailures map[string]int
	// breakerMu/breakers adalah circuit breaker per host provider
	// (fitur 7), hanya di memori.
	breakerMu sync.Mutex
	breakers  map[string]*circuitBreaker
	events    eventLogState // penulis log proses JSONL (eventlog.go)
	// sseMu/sseSubs adalah pelanggan SSE /api/events (sinkronisasi
	// state realtime); sseLast/ssePending* membatasi laju siaran.
	sseMu          sync.Mutex
	sseSubs        map[*sseSubscriber]bool
	sseLast        time.Time
	ssePendingType string
	ssePendingRoom string
	sseTimerOn     bool
	// parallelRemaining menghitung langkah paralel yang belum selesai
	// per pekerjaan (fitur 15).
	parallelRemaining map[*job]int
	// loginMu/loginFails adalah rate limit masuk PIN per IP (fitur 28),
	// hanya di memori.
	loginMu    sync.Mutex
	loginFails map[string]*loginAttempt
	// loginLogSavedAt adalah waktu simpan terakhir log audit masuk;
	// dipakai men-debounce simpan agar spam login tidak menulis
	// ulang seluruh data per percobaan.
	loginLogSavedAt time.Time
	// pageMu/pageSessions adalah sesi halaman PIN: id sesi yang
	// hanya hidup di memori JS halaman (header X-Page-Session).
	// Refresh penuh menghilangkan id itu sehingga API kembali 401
	// (terkunci) walau cookie sesi masih ada.
	pageMu       sync.Mutex
	pageSessions map[string]time.Time
	// ftMu/ftIndex/ftDirty adalah indeks full-text pesan (fitur 35),
	// hanya di memori; dibangun ulang malas saat kotor.
	ftMu    sync.Mutex
	ftIndex map[string]map[string]bool
	ftDirty bool
	// store adalah backend penyimpanan data (fitur 34); nil berarti
	// berkas JSON langsung (App yang dibuat di tes).
	store dataStore
	// version adalah versi aplikasi untuk cek update (fitur 45).
	version string
	// port adalah port dengar aplikasi (0 bila tidak diketahui).
	port int
	// serverMu/servers adalah dev server proyek yang berjalan
	// (tool run_server), hanya di memori.
	serverMu sync.Mutex
	servers  map[string]*projectServer
	// gzipCache adalah cache hasil gzip aset frontend tertanam per nama
	// berkas; aset tertanam tidak berubah selama proses hidup sehingga
	// kompresi cukup sekali per berkas.
	gzipCache sync.Map
	// brotliCache sama seperti gzipCache, untuk hasil brotli.
	brotliCache sync.Map
}
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string              { return e.message }
func problem(status int, message string) error { return &apiError{status, message} }
func publicError(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		return e.message
	}
	return "Kesalahan internal server. Periksa izin penyimpanan lokal."
}

var inlineScript = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>(.*?)</script>`)

// inlineStyle menangkap blok <style> di index.html (gaya skeleton
// muatan awal) agar hash-nya bisa diizinkan CSP tanpa 'unsafe-inline'.
var inlineStyle = regexp.MustCompile(`(?is)<style(?:\s[^>]*)?>(.*?)</style>`)

// New memuat state dari DataDir, menyiapkan penyimpanan, dan memulai
// loop latar (tick pekerjaan, health check provider, jembatan
// Telegram). Pemanggil wajib memanggil Close untuk menghentikannya.
func New(opts Options) (*App, error) {
	if opts.DataDir == "" {
		opts.DataDir = "."
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 750 * time.Millisecond
	}
	if opts.MuseWait <= 0 {
		opts.MuseWait = 10 * time.Minute
	}
	for _, dir := range []string{"avatars", "images", "uploads", "queue/requests", "queue/responses"} {
		if err := os.MkdirAll(filepath.Join(opts.DataDir, dir), 0700); err != nil {
			return nil, err
		}
	}
	store, err := openStore(opts.DataDir)
	if err != nil {
		return nil, err
	}
	d, err := store.load()
	if err != nil {
		return nil, err
	}
	if d.WorkerToken == "" {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		d.WorkerToken = hex.EncodeToString(raw)
	}
	a := &App{dir: opts.DataDir, frontend: opts.Frontend, data: d, store: store, version: opts.Version, port: opts.Port, running: make(map[*job]context.CancelFunc), museWait: opts.MuseWait,
		cache: make(map[string]cacheEntry), health: make(map[string]providerHealth), modelHealth: make(map[string]providerHealth), budgetNoted: map[string]bool{}, compactFailures: map[string]int{}, breakers: map[string]*circuitBreaker{}, loginFails: map[string]*loginAttempt{}, ftDirty: true,
		hosts: map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true},
		// Transport klon bawaan (proxy dari env tetap berlaku) dengan
		// kolam idle per host lebih besar: kursi paralel memanggil
		// gateway yang sama bersamaan, bawaan 2 memicu handshake TLS
		// berulang.
		client: &http.Client{Timeout: 60 * time.Second, Transport: gatewayTransport(), CheckRedirect: gatewayRedirectPolicy},
		// Timeout klien Go mencakup membaca body, jadi klien 60 detik
		// di atas memotong stream/balasan model yang lambat. Klien
		// gateway tidak memakai Timeout total; batasnya konteks
		// pemanggil (pembatalan job, deadline per panggilan).
		gatewayClient: &http.Client{Transport: gatewayTransport(), CheckRedirect: gatewayRedirectPolicy},
	}
	a.initEventLog(opts.Version)
	a.trustedProxies = parseTrustedProxies(opts.TrustedProxies)
	for _, host := range strings.Split(opts.TrustedHosts, ",") {
		host = strings.TrimSpace(host)
		switch {
		case host == "*":
			a.hostPatterns = append(a.hostPatterns, "*")
		case strings.HasPrefix(host, "*."):
			if suffix := hostName(host[2:]); suffix != "" {
				a.hostPatterns = append(a.hostPatterns, "."+suffix)
			}
		default:
			if host = hostName(host); host != "" {
				a.hosts[host] = true
			}
		}
	}
	if opts.Frontend != nil {
		a.index, err = fs.ReadFile(opts.Frontend, "index.html")
		if err != nil {
			return nil, err
		}
	}
	scripts := "script-src 'self'"
	for _, match := range inlineScript.FindAllSubmatch(a.index, -1) {
		if len(match[1]) == 0 {
			continue
		}
		// HTML parsing normalizes CRLF before the browser calculates its hash.
		normalized := bytes.ReplaceAll(bytes.ReplaceAll(match[1], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(normalized)
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	// Blok <style> inline di index.html (skeleton muatan awal) diizinkan
	// lewat hash yang sama persis, tanpa 'unsafe-inline'.
	styles := "style-src 'self'"
	for _, match := range inlineStyle.FindAllSubmatch(a.index, -1) {
		if len(match[1]) == 0 {
			continue
		}
		normalized := bytes.ReplaceAll(bytes.ReplaceAll(match[1], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(normalized)
		styles += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	// Permit only SvelteKit 3.4's static accessibility-announcer style attribute.
	const announcerStyle = "style-src-attr 'unsafe-hashes' 'sha256-S8qMpvofolR8Mpjy4kQvEm7m1q8clzU4dfDH0AmvZjo='"
	a.csp = "default-src 'self'; " + scripts + "; " + styles + "; " + announcerStyle + "; img-src 'self' data:; connect-src 'self'; worker-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
	a.rememberKeyLocked(d.Settings.APIKey)
	a.rememberKeyLocked(d.Settings.PINHash)
	// APIToken sengaja TIDAK didaftarkan sebagai rahasia redaksi: token
	// harus bisa ditampilkan sekali oleh endpoint regenerate (fitur 42).
	// Bidang ini tetap dikosongkan di state dan cadangan.
	a.rememberKeyLocked(d.Settings.TelegramBotToken)
	a.rememberKeyLocked(d.WorkerToken)
	for _, p := range d.Providers {
		a.rememberKeyLocked(p.APIKey)
	}
	for _, server := range d.Settings.MCPServers {
		for _, value := range server.Env {
			a.rememberKeyLocked(value)
		}
	}
	if err := a.saveLocked(); err != nil {
		return nil, err
	}
	// Token pekerja ditulis ke file agar skrip pekerja Muse bisa
	// mengirimkannya sebagai header X-Worker-Token saat PIN aktif.
	tokenFile := filepath.Join(opts.DataDir, "worker-token.txt")
	if err := os.WriteFile(tokenFile, []byte(d.WorkerToken+"\n"), 0600); err != nil {
		return nil, err
	}
	_ = os.Chmod(tokenFile, 0600)
	a.ctx, a.stop = context.WithCancel(context.Background())
	a.mu.Lock()
	a.tickLocked()
	a.mu.Unlock()
	a.wg.Go(func() {
		ticker := time.NewTicker(opts.PollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.mu.Lock()
				a.tickLocked()
				a.mu.Unlock()
			}
		}
	})
	// Pemeriksaan kesehatan provider berkala (fitur 6): pemeriksaan
	// pertama 3 detik sesudah start, lalu tiap healthCheckInterval.
	a.wg.Go(a.healthLoop)
	a.wg.Go(a.modelHealthLoop)
	// Backup otomatis harian ke folder backups/ (launch-checks).
	a.wg.Go(a.autoBackupLoop)
	// Jembatan Telegram (fitur 43): loop long-poll yang diam bila nonaktif.
	a.wg.Go(a.telegramLoop)
	return a, nil
}

// Close menghentikan semua pekerjaan latar dan menunggu goroutine
// aplikasi selesai. Aman dipanggil sekali; HTTP sesudah Close ditolak.
func (a *App) Close() {
	a.mu.Lock()
	a.closed = true
	a.stop()
	a.mu.Unlock()
	a.stopAllProjectServers()
	a.wg.Wait()
	a.client.CloseIdleConnections()
	a.gwClient().CloseIdleConnections()
	a.shutdownEventLog()
}

// gatewayTransport mengklon transport bawaan (proxy dari env, timeout
// dial/TLS yang sama) dan menaikkan kolam koneksi idle per host untuk
// panggilan gateway kursi yang paralel.
// gwClient mengembalikan klien untuk panggilan gateway/model.
// App yang dibangun manual di tes mungkin tidak mengisi
// gatewayClient; jatuh ke client biasa agar tidak panic.
func (a *App) gwClient() *http.Client {
	if a.gatewayClient != nil {
		return a.gatewayClient
	}
	if a.client != nil {
		return a.client
	}
	return http.DefaultClient
}

// gatewayRedirectPolicy membatasi redirect dan membuang header
// Authorization saat host/skema berubah.
func gatewayRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 || !validHTTPURL(req.URL) {
		return http.ErrUseLastResponse
	}
	if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		req.Header.Del("Authorization")
	}
	return nil
}

func gatewayTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 10
	return transport
}
func hostName(host string) string {
	if ip := net.ParseIP(host); ip != nil {
		return strings.ToLower(host)
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	} else if strings.ContainsAny(host, ":[]") {
		return ""
	}
	// FQDN dengan titik di akhir ("contoh.com.") adalah nama yang sama
	// dengan tanpa titik; buang satu titik akhir agar cocok dengan
	// daftar host tepercaya maupun pola wildcard.
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

// hostTrusted melaporkan apakah hostname (tanpa port) boleh mengakses
// aplikasi: cocok persis dengan daftar host, atau cocok dengan pola
// wildcard TRUSTED_HOSTS ("*" = host apa pun, ".contoh.com" dari
// "*.contoh.com" = subdomain mana pun dari contoh.com; domain
// telanjang contoh.com TIDAK ikut cocok — tambahkan entri tersendiri
// bila perlu). Port tidak ikut diperiksa.
func (a *App) hostTrusted(host string) bool {
	if a.hosts[host] {
		return true
	}
	for _, pattern := range a.hostPatterns {
		if pattern == "*" || strings.HasSuffix(host, pattern) {
			return true
		}
	}
	return false
}
func (a *App) validateHost(r *http.Request) error {
	if !a.hostTrusted(hostName(r.Host)) {
		return problem(403, "Host tidak diizinkan. Gunakan alamat localhost atau tambahkan host ini ke TRUSTED_HOSTS.")
	}
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		// Navigasi GET tingkat atas dari situs lain (mis. setelah klik
		// "lanjutkan" di halaman warning tunnl.gg) hanya memuat halaman dan
		// tidak mengubah state — izinkan. Permintaan API dan method yang
		// mengubah state tetap ditolak; API juga dilindungi cek Origin.
		isAPI := r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/")
		if isAPI || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			return problem(403, "Permintaan dari situs lain tidak diizinkan.")
		}
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !validHTTPURL(u) || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return problem(403, "Origin tidak valid.")
		}
		if !strings.EqualFold(u.Host, r.Host) {
			return problem(403, "Origin permintaan tidak diizinkan.")
		}
	}
	return nil
}
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", a.csp)
	isAPI := r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/")
	if isAPI {
		w.Header().Set("Cache-Control", "no-store")
	}
	if err := a.validateHost(r); err != nil {
		a.writeJSON(w, r, 0, nil, err)
		return
	}
	if isAPI {
		if err := a.authorizeAPI(r); err != nil {
			a.writeJSON(w, r, 0, nil, err)
			return
		}
	}
	if r.URL.Path == "/healthz" {
		a.healthz(w, r)
		return
	}
	if r.URL.Path == "/api/export" {
		a.exportChat(w, r)
		return
	}
	if r.URL.Path == "/api/event-log/export" {
		a.exportEventLog(w, r)
		return
	}
	if r.URL.Path == "/api/backup" {
		a.backup(w, r)
		return
	}
	if r.URL.Path == "/api/restore" {
		a.restore(w, r)
		return
	}
	if r.URL.Path == "/api/events" {
		a.serveEvents(w, r)
		return
	}
	if isAPI {
		status, value, err := a.api(w, r)
		a.writeJSON(w, r, status, value, err)
		return
	}
	a.serveStatic(w, r)
}
func (a *App) writeJSON(w http.ResponseWriter, r *http.Request, status int, value json.RawMessage, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		status = 500
		var e *apiError
		if errors.As(err, &e) {
			status = e.status
		}
		a.mu.Lock()
		value, _ = json.Marshal(map[string]string{"error": a.redactLocked(publicError(err))})
		a.mu.Unlock()
	}
	body := compressJSONBody(w, r, append(value, '\n'))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// apiGzipThreshold adalah ukuran minimum badan respons JSON agar
// layak di-gzip; di bawah ini overhead gzip tidak sepadan.
const apiGzipThreshold = 1024

// gzipWriterPool mendaur ulang gzip.Writer untuk respons API dinamis
// (berbeda dari aset statis yang hasil gzip-nya di-cache per berkas).
var gzipWriterPool = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
	return zw
}}

func (a *App) jsonLocked(v any) json.RawMessage {
	raw, err := json.Marshal(a.safeLocked(v))
	if err != nil {
		return json.RawMessage("null")
	}
	return raw
}
func (a *App) respondLocked(want int, fn func() (any, error)) (int, json.RawMessage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return 0, nil, problem(503, "Server sedang berhenti.")
	}
	v, err := fn()
	if err != nil {
		return 0, nil, err
	}
	return want, a.jsonLocked(v), nil
}
func readObject(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return problem(413, "Isi permintaan terlalu besar.")
		}
		return problem(400, "Isi permintaan tidak dapat dibaca.")
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, dest) != nil {
		return problem(400, "JSON permintaan tidak valid.")
	}
	return nil
}
func method(w http.ResponseWriter, r *http.Request, want string) error {
	if r.Method != want {
		w.Header().Set("Allow", want)
		return problem(405, "Metode tidak diizinkan untuk endpoint ini.")
	}
	return nil
}
