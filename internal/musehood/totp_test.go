package musehood

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestTOTPRFC6238Vectors memeriksa kode TOTP terhadap vektor uji RFC 6238
// Lampiran B (secret ASCII "12345678901234567890", SHA-1, 6 digit).
func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // base32 dari "12345678901234567890"
	vectors := []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, v := range vectors {
		got, err := totpCodeAt(secret, time.Unix(v.unix, 0))
		if err != nil {
			t.Fatalf("totpCodeAt(%d): %v", v.unix, err)
		}
		if got != v.code {
			t.Fatalf("totpCodeAt(%d) = %s, mau %s", v.unix, got, v.code)
		}
	}
}

// TestTOTPVerifyWindow: kode langkah sebelum/sesudah diterima (selisih
// jam kecil), kode 2 langkah jauh ditolak.
func TestTOTPVerifyWindow(t *testing.T) {
	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	codeNow, _ := totpCodeAt(secret, now)
	codePrev, _ := totpCodeAt(secret, now.Add(-30*time.Second))
	codeNext, _ := totpCodeAt(secret, now.Add(30*time.Second))
	codeFar, _ := totpCodeAt(secret, now.Add(90*time.Second))
	if !verifyTOTP(secret, codeNow, now) || !verifyTOTP(secret, codePrev, now) || !verifyTOTP(secret, codeNext, now) {
		t.Fatal("kode dalam jendela +-1 langkah harus diterima")
	}
	if codeFar != codeNow && codeFar != codePrev && codeFar != codeNext && verifyTOTP(secret, codeFar, now) {
		t.Fatal("kode 3 langkah jauh harus ditolak")
	}
	if verifyTOTP(secret, "000000", now) && codeNow != "000000" && codePrev != "000000" && codeNext != "000000" {
		t.Fatal("kode salah harus ditolak")
	}
	if verifyTOTP(secret, "12345", now) || verifyTOTP(secret, "abcdef", now) {
		t.Fatal("kode bukan 6 digit harus ditolak")
	}
}

// TestTOTPLoginFlow: pasang PIN, aktifkan TOTP lewat endpoint, lalu login
// butuh PIN + kode; backup tidak membawa secret; nonaktifkan dengan PIN.
func TestTOTPLoginFlow(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	status, pinHeader, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, pinHeader, raw)

	// Setup: secret dibuat server, belum aktif.
	status, _, raw = doRaw(t, "POST", base+"/api/totp/setup", object{}, auth)
	if status != 200 {
		t.Fatalf("totp setup = %d %s", status, raw)
	}
	var setupOut struct {
		Secret     string `json:"secret"`
		OtpauthURL string `json:"otpauthUrl"`
	}
	if err := json.Unmarshal(raw, &setupOut); err != nil || setupOut.Secret == "" {
		t.Fatalf("respons setup tidak berisi secret: %s", raw)
	}
	if !strings.HasPrefix(setupOut.OtpauthURL, "otpauth://totp/") {
		t.Fatalf("otpauthUrl tidak valid: %q", setupOut.OtpauthURL)
	}

	// Aktifkan dengan kode salah ditolak, kode benar diterima.
	stale, _ := totpCodeAt(setupOut.Secret, time.Now().Add(-10*time.Minute))
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/enable", object{"secret": setupOut.Secret, "code": stale}, auth); status != 400 {
		t.Fatalf("enable kode basi = %d %s, mau 400", status, raw)
	}
	code, err := totpCodeAt(setupOut.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/enable", object{"secret": setupOut.Secret, "code": code}, auth); status != 200 {
		t.Fatalf("enable kode benar = %d %s", status, raw)
	}

	// State melaporkan hasTotp tanpa membocorkan secret.
	status, _, raw = doRaw(t, "GET", base+"/api/state", nil, auth)
	if status != 200 {
		t.Fatalf("state = %d %s", status, raw)
	}
	if strings.Contains(string(raw), setupOut.Secret) {
		t.Fatal("secret TOTP bocor di state")
	}
	var state object
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	if settingsMap, _ := state["settings"].(map[string]any); settingsMap["hasTotp"] != true {
		t.Fatalf("hasTotp harus true: %v", settingsMap)
	}

	// Backup tidak membawa secret TOTP.
	status, _, raw = doRaw(t, "GET", base+"/api/backup", nil, auth)
	if status != 200 {
		t.Fatalf("backup = %d", status)
	}
	if strings.Contains(string(raw), setupOut.Secret) {
		t.Fatal("secret TOTP bocor di backup")
	}

	// Login PIN saja: diminta kode TOTP.
	status, _, raw = doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	if status != 401 || !strings.Contains(string(raw), "Kode TOTP diperlukan") {
		t.Fatalf("login tanpa TOTP = %d %s", status, raw)
	}
	// Login PIN + kode salah: ditolak.
	if status, _, _ := doRaw(t, "POST", base+"/api/login", object{"pin": "1234", "totp": stale}, nil); status != 401 {
		t.Fatalf("login TOTP salah = %d", status)
	}
	// Login PIN + kode benar: masuk.
	code, _ = totpCodeAt(setupOut.Secret, time.Now())
	if status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234", "totp": code}, nil); status != 200 {
		t.Fatalf("login TOTP benar = %d %s", status, raw)
	}

	// Nonaktifkan butuh PIN benar.
	if status, _, _ := doRaw(t, "POST", base+"/api/totp/disable", object{"pin": "salah"}, auth); status != 401 {
		t.Fatalf("disable PIN salah = %d", status)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/disable", object{"pin": "1234"}, auth); status != 200 {
		t.Fatalf("disable PIN benar = %d %s", status, raw)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("login sesudah TOTP mati = %d %s", status, raw)
	}
}

// TestTOTPReplayRejected: kode TOTP yang sudah dipakai login tidak
// bisa dipakai lagi (penjaga replay); kode langkah berikutnya tetap
// diterima.
func TestTOTPReplayRejected(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	status, pinHeader, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, pinHeader, raw)

	status, _, raw = doRaw(t, "POST", base+"/api/totp/setup", object{}, auth)
	if status != 200 {
		t.Fatalf("totp setup = %d %s", status, raw)
	}
	var setupOut struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &setupOut); err != nil || setupOut.Secret == "" {
		t.Fatalf("respons setup tidak berisi secret: %s", raw)
	}
	code, err := totpCodeAt(setupOut.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/enable", object{"secret": setupOut.Secret, "code": code}, auth); status != 200 {
		t.Fatalf("enable = %d %s", status, raw)
	}

	// Login pertama dengan kode langkah ini: masuk.
	if status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234", "totp": code}, nil); status != 200 {
		t.Fatalf("login pertama = %d %s", status, raw)
	}
	// Login kedua dengan kode yang sama: replay, ditolak.
	if status, _, _ := doRaw(t, "POST", base+"/api/login", object{"pin": "1234", "totp": code}, nil); status != 401 {
		t.Fatalf("login replay harus 401, dapat %d", status)
	}
	// Kode langkah berikutnya (masih dalam jendela): masuk.
	next, err := totpCodeAt(setupOut.Secret, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234", "totp": next}, nil); status != 200 {
		t.Fatalf("login kode berikutnya = %d %s", status, raw)
	}
}

// TestTOTPReplayConcurrent: dua login paralel dengan kode TOTP sama
// tidak boleh sama-sama lolos (periksa ulang di bawah kunci).
func TestTOTPReplayConcurrent(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	status, pinHeader, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, pinHeader, raw)
	status, _, raw = doRaw(t, "POST", base+"/api/totp/setup", object{}, auth)
	if status != 200 {
		t.Fatalf("totp setup = %d %s", status, raw)
	}
	var setupOut struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &setupOut); err != nil || setupOut.Secret == "" {
		t.Fatalf("respons setup tidak berisi secret: %s", raw)
	}
	code, err := totpCodeAt(setupOut.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, _, raw := doRaw(t, "POST", base+"/api/totp/enable", object{"secret": setupOut.Secret, "code": code}, auth); status != 200 {
		t.Fatalf("enable = %d %s", status, raw)
	}
	// Kode langkah berikutnya dipakai paralel oleh 4 goroutine.
	next, err := totpCodeAt(setupOut.Secret, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan int, 4)
	for i := 0; i < 4; i++ {
		go func() {
			req, _ := http.NewRequest("POST", base+"/api/login", strings.NewReader(`{"pin":"1234","totp":"`+next+`"}`))
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				results <- 0
				return
			}
			resp.Body.Close()
			results <- resp.StatusCode
		}()
	}
	ok := 0
	for i := 0; i < 4; i++ {
		if <-results == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("login paralel kode sama: %d sukses, mau tepat 1", ok)
	}
}

// TestLoginFailsPruned: entri IP kedaluwarsa dibuang saat kegagalan
// baru dicatat, agar peta loginFails tidak tumbuh tanpa batas.
func TestLoginFailsPruned(t *testing.T) {
	a := &App{loginFails: map[string]*loginAttempt{
		"203.0.113.1": {failures: []time.Time{time.Now().Add(-10 * time.Minute)}},
	}}
	a.recordLoginFailure("198.51.100.9")
	if _, exists := a.loginFails["203.0.113.1"]; exists {
		t.Fatal("entri kedaluwarsa tidak dibuang")
	}
	if _, exists := a.loginFails["198.51.100.9"]; !exists {
		t.Fatal("entri baru hilang")
	}
}
