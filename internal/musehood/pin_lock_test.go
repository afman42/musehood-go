package musehood

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestPINLockOnRefresh: cookie sesi saja tidak cukup — tanpa id sesi
// halaman (keadaan sesudah refresh/muat ulang penuh) API menolak 401;
// dengan cookie + X-Page-Session akses terbuka. SSE menerima ?ps=.
func TestPINLockOnRefresh(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL

	// Tanpa PIN: bebas (perilaku lama tidak berubah).
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, nil); status != 200 {
		t.Fatalf("state tanpa PIN = %d", status)
	}

	status, header, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil)
	if status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}
	auth := sessionHeaders(t, header, raw)
	cookieOnly := map[string]string{"Cookie": auth["Cookie"]}
	psOnly := map[string]string{pageSessionHeader: auth[pageSessionHeader]}

	// Cookie + sesi halaman: terbuka.
	if status, _, raw := doRaw(t, "GET", base+"/api/state", nil, auth); status != 200 {
		t.Fatalf("state cookie+sesi halaman = %d %s", status, raw)
	}
	// Cookie saja (simulasi sesudah refresh): terkunci 401.
	if status, _, raw := doRaw(t, "GET", base+"/api/state", nil, cookieOnly); status != 401 || !strings.Contains(string(raw), "PIN diperlukan") {
		t.Fatalf("state cookie saja harus 401 terkunci = %d %s", status, raw)
	}
	// Sesi halaman saja tanpa cookie: 401.
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, psOnly); status != 401 {
		t.Fatalf("state sesi halaman saja = %d, mau 401", status)
	}
	// Sesi halaman palsu: 401.
	forged := map[string]string{"Cookie": auth["Cookie"], pageSessionHeader: strings.Repeat("ab", 32)}
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, forged); status != 401 {
		t.Fatalf("state sesi halaman palsu = %d, mau 401", status)
	}

	// SSE: cookie saja 401; cookie + ?ps= terbuka.
	if status, _, _ := doRaw(t, "GET", base+"/api/events", nil, cookieOnly); status != 401 {
		t.Fatalf("events cookie saja = %d, mau 401", status)
	}
	req, err := http.NewRequest(http.MethodGet, base+"/api/events?ps="+auth[pageSessionHeader], nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", auth["Cookie"])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("events cookie+ps = %d, mau 200", res.StatusCode)
	}
	buf := make([]byte, 64)
	n, _ := res.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), ": terhubung") {
		t.Fatalf("baris pertama SSE = %q", buf[:n])
	}
}

// TestPINLockButton: /api/lock (alias logout) menggugurkan sesi
// halaman pemanggil — sesudahnya cookie+sesi lama 401, login lagi
// menerbitkan sesi baru yang bekerja. Sesi halaman lain tidak ikut
// gugur.
func TestPINLockButton(t *testing.T) {
	f := setup(t, nil)
	base := f.server.URL
	if status, _, raw := doRaw(t, "POST", base+"/api/pin", object{"pin": "1234"}, nil); status != 200 {
		t.Fatalf("set PIN = %d %s", status, raw)
	}

	login := func() map[string]string {
		status, header, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
		if status != 200 {
			t.Fatalf("login = %d %s", status, raw)
		}
		return sessionHeaders(t, header, raw)
	}
	authA := login()
	authB := login()
	if authA[pageSessionHeader] == authB[pageSessionHeader] {
		t.Fatal("dua login harus menerbitkan sesi halaman berbeda")
	}

	// Kunci sesi A.
	if status, _, raw := doRaw(t, "POST", base+"/api/lock", object{}, authA); status != 200 {
		t.Fatalf("lock = %d %s", status, raw)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, authA); status != 401 {
		t.Fatalf("state sesudah lock = %d, mau 401", status)
	}
	// Sesi B tetap hidup.
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, authB); status != 200 {
		t.Fatalf("state sesi lain sesudah lock A = %d, mau 200", status)
	}

	// Login lagi: sesi baru bekerja, sesi lama tetap gugur.
	authC := login()
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, authC); status != 200 {
		t.Fatalf("state login lagi = %d, mau 200", status)
	}
	if status, _, _ := doRaw(t, "GET", base+"/api/state", nil, authA); status != 401 {
		t.Fatalf("sesi lama harus tetap gugur = %d, mau 401", status)
	}

	// Respons login membawa pageSession yang tidak kosong.
	status, _, raw := doRaw(t, "POST", base+"/api/login", object{"pin": "1234"}, nil)
	var out struct {
		OK          bool   `json:"ok"`
		PageSession string `json:"pageSession"`
	}
	if status != 200 || json.Unmarshal(raw, &out) != nil || !out.OK || len(out.PageSession) != 64 {
		t.Fatalf("bentuk respons login = %d %s", status, raw)
	}
}
