package musehood

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TOTP (RFC 6238) sebagai faktor kedua opsional di atas PIN aplikasi:
// login butuh PIN + kode 6 digit dari aplikasi authenticator. Secret
// disimpan di settings (data.json), tidak pernah keluar lewat
// state/backup. Implementasi hanya memakai stdlib (HMAC-SHA1).

const (
	totpStep    = 30 * time.Second
	totpDigits  = 6
	totpSecretN = 20 // byte acak secret (160 bit, sesuai RFC 4226)
)

// newTOTPSecret membuat secret TOTP baru (base32 tanpa padding).
func newTOTPSecret() (string, error) {
	raw := make([]byte, totpSecretN)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// decodeTOTPSecret menguraikan secret base32 (padding boleh ada/tidak,
// spasi diabaikan agar secret yang diketik manual tetap terbaca).
func decodeTOTPSecret(secret string) ([]byte, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	clean = strings.TrimRight(clean, "=")
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
}

// hotpCode menghitung kode HOTP (RFC 4226) untuk satu counter.
func hotpCode(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 | uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
	return fmt.Sprintf("%0*d", totpDigits, value%1_000_000)
}

// totpCodeAt menghitung kode TOTP untuk waktu tertentu.
func totpCodeAt(secret string, t time.Time) (string, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}
	return hotpCode(key, uint64(t.Unix())/uint64(totpStep/time.Second)), nil
}

// totpMatchCounter memeriksa kode terhadap langkah waktu sekarang
// +-1 langkah (toleransi selisih jam kecil) dengan perbandingan
// konstan-waktu, dan mengembalikan counter yang cocok. Login memakai
// counter ini sebagai penjaga replay: kode dengan counter yang sama
// atau lebih lama dari yang terakhir diterima ditolak.
func totpMatchCounter(secret, code string, t time.Time) (uint64, bool) {
	if len(code) != totpDigits {
		return 0, false
	}
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return 0, false
	}
	counter := uint64(t.Unix()) / uint64(totpStep/time.Second)
	for _, c := range []uint64{counter - 1, counter, counter + 1} {
		if subtle.ConstantTimeCompare([]byte(hotpCode(key, c)), []byte(code)) == 1 {
			return c, true
		}
	}
	return 0, false
}

// verifyTOTP melaporkan apakah kode cocok pada jendela waktu t.
func verifyTOTP(secret, code string, t time.Time) bool {
	_, ok := totpMatchCounter(secret, code, t)
	return ok
}

// totpOtpauthURL membangun URL otpauth:// untuk aplikasi authenticator.
func totpOtpauthURL(secret string) string {
	q := url.Values{
		"secret": {secret},
		"issuer": {"Musehood"},
		"digits": {fmt.Sprint(totpDigits)},
		"period": {fmt.Sprint(int(totpStep / time.Second))},
	}
	return "otpauth://totp/Musehood:owner?" + q.Encode()
}

// totpEndpoint melayani POST /api/totp/setup|enable|disable (semua butuh
// sesi masuk; otorisasi ditangani authorizeAPI).
//
//   - setup: membuat secret baru dan mengembalikannya SEKALI (belum
//     aktif) agar pemilik bisa memasukkannya ke aplikasi authenticator.
//   - enable: menerima {secret, code}; secret hanya disimpan bila kode
//     terbukti benar, jadi secret yang hilang tidak mengunci pemilik.
//   - disable: menerima {pin}; PIN benar menghapus secret.
func (a *App) totpEndpoint(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	switch r.URL.Path {
	case "/api/totp/setup":
		secret, err := newTOTPSecret()
		if err != nil {
			return 0, nil, err
		}
		return 200, mustJSON(map[string]string{"secret": secret, "otpauthUrl": totpOtpauthURL(secret)}), nil
	case "/api/totp/enable":
		var body struct {
			Secret string `json:"secret"`
			Code   string `json:"code"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			if a.data.Settings.PINHash == "" {
				return nil, problem(400, "Pasang PIN dulu sebelum mengaktifkan TOTP.")
			}
			if _, err := decodeTOTPSecret(body.Secret); err != nil || strings.TrimSpace(body.Secret) == "" {
				return nil, problem(400, "Secret TOTP tidak valid.")
			}
			if !verifyTOTP(body.Secret, strings.TrimSpace(body.Code), time.Now()) {
				return nil, problem(400, "Kode TOTP tidak cocok. Periksa jam perangkat authenticator lalu coba lagi.")
			}
			next := a.data
			next.Settings.TOTPSecret = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(body.Secret), " ", ""))
			next.Settings.TOTPLastCounter = 0
			if err := a.persistLocked(next); err != nil {
				return nil, err
			}
			a.data = next
			return map[string]bool{"ok": true}, nil
		})
	case "/api/totp/disable":
		var body struct {
			PIN string `json:"pin"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			if a.data.Settings.TOTPSecret == "" {
				return map[string]bool{"ok": true}, nil
			}
			if !verifyPIN(body.PIN, a.data.Settings.PINHash) {
				return nil, problem(401, "PIN salah.")
			}
			next := a.data
			next.Settings.TOTPSecret = ""
			next.Settings.TOTPLastCounter = 0
			if err := a.persistLocked(next); err != nil {
				return nil, err
			}
			a.data = next
			return map[string]bool{"ok": true}, nil
		})
	}
	return 0, nil, problem(404, "Endpoint tidak ditemukan.")
}
