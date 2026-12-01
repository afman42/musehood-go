package musehood

import (
	"context"
	"strings"
	"testing"
)

// spendHistory adalah riwayat minimal 2 pesan (gateway fixture menolak
// permintaan dengan kurang dari 2 pesan).
var spendHistory = []gatewayMessage{{Role: "system", Content: "uji"}, {Role: "user", Content: "halo"}}

// spendFixture menyiapkan satu provider uji dengan harga input $1000/1jt
// token (1000 token = $1) dan batas harian yang diberikan, lalu
// mengembalikan cfg gateway untuk provider itu.
func spendFixture(t *testing.T, f fixture, limit float64) (settings, seat) {
	t.Helper()
	f.app.mu.Lock()
	base := f.app.data.Settings.BaseURL
	f.app.mu.Unlock()
	created := f.api("POST", "/api/providers", object{
		"name": "Uji Batas", "baseUrl": base, "apiKey": secret, "protocol": "openai",
		"priceInputPer1M": 1000, "priceOutputPer1M": 1000, "dailyLimitUsd": limit,
	}, 201)
	if got, _ := created["dailyLimitUsd"].(float64); got != limit {
		t.Fatalf("dailyLimitUsd pada view = %v, mau %v", created["dailyLimitUsd"], limit)
	}
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	p := f.app.data.findProvider(created["id"].(string))
	if p == nil {
		t.Fatal("provider uji tidak ditemukan")
	}
	cfg := f.app.data.providerConfig(f.app.data.Settings, *p)
	var s seat
	for _, cand := range f.app.data.Seats {
		if cand.Code == "M02" {
			s = cand
		}
	}
	return cfg, s
}

// TestProviderSpendLimitBlocksChat: biaya hari ini melewati batas →
// panggilan chat ditolak sebelum menyentuh gateway.
func TestProviderSpendLimitBlocksChat(t *testing.T) {
	f := setup(t, nil)
	cfg, s := spendFixture(t, f, 1.0)
	f.app.mu.Lock()
	f.app.recordDailyUsageLocked(s.Code, cfg, 2000, 0) // $2 > batas $1
	f.app.mu.Unlock()
	_, err := f.app.chat(context.Background(), cfg, s, spendHistory)
	if err == nil || !strings.Contains(err.Error(), "Batas belanja") {
		t.Fatalf("chat seharusnya ditolak batas belanja, dapat: %v", err)
	}
}

// TestProviderSpendLimitAllowsUnderLimit: di bawah batas chat berjalan.
func TestProviderSpendLimitAllowsUnderLimit(t *testing.T) {
	f := setup(t, nil)
	cfg, s := spendFixture(t, f, 1.0)
	f.app.mu.Lock()
	f.app.recordDailyUsageLocked(s.Code, cfg, 500, 0) // $0.50 < batas $1
	f.app.mu.Unlock()
	text, err := f.app.chat(context.Background(), cfg, s, spendHistory)
	if err != nil {
		t.Fatalf("chat di bawah batas seharusnya lolos: %v", err)
	}
	if text != "teks polos" {
		t.Fatalf("balasan = %q, mau teks polos", text)
	}
}

// TestProviderSpendLimitZeroUnlimited: batas 0 berarti tanpa batas.
func TestProviderSpendLimitZeroUnlimited(t *testing.T) {
	f := setup(t, nil)
	cfg, s := spendFixture(t, f, 0)
	f.app.mu.Lock()
	f.app.recordDailyUsageLocked(s.Code, cfg, 1_000_000, 0)
	f.app.mu.Unlock()
	if _, err := f.app.chat(context.Background(), cfg, s, spendHistory); err != nil {
		t.Fatalf("batas 0 seharusnya tanpa batas: %v", err)
	}
}

// TestProviderSpendLimitValidation: batas negatif ditolak saat buat/ubah.
func TestProviderSpendLimitValidation(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	base := f.app.data.Settings.BaseURL
	f.app.mu.Unlock()
	f.api("POST", "/api/providers", object{
		"name": "Negatif", "baseUrl": base, "apiKey": secret, "protocol": "openai", "dailyLimitUsd": -5,
	}, 400)
	created := f.api("POST", "/api/providers", object{
		"name": "Ubah", "baseUrl": base, "apiKey": secret, "protocol": "openai",
	}, 201)
	id := created["id"].(string)
	f.api("POST", "/api/providers/"+id, object{"dailyLimitUsd": -1}, 400)
	updated := f.api("POST", "/api/providers/"+id, object{"dailyLimitUsd": 2.5}, 200)
	if got, _ := updated["dailyLimitUsd"].(float64); got != 2.5 {
		t.Fatalf("dailyLimitUsd sesudah ubah = %v, mau 2.5", updated["dailyLimitUsd"])
	}
}
