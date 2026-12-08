package musehood

import "fmt"

// Batas belanja provider (launch-checks): tiap provider terdaftar bisa
// diberi batas biaya harian (DailyLimitUSD). Biaya dihitung dari token
// yang tercatat pada panggilan sukses memakai harga token provider.
// Batas 0 berarti tanpa batas. Sejak v1.12.26, panggilan streaming
// juga mencatat token (dulu `recordStat` menerima 0,0 pada jalur
// stream), jadi biayanya ikut terhitung — batas ini tetap penjaga
// kasar, bukan meteran persis.

// providerForConfig mencari provider terdaftar yang cocok dengan cfg
// gateway: nama/alias sama dengan cfg.ProviderName, atau BaseURL sama.
// Nil bila tidak ada (mis. koneksi utama settings tanpa provider
// terdaftar) — batas belanja hanya berlaku untuk provider terdaftar.
func (d *data) providerForConfig(cfg settings) *gatewayProvider {
	if cfg.ProviderName != "" {
		for i := range d.Providers {
			p := &d.Providers[i]
			if p.Name == cfg.ProviderName || (p.Alias != "" && p.Alias == cfg.ProviderName) {
				return p
			}
		}
	}
	if cfg.BaseURL != "" {
		for i := range d.Providers {
			if d.Providers[i].BaseURL == cfg.BaseURL {
				return &d.Providers[i]
			}
		}
	}
	return nil
}

// providerSpendBlocked menolak panggilan model baru bila biaya provider
// hari ini sudah mencapai DailyLimitUSD provider itu.
func (a *App) providerSpendBlocked(cfg settings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.data.providerForConfig(cfg)
	if p == nil || p.DailyLimitUSD <= 0 {
		return nil
	}
	day := a.data.ProviderDailyUsage[dailyUsageKey()]
	if day == nil {
		return nil
	}
	usage := day[p.ID]
	if usage != nil && usage.CostUSD >= p.DailyLimitUSD {
		return problem(429, fmt.Sprintf("Batas belanja harian provider %s ($%.2f) sudah tercapai hari ini (terpakai $%.2f). Naikkan batasnya di Pengaturan atau tunggu besok.", p.Name, p.DailyLimitUSD, usage.CostUSD))
	}
	return nil
}

// validateDailyLimit memeriksa batas belanja harian provider.
func validateDailyLimit(value *float64) error {
	if value == nil {
		return nil
	}
	if *value < 0 || *value > 100000 {
		return problem(400, "Batas belanja harian harus antara 0 dan 100000 USD (0 = tanpa batas).")
	}
	return nil
}

// applyProviderPricing memvalidasi lalu menerapkan harga token dan batas
// belanja harian dari input provider (dipakai buat dan ubah provider).
func applyProviderPricing(p *gatewayProvider, input providerInput) error {
	if err := validatePrice(input.PriceInputPer1M); err != nil {
		return err
	}
	if err := validatePrice(input.PriceOutputPer1M); err != nil {
		return err
	}
	if err := validateDailyLimit(input.DailyLimitUSD); err != nil {
		return err
	}
	if input.PriceInputPer1M != nil {
		p.PriceInputPer1M = *input.PriceInputPer1M
	}
	if input.PriceOutputPer1M != nil {
		p.PriceOutputPer1M = *input.PriceOutputPer1M
	}
	if input.DailyLimitUSD != nil {
		p.DailyLimitUSD = *input.DailyLimitUSD
	}
	return nil
}
