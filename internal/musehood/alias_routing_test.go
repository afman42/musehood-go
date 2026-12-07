package musehood

import "testing"

// Model kursi berformat "alias/model" diarahkan ke provider dengan alias itu
// dan dikirim tanpa awalan; nama model tanpa awalan alias tetap utuh ke
// provider aktif.
func TestResolveModelProviderAlias(t *testing.T) {
	d := &data{Providers: []gatewayProvider{
		{ID: "p1", Name: "cm-cli", Alias: "cmc", BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", Protocol: "openai"},
		{ID: "p2", Name: "rs", Alias: "rs", BaseURL: "https://api.samp.team/v1", APIKey: "k2", Protocol: "openai"},
		{ID: "p3", Name: "tanpa-alias", BaseURL: "https://example.com/v1", APIKey: "k3", Protocol: "openai"},
	}}
	active := settings{BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", ProviderName: "cm-cli", GatewayProtocol: "openai"}

	// Alias provider aktif: awalan dibuang, konfigurasi provider itu dipakai.
	cfg, model, err := d.resolveModelProviderLocked(active, "cmc/meta/muse-spark-open")
	if err != nil || model != "meta/muse-spark-open" || cfg.ProviderName != "cm-cli" {
		t.Fatalf("alias aktif: model=%q provider=%q err=%v", model, cfg.ProviderName, err)
	}
	// Alias provider lain: panggilan diarahkan ke provider tersebut.
	cfg, model, err = d.resolveModelProviderLocked(active, "rs/qwen3.8-omni-flash")
	if err != nil || model != "qwen3.8-omni-flash" || cfg.ProviderName != "rs" || cfg.BaseURL != "https://api.samp.team/v1" {
		t.Fatalf("alias lain: model=%q provider=%q base=%q err=%v", model, cfg.ProviderName, cfg.BaseURL, err)
	}
	// Nama model mengandung "/" tetapi awalannya bukan alias: utuh ke provider aktif.
	cfg, model, err = d.resolveModelProviderLocked(active, "deepseek/deepseek-v4-flash")
	if err != nil || model != "deepseek/deepseek-v4-flash" || cfg.ProviderName != "cm-cli" {
		t.Fatalf("tanpa alias: model=%q provider=%q err=%v", model, cfg.ProviderName, err)
	}
	// Tanpa garis miring: utuh.
	cfg, model, err = d.resolveModelProviderLocked(active, "gpt-6.1-sol")
	if err != nil || model != "gpt-6.1-sol" || cfg.ProviderName != "cm-cli" {
		t.Fatalf("polos: model=%q provider=%q err=%v", model, cfg.ProviderName, err)
	}
	// Awalan alias tetapi sisa kosong: utuh (tidak diarahkan).
	cfg, model, err = d.resolveModelProviderLocked(active, "rs/")
	if err != nil || model != "rs/" || cfg.ProviderName != "cm-cli" {
		t.Fatalf("sisa kosong: model=%q provider=%q err=%v", model, cfg.ProviderName, err)
	}
	// Setting non-koneksi harus ikut terbawa saat diarahkan ke provider
	// lain (regresi heavy test 4: MaxToolRounds hilang -> selalu bawaan).
	withRounds := active
	withRounds.MaxToolRounds = 3
	cfg, _, err = d.resolveModelProviderLocked(withRounds, "rs/qwen3.8-omni-flash")
	if err != nil || cfg.MaxToolRounds != 3 || cfg.maxToolRounds() != 3 {
		t.Fatalf("MaxToolRounds hilang saat routing alias: %d err=%v", cfg.MaxToolRounds, err)
	}
}

// Fix 8: awalan yang bukan alias provider mana pun tidak lagi diam-diam
// dikirim utuh ke provider aktif. Bila daftar model provider aktif
// sudah pernah diambil, model yang tidak ada di daftar itu ditolak
// dengan error jelas; nama model ber-slash yang memang ada di daftar
// tetap lolos; bila daftar belum pernah diambil, lolos seperti lama
// (fail-open) dengan peringatan log.
func TestResolveModelProviderUnknownAliasErrors(t *testing.T) {
	d := &data{
		Providers: []gatewayProvider{
			{ID: "p1", Name: "cm-cli", Alias: "cmc", BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", Protocol: "openai"},
			{ID: "p2", Name: "rs", Alias: "rs", BaseURL: "https://api.samp.team/v1", APIKey: "k2", Protocol: "openai"},
		},
		Connection: &connection{Models: []string{"deepseek/deepseek-v4-flash", "gpt-6.1-sol"}},
	}
	active := settings{BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", ProviderName: "cm-cli", GatewayProtocol: "openai"}

	// Alias typo: bukan alias, tidak ada di daftar model → error.
	if _, _, err := d.resolveModelProviderLocked(active, "typo/model-x"); err == nil {
		t.Fatal("alias tidak dikenal harus error bila daftar model sudah dikenal")
	}
	// Nama model ber-slash yang ada di daftar provider aktif → lolos.
	cfg, model, err := d.resolveModelProviderLocked(active, "deepseek/deepseek-v4-flash")
	if err != nil || model != "deepseek/deepseek-v4-flash" || cfg.ProviderName != "cm-cli" {
		t.Fatalf("model slash di daftar: model=%q provider=%q err=%v", model, cfg.ProviderName, err)
	}
	// Tanpa garis miring: utuh, tanpa error.
	if _, model, err := d.resolveModelProviderLocked(active, "gpt-6.1-sol"); err != nil || model != "gpt-6.1-sol" {
		t.Fatalf("polos: model=%q err=%v", model, err)
	}
}

func TestResolveModelProviderEmptyModelListFailsOpen(t *testing.T) {
	d := &data{Providers: []gatewayProvider{
		{ID: "p1", Name: "cm-cli", Alias: "cmc", BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", Protocol: "openai"},
	}}
	active := settings{BaseURL: "http://127.0.0.1:7199/v1", APIKey: "local", ProviderName: "cm-cli", GatewayProtocol: "openai"}
	// Daftar model belum pernah diambil: lolos seperti lama.
	if _, model, err := d.resolveModelProviderLocked(active, "typo/model-x"); err != nil || model != "typo/model-x" {
		t.Fatalf("daftar kosong harus fail-open: model=%q err=%v", model, err)
	}
}
