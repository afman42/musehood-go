package musehood

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// providerHealth adalah hasil pemeriksaan kesehatan satu provider
// (fitur 6). Disimpan hanya di memori; tidak ikut data.json.
type providerHealth struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	CheckedAt string `json:"checkedAt"`
	Error     string `json:"error,omitempty"`
	// Circuit adalah status circuit breaker provider (fitur 7):
	// "closed", "open", atau "half-open".
	Circuit string `json:"circuit,omitempty"`
}

const healthCheckInterval = 5 * time.Minute
const healthCheckTimeout = 10 * time.Second

// healthCheckCtxKey menandai konteks cek kesehatan: panggilan gateway di
// dalamnya melewati circuit breaker (ping /models yang sukses tidak boleh
// menutup breaker chat, dan kegagalannya tidak dihitung sebagai kegagalan
// chat).
type healthCheckCtxKey struct{}

// checkProviderHealth memanggil GET /models pada provider dan mencatat
// hasilnya ke peta kesehatan in-memory.
func (a *App) checkProviderHealth(ctx context.Context, p gatewayProvider) providerHealth {
	cfg := settings{BaseURL: p.BaseURL, APIKey: p.APIKey, ProviderName: p.Name, GatewayProtocol: p.Protocol}
	ctx = context.WithValue(ctx, healthCheckCtxKey{}, true)
	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()
	start := time.Now()
	_, err := a.models(ctx, cfg)
	h := providerHealth{OK: err == nil, LatencyMs: time.Since(start).Milliseconds(), CheckedAt: now()}
	if err != nil {
		h.Error = publicError(err)
	}
	a.healthMu.Lock()
	if a.health == nil {
		a.health = map[string]providerHealth{}
	}
	a.health[p.ID] = h
	a.healthMu.Unlock()
	return h
}

// healthLoop memeriksa semua provider setiap 5 menit sampai aplikasi
// ditutup. Pemeriksaan pertama jalan segera setelah start (jeda singkat)
// agar titik kursi tidak abu selama satu interval penuh.
func (a *App) healthLoop() {
	checkAll := func() {
		a.mu.Lock()
		providers := slices.Clone(a.data.Providers)
		a.mu.Unlock()
		for _, p := range providers {
			if p.Disabled {
				continue
			}
			a.checkProviderHealth(a.ctx, p)
		}
	}
	first := time.NewTimer(3 * time.Second)
	defer first.Stop()
	ticker := time.NewTicker(healthCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-first.C:
			checkAll()
		case <-ticker.C:
			checkAll()
		}
	}
}

// --- Kesehatan per model ---
//
// Cek berkala (fetch /models + tes completion kecil) untuk model yang
// benar-benar dipakai kursi, agar model mati terdeteksi sebelum kursi
// gagal di tengah pekerjaan. Model yang error ditandai, tidak dihapus
// dari kursi. Interval diatur lewat Settings.ModelHealthMinutes
// (nil = 30 menit, 0 = mati).

const (
	modelHealthDefaultMinutes = 30
	modelHealthMaxPerProvider = 20
	modelHealthTestTimeout    = 30 * time.Second
	modelHealthGap            = 200 * time.Millisecond
)

// modelHealthInterval mengembalikan interval cek per model dari
// pengaturan; 0 berarti mati.
func (a *App) modelHealthInterval() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.Settings.ModelHealthMinutes == nil {
		return modelHealthDefaultMinutes * time.Minute
	}
	minutes := *a.data.Settings.ModelHealthMinutes
	if minutes <= 0 {
		return 0
	}
	return time.Duration(minutes) * time.Minute
}

func modelHealthKey(providerID, model string) string {
	return providerID + "\x00" + model
}

// modelHealthOf mengembalikan kesehatan terakhir satu model.
func (a *App) modelHealthOf(providerID, model string) (providerHealth, bool) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	h, ok := a.modelHealth[modelHealthKey(providerID, model)]
	return h, ok
}

// seatModelsLocked mengumpulkan model yang dipakai semua kursi,
// dikelompokkan per ID provider hasil resolusi alias. Pemanggil wajib
// memegang a.mu.
func (a *App) seatModelsLocked() map[string][]string {
	byProvider := map[string]map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		cfg, resolved, err := a.data.resolveModelProviderLocked(a.data.Settings, raw)
		if err != nil {
			slog.Warn("model kursi dilewati di peta kesehatan: alias tidak dikenal", "model", raw, "error", err)
			return
		}
		providerID := ""
		for _, p := range a.data.Providers {
			if p.BaseURL == cfg.BaseURL {
				providerID = p.ID
				break
			}
		}
		if providerID == "" {
			return
		}
		set := byProvider[providerID]
		if set == nil {
			set = map[string]bool{}
			byProvider[providerID] = set
		}
		set[resolved] = true
	}
	for _, s := range a.data.Seats {
		if s.Model != nil {
			add(*s.Model)
		}
		add(s.FallbackModel)
		for _, fb := range s.FallbackModels {
			add(fb)
		}
		add(s.ModelChat)
		add(s.ModelTools)
		add(s.ModelSummary)
	}
	out := map[string][]string{}
	for id, set := range byProvider {
		models := make([]string, 0, len(set))
		for m := range set {
			models = append(models, m)
		}
		slices.Sort(models)
		out[id] = models
	}
	return out
}

// healthUsageSeatCode adalah kunci pemakaian harian untuk tes kesehatan
// model di DailyUsage. Bukan kode kursi: budget per kursi
// (budgetExceededLocked) dan baris per kursi di /biaya hanya membaca
// kode kursi, jadi kunci ini tidak tercampur biaya balasan.
const healthUsageSeatCode = "__health__"

// recordHealthUsageLocked menambahkan pemakaian token+biaya tes kesehatan
// model hari ini (cek berkala tiap 30 menit). Harga diambil dari provider
// yang cocok dengan cfg, seperti recordDailyUsageLocked. Biaya ini
// sengaja TIDAK masuk ProviderDailyUsage: batas belanja harian provider
// tetap mengukur balasan, bukan cek berkala. Pemanggil wajib memegang a.mu.
func (a *App) recordHealthUsageLocked(cfg settings, promptTokens, completionTokens int64) {
	if a.data.DailyUsage == nil {
		a.data.DailyUsage = map[string]map[string]*dailyUsage{}
	}
	today := dailyUsageKey()
	day := a.data.DailyUsage[today]
	if day == nil {
		day = map[string]*dailyUsage{}
		a.data.DailyUsage[today] = day
	}
	usage := day[healthUsageSeatCode]
	if usage == nil {
		usage = &dailyUsage{}
		day[healthUsageSeatCode] = usage
	}
	usage.TokensIn += promptTokens
	usage.TokensOut += completionTokens
	if p := a.data.providerForConfig(cfg); p != nil {
		usage.CostUSD += float64(promptTokens)/1e6*p.PriceInputPer1M +
			float64(completionTokens)/1e6*p.PriceOutputPer1M
	}
	// Jaga ukuran peta: buang tanggal tertua bila sudah lebih dari 40 hari.
	for len(a.data.DailyUsage) > 40 {
		oldest := ""
		for date := range a.data.DailyUsage {
			if date != today && (oldest == "" || date < oldest) {
				oldest = date
			}
		}
		if oldest == "" {
			break
		}
		delete(a.data.DailyUsage, oldest)
	}
}

// probeModelHealth mengirim satu prompt minimal ke satu model dan
// melaporkan latensi serta jumlah token yang dilaporkan provider.
// Cerminan testOneModel (http_api.go) ditambah pencatatan token —
// dipakai cek kesehatan berkala agar biayanya bisa dicatat terpisah
// dari biaya balasan. Bila testOneModel berubah, samakan promptnya.
func (a *App) probeModelHealth(ctx context.Context, cfg settings, model string) (int64, int64, int64, error) {
	start := time.Now()
	history := []gatewayMessage{
		{"system", "You are a helpful assistant. Reply concisely."},
		{"user", "Balas dengan satu kata: OK"},
	}
	raw, err := a.protocolChat(ctx, cfg, model, history)
	if err != nil {
		return 0, 0, 0, err
	}
	if _, err := parseProtocolText(protocolOf(cfg), string(raw)); err != nil {
		return 0, 0, 0, err
	}
	promptTokens, completionTokens := extractUsage(raw)
	return time.Since(start).Milliseconds(), promptTokens, completionTokens, nil
}

// checkModelHealthOnce menjalankan satu putaran cek per model untuk
// semua provider aktif: fetch daftar model, lalu tes model yang
// dipakai kursi satu per satu (serial, berjeda, dibatasi jumlahnya).
// Model yang dipakai kursi tapi tidak ada di daftar gateway ditandai
// mati tanpa tes completion.
func (a *App) checkModelHealthOnce(ctx context.Context) {
	a.mu.Lock()
	providers := slices.Clone(a.data.Providers)
	used := a.seatModelsLocked()
	baseSettings := a.data.Settings
	a.mu.Unlock()
	for _, p := range providers {
		if p.Disabled {
			continue
		}
		cfg := a.data.providerConfig(baseSettings, p)
		fetchCtx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
		fetchCtx = context.WithValue(fetchCtx, healthCheckCtxKey{}, true)
		available, fetchErr := a.models(fetchCtx, cfg)
		cancel()
		if fetchErr != nil {
			// Fetch daftar model gagal (gateway sesaat tak
			// terjangkau): pertahankan hasil cek sebelumnya,
			// jangan tandai semua model mati.
			continue
		}
		availableSet := map[string]bool{}
		for _, m := range available {
			availableSet[strings.TrimSpace(m)] = true
		}
		// Model yang dipakai kursi dites lebih dulu, lalu model lain
		// dari daftar gateway (untuk penanda di pemilih model).
		models := slices.Clone(used[p.ID])
		for _, m := range available {
			m = strings.TrimSpace(m)
			if m != "" && !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
		if len(models) > modelHealthMaxPerProvider {
			models = models[:modelHealthMaxPerProvider]
		}
		for _, model := range models {
			h := providerHealth{CheckedAt: now()}
			switch {
			case !availableSet[model]:
				h.Error = "Model tidak ada di daftar gateway"
			default:
				testCtx, cancel := context.WithTimeout(ctx, modelHealthTestTimeout)
				testCtx = context.WithValue(testCtx, healthCheckCtxKey{}, true)
				ms, promptTokens, completionTokens, err := a.probeModelHealth(testCtx, cfg, model)
				cancel()
				h.OK = err == nil
				h.LatencyMs = ms
				if err != nil {
					h.Error = publicError(err)
				} else if promptTokens > 0 || completionTokens > 0 {
					// Biaya tes kesehatan dicatat terpisah dari biaya
					// balasan (kunci "__health__"), agar /biaya bisa
					// menampilkannya sebagai baris sendiri.
					a.mu.Lock()
					a.recordHealthUsageLocked(cfg, promptTokens, completionTokens)
					a.mu.Unlock()
				}
			}
			a.healthMu.Lock()
			if a.modelHealth == nil {
				a.modelHealth = map[string]providerHealth{}
			}
			a.modelHealth[modelHealthKey(p.ID, model)] = h
			a.healthMu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(modelHealthGap):
			}
		}
	}
}

// modelHealthLoop menjalankan checkModelHealthOnce berkala sesuai
// interval pengaturan sampai aplikasi ditutup. Cek pertama 10 detik
// sesudah mulai, lalu tiap interval (dibaca ulang tiap putaran).
func (a *App) modelHealthLoop() {
	select {
	case <-a.ctx.Done():
		return
	case <-time.After(10 * time.Second):
	}
	for {
		if a.modelHealthInterval() > 0 {
			a.checkModelHealthOnce(a.ctx)
		}
		interval := a.modelHealthInterval()
		if interval <= 0 {
			// Mati: periksa lagi pengaturannya semenit lagi.
			interval = time.Minute
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// modelKnownDead melaporkan apakah cek berkala terakhir menandai
// model ini mati pada provider dengan BaseURL cfg. Belum pernah
// dicek berarti tidak diketahui (false).
func (a *App) modelKnownDead(cfg settings, model string) bool {
	a.mu.Lock()
	providerID := ""
	for _, p := range a.data.Providers {
		if p.BaseURL == cfg.BaseURL {
			providerID = p.ID
			break
		}
	}
	a.mu.Unlock()
	if providerID == "" {
		return false
	}
	h, ok := a.modelHealthOf(providerID, model)
	return ok && !h.OK
}

// logFallbackUse mencatat pemakaian (atau lewatan) model cadangan ke
// log proses agar terlihat di audit.
func (a *App) logFallbackUse(member seat, model string, skipped bool) {
	summary := "model cadangan " + model + " dipakai untuk kursi " + member.Name
	if skipped {
		summary = "model cadangan " + model + " dilewati (diketahui mati) untuk kursi " + member.Name
	}
	a.logEvent(eventLogEntry{
		Kind: "seat", SeatCode: member.Code, SeatName: member.Name,
		Summary: summary, OK: boolPtr(!skipped),
		Detail: map[string]any{"model": model, "fallback": true, "skipped": skipped},
	})
}

// workerPollFreshFor adalah batas kesegaran poll pekerja antrean Muse:
// hook pekerja mem-poll tiap ~30 detik, jadi 2 menit memberi ruang longgar.
const workerPollFreshFor = 2 * time.Minute

// noteWorkerPoll mencatat waktu pekerja antrean Muse terakhir terlihat
// (poll GET /api/queue/muse). Dipakai status kursi Muse.
func (a *App) noteWorkerPoll() {
	a.healthMu.Lock()
	a.workerLastPoll = time.Now()
	a.healthMu.Unlock()
}

// museSeatHealth menurunkan kesehatan kursi Muse dari kesegaran poll
// pekerja antrean: segar = sehat, basi = bermasalah, belum pernah = nil.
func (a *App) museSeatHealth() *providerHealth {
	a.healthMu.Lock()
	last := a.workerLastPoll
	a.healthMu.Unlock()
	if last.IsZero() {
		return nil
	}
	h := &providerHealth{CheckedAt: last.UTC().Format("2006-01-02T15:04:05.000Z")}
	if time.Since(last) <= workerPollFreshFor {
		h.OK = true
	} else {
		h.Error = "Pekerja antrean Muse tidak terlihat sejak " + last.UTC().Format("15:04") + " UTC"
	}
	return h
}

// seatProviderLocked menentukan provider yang melayani kursi gateway:
// awalan alias pada model (alias/model) menang, selain itu provider aktif.
// Pemanggil wajib memegang a.mu.
func (d *data) seatProviderLocked(s seat) *gatewayProvider {
	model := ""
	if s.Model != nil {
		model = *s.Model
	}
	if prefix, rest, found := strings.Cut(model, "/"); found && prefix != "" && rest != "" {
		for i := range d.Providers {
			if d.Providers[i].Disabled {
				continue
			}
			if d.Providers[i].Alias != "" && d.Providers[i].Alias == prefix {
				return &d.Providers[i]
			}
		}
	}
	if d.Settings.ActiveProviderID != "" {
		if p := d.findProvider(d.Settings.ActiveProviderID); p != nil {
			return p
		}
	}
	if len(d.Providers) > 0 {
		return &d.Providers[0]
	}
	return nil
}

// seatHealthLocked menurunkan kesehatan satu kursi dari hasil cek provider
// terakhir (atau poll pekerja untuk kursi Muse). Nil = belum pernah dicek.
// Circuit breaker terbuka diperlakukan sebagai tidak sehat. Pemanggil
// wajib memegang a.mu.
func (a *App) seatHealthLocked(s seat) *providerHealth {
	if s.Provider == "muse" {
		return a.museSeatHealth()
	}
	p := a.data.seatProviderLocked(s)
	if p == nil {
		return nil
	}
	a.healthMu.Lock()
	h, ok := a.health[p.ID]
	a.healthMu.Unlock()
	// Kesehatan per model menimpa kesehatan provider: provider bisa
	// menjawab /models sementara model kursi mati. Model mati harus
	// terlihat bahkan sebelum cek provider pertama mengisi a.health.
	if s.Model != nil {
		_, resolved, err := a.data.resolveModelProviderLocked(a.data.Settings, *s.Model)
		if err != nil {
			slog.Warn("kesehatan per model dilewati: alias tidak dikenal", "seat", s.Code, "model", *s.Model, "error", err)
		} else if mh, found := a.modelHealthOf(p.ID, resolved); found && !mh.OK {
			mh.OK = false
			mh.Error = "Model " + resolved + " tidak sehat: " + mh.Error
			mh.Circuit = a.breakerState(p.BaseURL)
			return &mh
		}
	}
	if !ok {
		return nil
	}
	h.Circuit = a.breakerState(p.BaseURL)
	if h.Circuit == "open" && h.OK {
		h.OK = false
		if h.Error == "" {
			h.Error = "Circuit breaker provider terbuka karena kegagalan berurutan"
		}
	}
	return &h
}

// overlaySeatHealthLocked mengisi Health + Present (hijau) pada salinan
// kursi untuk state klien. Pemanggil wajib memegang a.mu.
func (a *App) overlaySeatHealthLocked(seats []seat) {
	for i := range seats {
		seats[i].Health = a.seatHealthLocked(seats[i])
		seats[i].Present = seats[i].Health != nil && seats[i].Health.OK
	}
}

// healthRecheckMinGap membatasi cek ulang sesudah kegagalan gateway agar
// provider yang sedang tumbang tidak dibanjiri permintaan /models.
const healthRecheckMinGap = 30 * time.Second

// scheduleHealthRecheck menjadwalkan cek kesehatan ulang (async) untuk
// provider dengan kunci breaker tertentu sesudah kegagalan gateway yang
// terhitung, maksimal sekali per healthRecheckMinGap per provider.
func (a *App) scheduleHealthRecheck(breakerKey string) {
	a.mu.Lock()
	var targets []gatewayProvider
	for _, p := range a.data.Providers {
		if breakerKeyForURL(p.BaseURL) == breakerKey {
			targets = append(targets, p)
		}
	}
	a.mu.Unlock()
	for _, p := range targets {
		a.healthMu.Lock()
		if a.healthRecheckAt == nil {
			a.healthRecheckAt = map[string]time.Time{}
		}
		last, seen := a.healthRecheckAt[p.ID]
		if seen && time.Since(last) < healthRecheckMinGap {
			a.healthMu.Unlock()
			continue
		}
		a.healthRecheckAt[p.ID] = time.Now()
		a.healthMu.Unlock()
		a.wg.Go(func() { a.checkProviderHealth(a.ctx, p) })
	}
}

// overlayHealth menyalin hasil kesehatan terakhir ke tampilan provider,
// termasuk status circuit breaker (fitur 7) dari BaseURL provider.
func (a *App) overlayHealth(views []gatewayProviderView) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	for i := range views {
		if h, ok := a.health[views[i].ID]; ok {
			health := h
			health.Circuit = a.breakerState(views[i].BaseURL)
			views[i].Health = &health
		}
		prefix := views[i].ID + "\x00"
		for key, mh := range a.modelHealth {
			if strings.HasPrefix(key, prefix) {
				if views[i].ModelHealth == nil {
					views[i].ModelHealth = map[string]providerHealth{}
				}
				views[i].ModelHealth[strings.TrimPrefix(key, prefix)] = mh
			}
		}
	}
}

const maxLatencyModels = 15

// latencyTest menguji model-model satu provider berurutan dengan
// completion kecil dan mengembalikan peringkat tercepat (fitur 10).
func (a *App) latencyTest(ctx context.Context, id string) (int, json.RawMessage, error) {
	a.mu.Lock()
	p := a.data.findProvider(id)
	if p == nil {
		a.mu.Unlock()
		return 0, nil, problem(404, "Provider tidak ditemukan.")
	}
	cfg := a.data.providerConfig(a.data.Settings, *p)
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	models, err := a.models(ctx, cfg)
	if err != nil {
		return 0, nil, err
	}
	if len(models) > maxLatencyModels {
		models = models[:maxLatencyModels]
	}
	type latencyResult struct {
		Model     string `json:"model"`
		OK        bool   `json:"ok"`
		LatencyMs int64  `json:"latencyMs"`
		Error     string `json:"error,omitempty"`
	}
	results := []latencyResult{}
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		ms, _, err := a.testOneModel(ctx, cfg, model)
		result := latencyResult{Model: model, OK: err == nil, LatencyMs: ms}
		if err != nil {
			result.Error = publicError(err)
		}
		results = append(results, result)
	}
	slices.SortStableFunc(results, func(a, b latencyResult) int {
		if a.OK != b.OK {
			if a.OK {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.LatencyMs, b.LatencyMs)
	})
	raw, err := json.Marshal(map[string]any{"providerId": id, "results": results})
	return 200, raw, err
}
