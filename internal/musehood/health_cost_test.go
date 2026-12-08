package musehood

// Tes biaya tes kesehatan model (item 7b): token/biaya cek berkala harus
// tercatat di bawah kunci sendiri, bukan tercampur DailyUsage balasan,
// dan /biaya menampilkannya sebagai baris sendiri.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestHealthCheckRecordsCostSeparately membuktikan satu putaran cek model
// mencatat token+biaya di bawah kunci "__health__" dan tidak mengubah
// pemakaian kursi mana pun.
func TestHealthCheckRecordsCostSeparately(t *testing.T) {
	f := setup(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"m-uji"}]}`)
		case "POST /v1/chat/completions":
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f.app.mu.Lock()
	f.app.data.Providers = []gatewayProvider{{
		ID: "prov-uji", Name: "uji", BaseURL: srv.URL, APIKey: "kunci",
		Protocol: "openai", PriceInputPer1M: 1, PriceOutputPer1M: 2,
	}}
	f.app.data.Seats = []seat{{Code: "M01", Name: "Kursi Uji", Provider: "gateway", Model: ptr("m-uji")}}
	f.app.mu.Unlock()

	f.app.checkModelHealthOnce(context.Background())

	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	day := f.app.data.DailyUsage[dailyUsageKey()]
	h := day[healthUsageSeatCode]
	if h == nil || h.TokensIn != 10 || h.TokensOut != 2 {
		t.Fatalf("biaya tes kesehatan tidak tercatat di kunci sendiri: %+v (mau 10/2)", h)
	}
	if h.CostUSD <= 0 {
		t.Fatalf("biaya tes kesehatan harus > 0 (harga provider terisi), dapat %v", h.CostUSD)
	}
	if u := day["M01"]; u != nil && (u.TokensIn != 0 || u.TokensOut != 0 || u.CostUSD != 0) {
		t.Fatalf("biaya tes kesehatan tercampur ke kursi M01: %+v", u)
	}
}

// TestTelegramCostShowsHealthSeparately membuktikan /biaya menampilkan
// tes kesehatan sebagai baris sendiri dan total balasan tidak ikut
// biaya tes kesehatan.
func TestTelegramCostShowsHealthSeparately(t *testing.T) {
	f, mock := featFixture(t)
	f.app.mu.Lock()
	f.app.data.DailyUsage = map[string]map[string]*dailyUsage{
		dailyUsageKey(): {
			"M01":                 {TokensIn: 1000, TokensOut: 500, CostUSD: 0.0123},
			healthUsageSeatCode:   {TokensIn: 100, TokensOut: 20, CostUSD: 0.0004},
		},
	}
	f.app.mu.Unlock()

	f.app.telegramUpdateHandler(context.Background(), nil, menuMessageUpdate(901, 424242, "/biaya"))
	sent := mock.waitMethod(t, "sendMessage", 1)
	text := sent[0].form["text"]
	if !strings.Contains(text, "Tes kesehatan") {
		t.Fatalf("baris tes kesehatan tidak ada: %q", text)
	}
	if !strings.Contains(text, "0.0123") {
		t.Fatalf("total balasan hilang: %q", text)
	}
	if strings.Contains(text, "0.0127") {
		t.Fatalf("total balasan tercampur biaya tes kesehatan (0.0123+0.0004): %q", text)
	}
	if !strings.Contains(text, "streaming") {
		t.Fatalf("catatan streaming tidak ada: %q", text)
	}
}
