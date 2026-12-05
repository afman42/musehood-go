package musehood

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Tes pendalaman workflow (rantai): langkah paralel fan-out/fan-in,
// percabangan kondisi, retry per langkah dengan batas, dan jadwal
// cron internal yang terpicu ticker.

func chainGatewayHandler(t *testing.T, fn func(userText string) (string, int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path != "POST /v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []struct {
				Role    string
				Content string
			}
		}
		json.NewDecoder(r.Body).Decode(&body)
		last := ""
		for _, m := range body.Messages {
			if m.Role == "user" {
				last = m.Content
			}
		}
		text, status := fn(last)
		if status != 200 {
			http.Error(w, text, status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": text}}}})
	}
}

func TestChainParallelFanOutFanIn(t *testing.T) {
	var concurrent, maxConcurrent atomic.Int32
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		cur := concurrent.Add(1)
		for {
			old := maxConcurrent.Load()
			if cur <= old || maxConcurrent.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(300 * time.Millisecond) // latensi gateway palsu: langkah paralel harus tumpang tindih
		concurrent.Add(-1)
		return "HASIL[" + userText + "]", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "Paralel",
		"steps": []object{
			{"seatCode": "M01", "instruction": "sudut satu", "group": 1},
			{"seatCode": "M02", "instruction": "sudut dua", "group": 1},
			{"seatCode": "M10", "instruction": "gabungkan"},
		},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "topik"}, 202)
	s := f.wait(func(s object) bool {
		done := 0
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				done++
			}
		}
		return done == 3
	})
	if maxConcurrent.Load() < 2 {
		t.Fatalf("langkah grup tidak konkuren: maks %d", maxConcurrent.Load())
	}
	// Fan-in: langkah 3 menerima gabungan output kedua langkah paralel.
	var step3 object
	for _, m := range messages(s) {
		if m["chainId"] == chainID && m["chainStep"] == float64(3) {
			step3 = m
		}
	}
	text, _ := step3["text"].(string)
	if !strings.Contains(text, "sudut satu") || !strings.Contains(text, "sudut dua") || !strings.Contains(text, "---") {
		t.Fatalf("fan-in langkah 3 = %q", text)
	}
}

func TestChainConditionBranch(t *testing.T) {
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		return "HASIL[" + userText + "]", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "Kondisi",
		"steps": []object{
			{"seatCode": "M01", "instruction": "awal"},
			{"seatCode": "M02", "instruction": "hanya bila ada kata zebra", "condition": "contains:zebra"},
			{"seatCode": "M10", "instruction": "penutup"},
		},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "tanpa kata itu"}, 202)
	s := f.wait(func(s object) bool {
		done := 0
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				done++
			}
		}
		return done == 3
	})
	var step2 object
	for _, m := range messages(s) {
		if m["chainId"] == chainID && m["chainStep"] == float64(2) {
			step2 = m
		}
	}
	if text, _ := step2["text"].(string); !strings.Contains(text, "dilewati") {
		t.Fatalf("langkah 2 harus dilewati: %q", text)
	}
	// Kondisi tidak valid ditolak validasi.
	f.api("POST", "/api/chains", object{"name": "X", "steps": []object{{"seatCode": "M01", "instruction": "a", "condition": "ngawur"}}}, 400)
}

func TestChainRetryStopsAtLimit(t *testing.T) {
	// HTTP 400 tidak di-retry internal gateway (hanya 429/5xx), jadi
	// yang teruji murni retry tingkat rantai.
	var calls atomic.Int32
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		n := calls.Add(1)
		if n < 3 {
			return "permintaan ditolak sementara", 400
		}
		return "BERHASIL-PADA-PERCOBAAN-3", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "Retry",
		"steps": []object{
			{"seatCode": "M01", "instruction": "coba terus", "retries": 2, "retryBackoffMs": 10},
		},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "x"}, 202)
	s := f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				return true
			}
		}
		return false
	})
	for _, m := range messages(s) {
		if m["chainId"] == chainID {
			if text, _ := m["text"].(string); !strings.Contains(text, "BERHASIL-PADA-PERCOBAAN-3") {
				t.Fatalf("hasil retry = %q", text)
			}
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("panggilan gateway = %d, mau 3 (1 + 2 retry)", calls.Load())
	}
	// Retry di luar batas ditolak.
	f.api("POST", "/api/chains", object{"name": "X", "steps": []object{{"seatCode": "M01", "instruction": "a", "retries": 9}}}, 400)
}

func TestChainRetryExhaustedFails(t *testing.T) {
	var calls atomic.Int32
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		calls.Add(1)
		return "selalu ditolak", 400
	}))
	out := f.api("POST", "/api/chains", object{
		"name": "RetryHabis",
		"steps": []object{
			{"seatCode": "M01", "instruction": "gagal", "retries": 1, "retryBackoffMs": 10},
			{"seatCode": "M02", "instruction": "tidak akan jalan"},
		},
	}, 201)
	chainID := out["id"].(string)
	f.api("POST", "/api/chains/"+chainID+"/run", object{"text": "x"}, 202)
	s := f.wait(func(s object) bool {
		errs := 0
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "error" {
				errs++
			}
		}
		return errs == 2
	})
	_ = s
	if calls.Load() != 2 {
		t.Fatalf("panggilan gateway = %d, mau 2 (1 + 1 retry, berhenti di batas)", calls.Load())
	}
}

func TestChainCronScheduleTriggers(t *testing.T) {
	f := setup(t, chainGatewayHandler(t, func(userText string) (string, int) {
		return "HASIL-JADWAL[" + userText + "]", 200
	}))
	out := f.api("POST", "/api/chains", object{
		"name":          "Terjadwal",
		"steps":         []object{{"seatCode": "M01", "instruction": "kerja terjadwal"}},
		"schedule":      "* * * * *",
		"scheduleInput": "input cron",
	}, 201)
	chainID := out["id"].(string)
	if out["nextRunAt"] == nil || out["nextRunAt"] == "" {
		t.Fatalf("nextRunAt tidak dihitung: %v", out)
	}
	// Paksa jatuh tempo lalu tick: rantai harus jalan.
	f.app.mu.Lock()
	for i := range f.app.data.Chains {
		if f.app.data.Chains[i].ID == chainID {
			f.app.data.Chains[i].NextRunAt = formatScheduleTime(time.Now().Add(-time.Minute))
		}
	}
	f.app.tickLocked()
	f.app.mu.Unlock()
	s := f.wait(func(s object) bool {
		for _, m := range messages(s) {
			if m["chainId"] == chainID && m["status"] == "completed" {
				return true
			}
		}
		return false
	})
	found := false
	for _, m := range messages(s) {
		if m["chainId"] == chainID {
			if text, _ := m["text"].(string); strings.Contains(text, "input cron") {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("rantai terjadwal tidak berjalan dengan scheduleInput")
	}
	// LastRunAt tercatat dan NextRunAt maju ke masa depan.
	f.app.mu.Lock()
	for _, c := range f.app.data.Chains {
		if c.ID == chainID {
			if c.LastRunAt == "" {
				f.app.mu.Unlock()
				t.Fatal("lastRunAt kosong sesudah jalan")
			}
			next, err := parseScheduleTime(c.NextRunAt)
			if err != nil || !next.After(time.Now()) {
				f.app.mu.Unlock()
				t.Fatalf("nextRunAt tidak maju: %q", c.NextRunAt)
			}
		}
	}
	f.app.mu.Unlock()
	// Jadwal tanpa input ditolak; cron tidak valid ditolak.
	f.api("POST", "/api/chains", object{"name": "X", "steps": []object{{"seatCode": "M01", "instruction": "a"}}, "schedule": "* * * * *"}, 400)
	f.api("POST", "/api/chains", object{"name": "X", "steps": []object{{"seatCode": "M01", "instruction": "a"}}, "schedule": "bukan cron", "scheduleInput": "x"}, 400)
}

func TestChainConditionEval(t *testing.T) {
	cases := []struct {
		cond, prev string
		want       bool
	}{
		{"", "apa saja", true},
		{"contains:halo", "katakan halo dunia", true},
		{"contains:halo", "tidak ada", false},
		{"notcontains:halo", "tidak ada", true},
		{"equals:persis", " persis ", true},
		{"notempty", "x", true},
		{"notempty", "  ", false},
		{"empty", "", true},
	}
	for _, tc := range cases {
		if got := chainConditionMet(tc.cond, tc.prev); got != tc.want {
			t.Errorf("chainConditionMet(%q, %q) = %v, mau %v", tc.cond, tc.prev, got, tc.want)
		}
	}
}
