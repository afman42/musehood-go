package musehood

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PIN aplikasi: bila settings.PINHash terisi, semua endpoint /api/*
// memerlukan cookie sesi (kecuali POST /api/login), dan endpoint antrean
// pekerja Muse memerlukan header X-Worker-Token. PIN disimpan sebagai
// hash PBKDF2-HMAC-SHA256 ("pbkdf2-sha256$iterasi$salt$hash", hex;
// format lama SHA-256 satu putaran "salt:hash" masih terverifikasi dan
// dinaikkan saat login berhasil). Cookie sesi berisi token
// HMAC-SHA256 dari hash PIN + waktu kedaluwarsa (7 hari), sehingga
// mengganti PIN otomatis membatalkan semua sesi lama.
//
// Selain cookie, setiap login menerbitkan id sesi halaman
// (pageSession) yang hanya disimpan di memori JS halaman dan dikirim
// sebagai header X-Page-Session (SSE memakai query ?ps= karena
// EventSource tidak bisa memasang header). Refresh/muat ulang penuh
// menghilangkan id itu dari browser, sehingga API kembali 401 dan
// halaman terkunci lagi walau cookie masih ada; navigasi SPA di
// dalam aplikasi tidak mengunci karena memori JS tetap hidup.

const sessionCookieName = "musehood_session"
const sessionLifetime = 7 * 24 * time.Hour
const pageSessionHeader = "X-Page-Session"

// newPageSession menerbitkan id sesi halaman baru dan mendaftarkannya
// sampai sessionLifetime. Id lama yang kedaluwarsa dibersihkan.
func (a *App) newPageSession() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	a.pageMu.Lock()
	defer a.pageMu.Unlock()
	if a.pageSessions == nil {
		a.pageSessions = map[string]time.Time{}
	}
	now := time.Now()
	for key, expiry := range a.pageSessions {
		if now.After(expiry) {
			delete(a.pageSessions, key)
		}
	}
	a.pageSessions[id] = now.Add(sessionLifetime)
	return id, nil
}

// validPageSession memeriksa id sesi halaman dari header
// X-Page-Session, atau query ?ps= khusus untuk SSE (/api/events).
func (a *App) validPageSession(r *http.Request) bool {
	id := r.Header.Get(pageSessionHeader)
	if id == "" && (r.URL.Path == "/api/events" || isUserContentPath(r.URL.Path)) {
		// EventSource dan <img> tidak bisa mengirim header: sesi halaman
		// boleh lewat query ?ps= pada jalur itu (Fix 1).
		id = r.URL.Query().Get("ps")
	}
	if id == "" {
		return false
	}
	a.pageMu.Lock()
	defer a.pageMu.Unlock()
	expiry, ok := a.pageSessions[id]
	if !ok || time.Now().After(expiry) {
		delete(a.pageSessions, id)
		return false
	}
	return true
}

// dropPageSession menghapus satu sesi halaman (logout/kunci).
func (a *App) dropPageSession(r *http.Request) {
	id := r.Header.Get(pageSessionHeader)
	if id == "" {
		return
	}
	a.pageMu.Lock()
	delete(a.pageSessions, id)
	a.pageMu.Unlock()
}

// clearPageSessions menghapus semua sesi halaman (PIN diganti/dihapus).
func (a *App) clearPageSessions() {
	a.pageMu.Lock()
	a.pageSessions = map[string]time.Time{}
	a.pageMu.Unlock()
}

// regenerateWorkerTokenLocked membuat token pekerja baru. Token lama
// langsung tidak berlaku karena authorizeAPI membaca a.data.WorkerToken
// tiap permintaan; worker-token.txt ditulis ulang agar skrip pekerja
// Muse memakai token baru. Pemanggil wajib memegang a.mu.
func (a *App) regenerateWorkerTokenLocked() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	previous := a.data.WorkerToken
	a.data.WorkerToken = token
	if err := a.saveLocked(); err != nil {
		a.data.WorkerToken = previous
		return "", err
	}
	if err := a.writeWorkerTokenFileLocked(token); err != nil {
		a.data.WorkerToken = previous
		if rerr := a.saveLocked(); rerr != nil {
			return "", err
		}
		return "", err
	}
	// Token baru ikut disamarkan bila muncul di keluaran tool/log.
	a.rememberKeyLocked(token)
	return token, nil
}

// writeWorkerTokenFileLocked menulis token pekerja ke worker-token.txt
// (0600) di direktori data. Pemanggil wajib memegang a.mu.
func (a *App) writeWorkerTokenFileLocked(token string) error {
	tokenFile := filepath.Join(a.dir, "worker-token.txt")
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0600); err != nil {
		return err
	}
	return os.Chmod(tokenFile, 0600)
}

// pinKDFIterations adalah jumlah iterasi PBKDF2-HMAC-SHA256 untuk
// hash PIN baru (rekomendasi OWASP untuk PBKDF2-HMAC-SHA256). PIN
// pendek yang hash-nya bocor harus mahal ditebak offline; rate limit
// login hanya menjaga tebakan online.
const pinKDFIterations = 600_000

func hashPIN(pin string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pin, salt, pinKDFIterations, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2-sha256$" + strconv.Itoa(pinKDFIterations) + "$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(key), nil
}

// pinHashNeedsUpgrade melaporkan apakah hash tersimpan memakai format
// lama yang harus dinaikkan ke PBKDF2 sesudah PIN terbukti benar.
func pinHashNeedsUpgrade(stored string) bool {
	return stored != "" && !strings.HasPrefix(stored, "pbkdf2-sha256$")
}

func verifyPIN(pin, stored string) bool {
	if strings.HasPrefix(stored, "pbkdf2-sha256$") {
		parts := strings.Split(stored, "$")
		if len(parts) != 4 {
			return false
		}
		iterations, err := strconv.Atoi(parts[1])
		if err != nil || iterations < 1 || iterations > 2_000_000 {
			return false
		}
		salt, err := hex.DecodeString(parts[2])
		if err != nil || len(salt) < 8 {
			return false
		}
		want, err := hex.DecodeString(parts[3])
		if err != nil || len(want) != 32 {
			return false
		}
		key, err := pbkdf2.Key(sha256.New, pin, salt, iterations, len(want))
		if err != nil {
			return false
		}
		return subtle.ConstantTimeCompare(key, want) == 1
	}
	// Format lama: "salt:hash" SHA-256 satu putaran.
	saltHex, hashHex, ok := strings.Cut(stored, ":")
	if !ok || strings.Contains(hashHex, ":") {
		return false
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil || len(salt) == 0 {
		return false
	}
	sum := sha256.Sum256(append(append([]byte{}, salt...), []byte(":"+pin)...))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(hashHex)) == 1
}

func makeSessionToken(pinHash string, expiry time.Time) string {
	exp := strconv.FormatInt(expiry.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(pinHash))
	mac.Write([]byte("musehood-session:" + exp))
	return exp + "." + hex.EncodeToString(mac.Sum(nil))
}

func validSessionToken(token, pinHash string) bool {
	exp, sig, ok := strings.Cut(token, ".")
	if !ok || pinHash == "" {
		return false
	}
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || time.Now().Unix() > unix {
		return false
	}
	mac := hmac.New(sha256.New, []byte(pinHash))
	mac.Write([]byte("musehood-session:" + exp))
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(sig))
}

// isUserContentPath melaporkan apakah path adalah berkas konten pengguna
// di direktori data (avatar/gambar/unggahan/ekspor) — jalur yang <img>
// muat tanpa header.
func isUserContentPath(path string) bool {
	for _, prefix := range []string{"/avatars/", "/images/", "/uploads/", "/exports/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// authorizeAPI memeriksa PIN untuk permintaan API. Tanpa PIN aktif,
// semua permintaan bebas (perilaku lama). Endpoint antrean pekerja
// memakai token pekerja, bukan cookie.
func (a *App) authorizeAPI(r *http.Request) error {
	a.mu.Lock()
	pinHash := a.data.Settings.PINHash
	workerToken := a.data.WorkerToken
	a.mu.Unlock()
	if pinHash == "" {
		return nil
	}
	path := r.URL.Path
	if path == "/api/login" {
		return nil
	}
	// API eksternal (fitur 42) memakai token Bearer sendiri sebagai
	// kredensial, bukan cookie PIN.
	if path == "/api/external/message" {
		return nil
	}
	if path == "/api/queue/muse" || strings.HasPrefix(path, "/api/queue/muse/") {
		given := r.Header.Get("X-Worker-Token")
		if workerToken == "" || subtle.ConstantTimeCompare([]byte(given), []byte(workerToken)) != 1 {
			return problem(401, "Token pekerja tidak valid.")
		}
		return nil
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || !validSessionToken(cookie.Value, pinHash) {
		return problem(401, "PIN diperlukan")
	}
	// Cookie saja tidak cukup: sesi halaman (memori JS) wajib ikut.
	// Sesudah refresh id itu hilang dari browser → 401 terkunci.
	if !a.validPageSession(r) {
		return problem(401, "PIN diperlukan")
	}
	return nil
}

// parseTrustedProxies mengubah daftar "IP, CIDR, ..." menjadi jaringan.
// Daftar kosong berarti loopback saja. Entri yang tidak valid diabaikan,
// sama seperti pola TRUSTED_HOSTS.
func parseTrustedProxies(list string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range strings.Split(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, ipnet, err := net.ParseCIDR(entry); err == nil {
			nets = append(nets, ipnet)
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	if len(nets) == 0 {
		_, v4, _ := net.ParseCIDR("127.0.0.0/8")
		_, v6, _ := net.ParseCIDR("::1/128")
		nets = []*net.IPNet{v4, v6}
	}
	return nets
}

// remoteIP mengambil IP dari RemoteAddr permintaan.
func remoteIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// fromTrustedProxy melaporkan apakah permintaan datang dari proxy
// tepercaya, sehingga header X-Forwarded-* boleh dipercaya.
func (a *App) fromTrustedProxy(r *http.Request) bool {
	ip := net.ParseIP(remoteIP(r))
	if ip == nil {
		return false
	}
	for _, ipnet := range a.trustedProxies {
		if ipnet.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP mengambil IP klien: hop terakhir X-Forwarded-For hanya bila
// permintaan datang dari proxy tepercaya; selain itu alamat remote.
// Proxy tepercaya menempel IP asli di belakang header kiriman klien
// (nginx $proxy_add_x_forwarded_for), jadi hop pertama bisa dipalsukan
// klien untuk menghindari rate limit login dan audit (fitur 28).
// Hop terakhir adalah nilai yang ditambah proxy tepercaya itu sendiri.
func (a *App) clientIP(r *http.Request) string {
	if a.fromTrustedProxy(r) {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	return remoteIP(r)
}

// requestIsHTTPS melaporkan apakah permintaan datang lewat HTTPS, langsung
// (TLS) atau di belakang proxy tepercaya (X-Forwarded-Proto). Dipakai untuk
// flag Secure pada cookie sesi: aktif hanya di HTTPS agar login HTTP lokal
// (127.0.0.1) tidak rusak.
func (a *App) requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !a.fromTrustedProxy(r) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// loginAttempt melacak kegagalan masuk per IP (fitur 28).
type loginAttempt struct {
	failures     []time.Time
	blockedUntil time.Time
	// inFlight adalah percobaan yang sedang diverifikasi. Ia ikut
	// dihitung ke ambang rate limit: tanpa itu, banyak login bersamaan
	// semua lolos pemeriksaan sebelum kegagalan pertama tercatat
	// (verifikasi PBKDF2 memang lambat).
	inFlight int
}

const (
	loginMaxFailures  = 5
	loginWindow       = 5 * time.Minute
	loginBlockFor     = 5 * time.Minute
	loginLogMaxEvents = 200
)

// beginLoginAttempt memesan satu slot percobaan masuk untuk IP ini.
// Mengembalikan false bila IP sedang diblokir atau kegagalan tercatat
// ditambah percobaan yang sedang berjalan sudah mencapai ambang.
// Setiap begin yang berhasil wajib ditutup tepat satu kali dengan
// recordLoginFailure atau recordLoginSuccess.
func (a *App) beginLoginAttempt(ip string) bool {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	if a.loginFails == nil {
		a.loginFails = map[string]*loginAttempt{}
	}
	attempt := a.loginFails[ip]
	if attempt == nil {
		attempt = &loginAttempt{}
		a.loginFails[ip] = attempt
	}
	now := time.Now()
	if now.Before(attempt.blockedUntil) {
		return false
	}
	kept := attempt.failures[:0]
	for _, at := range attempt.failures {
		if now.Sub(at) < loginWindow {
			kept = append(kept, at)
		}
	}
	attempt.failures = kept
	if len(attempt.failures)+attempt.inFlight >= loginMaxFailures {
		return false
	}
	attempt.inFlight++
	return true
}

// recordLoginFailure mencatat kegagalan dan memblokir IP bila ambang
// tercapai.
func (a *App) recordLoginFailure(ip string) {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	if a.loginFails == nil {
		a.loginFails = map[string]*loginAttempt{}
	}
	attempt := a.loginFails[ip]
	if attempt == nil {
		attempt = &loginAttempt{}
		a.loginFails[ip] = attempt
	}
	now := time.Now()
	// Buang entri IP lain yang sudah kedaluwarsa agar peta tidak
	// tumbuh tanpa batas (mis. dari IP palsu berulang).
	for other, entry := range a.loginFails {
		if other == ip {
			continue
		}
		fresh := false
		for _, at := range entry.failures {
			if now.Sub(at) < loginWindow {
				fresh = true
				break
			}
		}
		if !fresh && entry.inFlight == 0 && now.After(entry.blockedUntil) {
			delete(a.loginFails, other)
		}
	}
	if attempt.inFlight > 0 {
		attempt.inFlight--
	}
	kept := attempt.failures[:0]
	for _, at := range attempt.failures {
		if now.Sub(at) < loginWindow {
			kept = append(kept, at)
		}
	}
	attempt.failures = append(kept, now)
	if len(attempt.failures) >= loginMaxFailures {
		attempt.blockedUntil = now.Add(loginBlockFor)
		attempt.failures = nil
	}
}

// recordLoginSuccess mereset hitungan kegagalan IP. Entri hanya
// dihapus bila tidak ada percobaan lain yang sedang berjalan.
func (a *App) recordLoginSuccess(ip string) {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	attempt := a.loginFails[ip]
	if attempt == nil {
		return
	}
	if attempt.inFlight > 0 {
		attempt.inFlight--
	}
	attempt.failures = nil
	attempt.blockedUntil = time.Time{}
	if attempt.inFlight == 0 {
		delete(a.loginFails, ip)
	}
}

// appendLoginLogLocked menambah entri audit masuk (maks 200 FIFO) dan
// menyimpannya. Pemanggil wajib memegang a.mu. Simpan di-debounce:
// kegagalan beruntun hanya disimpan sekali per 10 detik agar spam
// login tidak menulis ulang seluruh data per percobaan; entri tetap
// ada di memori dan ikut simpan berikutnya.
func (a *App) appendLoginLogLocked(ip string, success bool) {
	a.data.LoginLog = append(a.data.LoginLog, loginEvent{Time: now(), IP: ip, Success: success})
	if len(a.data.LoginLog) > loginLogMaxEvents {
		a.data.LoginLog = a.data.LoginLog[len(a.data.LoginLog)-loginLogMaxEvents:]
	}
	if !success && time.Since(a.loginLogSavedAt) < 10*time.Second {
		return
	}
	a.loginLogSavedAt = time.Now()
	// Audit log bersifat best-effort: kegagalan simpan tidak boleh
	// menggagalkan login, tapi harus terlihat di log.
	if err := a.saveLocked(); err != nil {
		slog.Error("gagal menyimpan log masuk; periksa penyimpanan lokal")
	}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	var body struct {
		PIN  string `json:"pin"`
		TOTP string `json:"totp"`
	}
	if err := readObject(w, r, &body); err != nil {
		return 0, nil, err
	}
	a.mu.Lock()
	pinHash := a.data.Settings.PINHash
	totpSecret := a.data.Settings.TOTPSecret
	totpLast := a.data.Settings.TOTPLastCounter
	a.mu.Unlock()
	if pinHash == "" {
		return 0, nil, problem(400, "PIN tidak aktif.")
	}
	ip := a.clientIP(r)
	if !a.beginLoginAttempt(ip) {
		a.mu.Lock()
		a.appendLoginLogLocked(ip, false)
		a.mu.Unlock()
		return 0, nil, problem(429, "Terlalu banyak percobaan masuk yang gagal. Coba lagi nanti.")
	}
	if !verifyPIN(body.PIN, pinHash) {
		a.recordLoginFailure(ip)
		a.mu.Lock()
		a.appendLoginLogLocked(ip, false)
		a.mu.Unlock()
		return 0, nil, problem(401, "PIN salah.")
	}
	// Faktor kedua: bila TOTP aktif, PIN benar saja tidak cukup.
	// Kode kosong dihitung kegagalan seperti kode salah: pesan
	// "Kode TOTP diperlukan" hanya muncul sesudah PIN benar, jadi
	// tanpa hitungan kegagalan pesan itu menjadi oracle untuk
	// menebak PIN tanpa batas.
	totpCounter := uint64(0)
	if totpSecret != "" {
		if strings.TrimSpace(body.TOTP) == "" {
			a.recordLoginFailure(ip)
			a.mu.Lock()
			a.appendLoginLogLocked(ip, false)
			a.mu.Unlock()
			return 0, nil, problem(401, "Kode TOTP diperlukan.")
		}
		counter, ok := totpMatchCounter(totpSecret, strings.TrimSpace(body.TOTP), time.Now())
		// Penjaga replay: kode yang counter-nya sudah pernah diterima
		// (atau lebih lama) ditolak seperti kode salah.
		if !ok || counter <= totpLast {
			a.recordLoginFailure(ip)
			a.mu.Lock()
			a.appendLoginLogLocked(ip, false)
			a.mu.Unlock()
			return 0, nil, problem(401, "Kode TOTP salah.")
		}
		totpCounter = counter
	}
	// Hash format lama dinaikkan ke PBKDF2 sekarang PIN terbukti
	// benar. Dihitung di luar kunci; diterapkan di bawah kunci hanya
	// bila hash tersimpan belum berubah.
	upgradedHash := ""
	if pinHashNeedsUpgrade(pinHash) {
		if hash, err := hashPIN(body.PIN); err == nil {
			upgradedHash = hash
		}
	}
	a.mu.Lock()
	if upgradedHash != "" && a.data.Settings.PINHash == pinHash {
		a.data.Settings.PINHash = upgradedHash
		pinHash = upgradedHash
		a.rememberKeyLocked(pinHash)
	}
	if totpCounter > 0 {
		// Periksa ulang di bawah kunci: login paralel dengan kode
		// sama tidak boleh sama-sama lolos.
		if totpCounter <= a.data.Settings.TOTPLastCounter {
			a.appendLoginLogLocked(ip, false)
			a.mu.Unlock()
			a.recordLoginFailure(ip)
			return 0, nil, problem(401, "Kode TOTP salah.")
		}
		a.data.Settings.TOTPLastCounter = totpCounter
	}
	a.appendLoginLogLocked(ip, true)
	a.mu.Unlock()
	a.recordLoginSuccess(ip)
	expiry := time.Now().Add(sessionLifetime)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: makeSessionToken(pinHash, expiry),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: a.requestIsHTTPS(r),
		MaxAge: int(sessionLifetime.Seconds()), Expires: expiry,
	})
	pageSession, err := a.newPageSession()
	if err != nil {
		return 0, nil, err
	}
	return 200, mustJSON(map[string]any{"ok": true, "pageSession": pageSession}), nil
}

// logout mengunci aplikasi: sesi halaman pemanggil dihapus dan
// cookie sesi dibersihkan, sehingga API kembali 401 sampai PIN
// dimasukkan lagi. Dipakai tombol Kunci (alias /api/lock).
func (a *App) logout(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	a.dropPageSession(r)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.requestIsHTTPS(r),
		MaxAge: -1, Expires: time.Unix(0, 0),
	})
	return 200, mustJSON(map[string]bool{"ok": true}), nil
}

// setPIN memasang/mengganti/menghapus PIN lalu menerbitkan cookie
// sesi baru untuk sesi ini (token sesi diturunkan dari hash PIN,
// jadi tanpa cookie baru pengguna langsung terkunci 401 sesudah
// memasang PIN pertamanya). Sesi lain tetap tidak berlaku karena
// hash berubah — itu memang disengaja.
func (a *App) setPIN(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	var body struct {
		PIN    string `json:"pin"`
		OldPIN string `json:"oldPin"`
	}
	if err := readObject(w, r, &body); err != nil {
		return 0, nil, err
	}
	a.mu.Lock()
	err := a.setPINLocked(body.PIN, body.OldPIN)
	pinHash := a.data.Settings.PINHash
	a.mu.Unlock()
	if err != nil {
		return 0, nil, err
	}
	if pinHash != "" {
		expiry := time.Now().Add(sessionLifetime)
		http.SetCookie(w, &http.Cookie{
			Name: sessionCookieName, Value: makeSessionToken(pinHash, expiry),
			Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
			Secure: a.requestIsHTTPS(r),
			MaxAge: int(sessionLifetime.Seconds()), Expires: expiry,
		})
		pageSession, err := a.newPageSession()
		if err != nil {
			return 0, nil, err
		}
		return 200, mustJSON(map[string]any{"ok": true, "hasPin": true, "pageSession": pageSession}), nil
	}
	return 200, mustJSON(map[string]any{"ok": true, "hasPin": false}), nil
}

// setPINLocked memasang, mengganti, atau menghapus PIN. Bila PIN sudah
// aktif, PIN lama wajib benar. PIN kosong berarti menghapus PIN.
// Pemanggil wajib memegang a.mu.
func (a *App) setPINLocked(pin, oldPin string) error {
	if a.data.Settings.PINHash != "" && !verifyPIN(oldPin, a.data.Settings.PINHash) {
		return problem(401, "PIN lama salah.")
	}
	pin = strings.TrimSpace(pin)
	previous := a.data.Settings.PINHash
	if pin == "" {
		a.data.Settings.PINHash = ""
	} else {
		if len([]rune(pin)) < 4 || len([]rune(pin)) > 64 {
			return problem(400, "PIN harus 4–64 karakter.")
		}
		hash, err := hashPIN(pin)
		if err != nil {
			return err
		}
		a.data.Settings.PINHash = hash
	}
	if err := a.saveLocked(); err != nil {
		a.data.Settings.PINHash = previous
		return err
	}
	// PIN berubah/dihapus: semua sesi halaman lama tidak berlaku
	// (setPIN menerbitkan sesi baru untuk pemanggil sesudah ini).
	a.clearPageSessions()
	a.rememberKeyLocked(a.data.Settings.PINHash)
	return nil
}
