package musehood

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
)

// migrateProviders menaikkan konfigurasi gateway tunggal lama menjadi daftar
// provider. Dijalankan setiap kali data dimuat sehingga data.json lama tetap
// bisa dibaca; hasilnya menetap saat data berikutnya disimpan (New juga
// menyimpan saat startup).
func (d *data) migrateProviders() {
	if len(d.Providers) == 0 && strings.TrimSpace(d.Settings.BaseURL) != "" {
		name := strings.TrimSpace(d.Settings.ProviderName)
		if name == "" {
			if u, err := url.Parse(d.Settings.BaseURL); err == nil && u.Hostname() != "" {
				name = u.Hostname()
			} else {
				name = "Gateway Utama"
			}
		}
		proto := d.Settings.GatewayProtocol
		if proto == "" {
			proto = "openai"
		}
		if !validProtocols[proto] {
			proto = "openai"
		}
		d.Providers = []gatewayProvider{{ID: "prov-utama", Name: name, BaseURL: strings.TrimRight(d.Settings.BaseURL, "/"), APIKey: d.Settings.APIKey, Protocol: proto}}
		d.Settings.ActiveProviderID = "prov-utama"
	}
	for i := range d.Providers {
		if !validProtocols[d.Providers[i].Protocol] {
			d.Providers[i].Protocol = "openai"
		}
	}
	if len(d.Providers) > 0 {
		active := d.findProvider(d.Settings.ActiveProviderID)
		if active == nil {
			d.Settings.ActiveProviderID = d.Providers[0].ID
			active = &d.Providers[0]
		}
		d.syncSettingsFromProvider(*active)
	} else {
		d.Settings.ActiveProviderID = ""
		d.Settings.BaseURL = ""
		d.Settings.APIKey = ""
		d.Settings.ProviderName = ""
		d.Settings.GatewayProtocol = ""
	}
}

func (d *data) findProvider(id string) *gatewayProvider {
	for i := range d.Providers {
		if d.Providers[i].ID == id {
			return &d.Providers[i]
		}
	}
	return nil
}

// syncSettingsFromProvider menyalin konfigurasi provider aktif ke settings
// tunggal yang dipakai engine gateway, supaya jalur chat lama tidak berubah.
func (d *data) syncSettingsFromProvider(p gatewayProvider) {
	d.Settings.BaseURL = p.BaseURL
	d.Settings.APIKey = p.APIKey
	d.Settings.ProviderName = p.Name
	d.Settings.GatewayProtocol = p.Protocol
	d.Settings.ActiveProviderID = p.ID
}

// providerConfig membangun settings untuk panggilan gateway ke satu provider.
// providerConfig menyalin setting dasar lalu menimpa field koneksi dari
// provider p. Setting lain (MaxToolRounds, MCPServers, dsb.) HARUS ikut
// terbawa — sebelumnya struct kosong membuat kursi beralias selalu
// memakai bawaan (heavy test 4: batas putaran 1 tidak pernah berlaku).
func (d *data) providerConfig(base settings, p gatewayProvider) settings {
	base.BaseURL = p.BaseURL
	base.APIKey = p.APIKey
	base.ProviderName = p.Name
	base.GatewayProtocol = p.Protocol
	return base
}

// resolveModelProviderLocked memeriksa awalan "alias/" pada nama model kursi.
// Bila awalan cocok dengan alias provider terdaftar, panggilan gateway memakai
// konfigurasi provider itu dan nama model tanpa awalan — jadi model kursi
// ditulis "alias/model" dan alias menentukan providernya. Bila awalan bukan
// alias mana pun, model TIDAK lagi diam-diam dikirim utuh ke provider aktif
// (Fix 8): nama model ber-slash yang memang ada di daftar /v1/models
// provider aktif tetap lolos utuh, tetapi bila daftar itu sudah dikenal dan
// model tidak ada di dalamnya, kembalikan error jelas (kemungkinan besar
// alias salah ketik). Bila daftar model belum pernah diambil, tidak ada yang
// bisa memverifikasi — lolos seperti lama dengan peringatan log (fail-open).
// Pemanggil wajib memegang a.mu.
func (d *data) resolveModelProviderLocked(cfg settings, model string) (settings, string, error) {
	prefix, rest, found := strings.Cut(model, "/")
	if !found || prefix == "" || rest == "" {
		return cfg, model, nil
	}
	for i := range d.Providers {
		if d.Providers[i].Disabled {
			continue
		}
		if d.Providers[i].Alias != "" && d.Providers[i].Alias == prefix {
			return d.providerConfig(cfg, d.Providers[i]), rest, nil
		}
	}
	if d.Connection != nil && len(d.Connection.Models) > 0 {
		if slices.Contains(d.Connection.Models, model) {
			return cfg, model, nil
		}
		return cfg, model, fmt.Errorf("alias %q tidak dikenal dan model %q tidak ada di daftar model provider aktif %q; periksa awalan alias/model kursi", prefix, model, cfg.ProviderName)
	}
	slog.Warn("alias model tidak dikenal dan daftar model provider aktif belum pernah diambil; dikirim utuh ke provider aktif", "model", model, "provider", cfg.ProviderName)
	return cfg, model, nil
}

func (d *data) providerView(p gatewayProvider) gatewayProviderView {
	return gatewayProviderView{ID: p.ID, Name: p.Name, Alias: p.Alias, BaseURL: p.BaseURL, Protocol: p.Protocol, HasAPIKey: p.APIKey != "", Active: p.ID == d.Settings.ActiveProviderID, Disabled: p.Disabled, PriceInputPer1M: p.PriceInputPer1M, PriceOutputPer1M: p.PriceOutputPer1M, DailyLimitUSD: p.DailyLimitUSD}
}

func (d *data) providerViews() []gatewayProviderView {
	views := []gatewayProviderView{}
	for _, p := range d.Providers {
		views = append(views, d.providerView(p))
	}
	return views
}

func validateProviderName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || jsLength(name) > 80 || badName.MatchString(name) {
		return problem(400, "Nama provider wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
	}
	return nil
}

func validateProviderAPIKey(key string) error {
	if jsLength(key) > 4096 || badSetting.MatchString(key) {
		return problem(400, "API key tidak valid.")
	}
	return nil
}

func newProviderID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "prov-" + hex.EncodeToString(b[:])
}

type providerInput struct {
	Name             *string  `json:"name"`
	Alias            *string  `json:"alias"`
	BaseURL          *string  `json:"baseUrl"`
	APIKey           *string  `json:"apiKey"`
	Protocol         *string  `json:"protocol"`
	PriceInputPer1M  *float64 `json:"priceInputPer1M"`
	PriceOutputPer1M *float64 `json:"priceOutputPer1M"`
	DailyLimitUSD    *float64 `json:"dailyLimitUsd"`
	Disabled         *bool    `json:"disabled"`
	ClearAPIKey      bool     `json:"clearApiKey"`
}

func validatePrice(value *float64) error {
	if value == nil {
		return nil
	}
	if *value < 0 || *value > 100000 {
		return problem(400, "Harga token harus antara 0 dan 100000 USD per 1 juta token.")
	}
	return nil
}

// validateProviderAlias memeriksa alias provider: label pembeda singkat yang
// ditampilkan sebagai awalan nama model (mis. "xc/gpt-6.1-sol"). Kosong
// berarti tanpa alias.
func validateProviderAlias(alias string) error {
	if alias == "" {
		return nil
	}
	if jsLength(alias) > 40 || strings.ContainsAny(alias, "/@ \t\r\n\x00") || badName.MatchString(alias) {
		return problem(400, "Alias provider maksimal 40 karakter, tanpa spasi, @, atau /.")
	}
	return nil
}

func (a *App) createProviderLocked(input providerInput) (gatewayProviderView, error) {
	if input.Name == nil || input.BaseURL == nil || input.Protocol == nil {
		return gatewayProviderView{}, problem(400, "Nama, Base URL, dan protokol provider wajib diisi.")
	}
	name := strings.TrimSpace(*input.Name)
	if err := validateProviderName(name); err != nil {
		return gatewayProviderView{}, err
	}
	alias := ""
	if input.Alias != nil {
		alias = strings.TrimSpace(*input.Alias)
		if err := validateProviderAlias(alias); err != nil {
			return gatewayProviderView{}, err
		}
	}
	base, err := normalizeProviderBaseURL(*input.BaseURL)
	if err != nil {
		return gatewayProviderView{}, err
	}
	proto := strings.TrimSpace(*input.Protocol)
	if proto == "" {
		proto = "openai"
	}
	if err := validateProviderProtocol(proto); err != nil {
		return gatewayProviderView{}, err
	}
	key := ""
	if input.APIKey != nil {
		key = strings.TrimSpace(*input.APIKey)
		if err := validateProviderAPIKey(key); err != nil {
			return gatewayProviderView{}, err
		}
	}
	if key == "" && proto != "ollama" {
		return gatewayProviderView{}, problem(400, "API key wajib diisi kecuali protokol Ollama.")
	}
	p := gatewayProvider{ID: newProviderID(), Name: name, Alias: alias, BaseURL: base, APIKey: key, Protocol: proto}
	if err := applyProviderPricing(&p, input); err != nil {
		return gatewayProviderView{}, err
	}
	if input.Disabled != nil {
		p.Disabled = *input.Disabled
	}
	next := a.data
	next.Providers = append(slices.Clone(next.Providers), p)
	if len(next.Providers) == 1 {
		// Provider pertama otomatis menjadi provider aktif, jadi tidak
		// boleh lahir dalam keadaan nonaktif.
		p.Disabled = false
		next.Providers[0].Disabled = false
		next.syncSettingsFromProvider(p)
		next.Connection = nil
	}
	a.rememberKeyLocked(key)
	if err := a.persistLocked(next); err != nil {
		return gatewayProviderView{}, err
	}
	a.data = next
	return next.providerView(p), nil
}

func (a *App) updateProviderLocked(id string, input providerInput) (gatewayProviderView, error) {
	next := a.data
	next.Providers = slices.Clone(next.Providers)
	p := next.findProvider(id)
	if p == nil {
		return gatewayProviderView{}, problem(404, "Provider tidak ditemukan.")
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if err := validateProviderName(name); err != nil {
			return gatewayProviderView{}, err
		}
		p.Name = name
	}
	if input.Alias != nil {
		alias := strings.TrimSpace(*input.Alias)
		if err := validateProviderAlias(alias); err != nil {
			return gatewayProviderView{}, err
		}
		p.Alias = alias
	}
	if input.BaseURL != nil {
		base, err := normalizeProviderBaseURL(*input.BaseURL)
		if err != nil {
			return gatewayProviderView{}, err
		}
		p.BaseURL = base
	}
	if input.Protocol != nil {
		proto := strings.TrimSpace(*input.Protocol)
		if proto == "" {
			proto = "openai"
		}
		if err := validateProviderProtocol(proto); err != nil {
			return gatewayProviderView{}, err
		}
		p.Protocol = proto
	}
	if input.ClearAPIKey {
		p.APIKey = ""
	} else if input.APIKey != nil && *input.APIKey != "" && !strings.HasPrefix(*input.APIKey, "••••") {
		key := strings.TrimSpace(*input.APIKey)
		if err := validateProviderAPIKey(key); err != nil {
			return gatewayProviderView{}, err
		}
		p.APIKey = key
	}
	if p.APIKey == "" && p.Protocol != "ollama" {
		return gatewayProviderView{}, problem(400, "API key wajib diisi kecuali protokol Ollama.")
	}
	if err := applyProviderPricing(p, input); err != nil {
		return gatewayProviderView{}, err
	}
	if input.Disabled != nil {
		if *input.Disabled && p.ID == next.Settings.ActiveProviderID {
			return gatewayProviderView{}, problem(400, "Provider aktif tidak bisa dinonaktifkan; aktifkan provider lain dulu.")
		}
		p.Disabled = *input.Disabled
	}
	changed := false
	if p.ID == next.Settings.ActiveProviderID {
		if next.Settings.BaseURL != p.BaseURL || next.Settings.APIKey != p.APIKey || next.Settings.ProviderName != p.Name || next.Settings.GatewayProtocol != p.Protocol {
			changed = true
		}
		next.syncSettingsFromProvider(*p)
	}
	if changed {
		next.Connection = nil
	}
	a.rememberKeyLocked(p.APIKey)
	if err := a.persistLocked(next); err != nil {
		return gatewayProviderView{}, err
	}
	a.data = next
	return next.providerView(*p), nil
}

func (a *App) deleteProviderLocked(id string) error {
	next := a.data
	idx := -1
	for i := range next.Providers {
		if next.Providers[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return problem(404, "Provider tidak ditemukan.")
	}
	wasActive := next.Providers[idx].ID == next.Settings.ActiveProviderID
	kept := slices.Clone(next.Providers[:idx])
	next.Providers = append(kept, next.Providers[idx+1:]...)
	if wasActive {
		next.Connection = nil
		if len(next.Providers) > 0 {
			next.syncSettingsFromProvider(next.Providers[0])
		} else {
			next.Settings.ActiveProviderID = ""
			next.Settings.BaseURL = ""
			next.Settings.APIKey = ""
			next.Settings.ProviderName = ""
			next.Settings.GatewayProtocol = ""
		}
	}
	if err := a.persistLocked(next); err != nil {
		return err
	}
	a.data = next
	// Bersihkan catatan health in-memory provider yang dihapus agar peta
	// tidak menumpuk entri yatim.
	a.healthMu.Lock()
	delete(a.health, id)
	a.healthMu.Unlock()
	return nil
}

func (a *App) activateProviderLocked(id string) error {
	next := a.data
	p := next.findProvider(id)
	if p == nil {
		return problem(404, "Provider tidak ditemukan.")
	}
	if p.Disabled {
		return problem(400, "Provider nonaktif tidak bisa diaktifkan; aktifkan kembali (disabled=false) dulu.")
	}
	if next.Settings.ActiveProviderID != p.ID {
		next.syncSettingsFromProvider(*p)
		next.Connection = nil
	}
	if err := a.persistLocked(next); err != nil {
		return err
	}
	a.data = next
	return nil
}
