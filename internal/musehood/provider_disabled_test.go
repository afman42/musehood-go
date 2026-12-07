package musehood

import "testing"

// TestProviderDisabled menguji flag nonaktif provider: provider yang
// dinonaktifkan tetap terdaftar (key tersimpan), tidak bisa diaktifkan,
// provider aktif tidak bisa dinonaktifkan, dan resolusi alias/model kursi
// melewati provider nonaktif.
func TestProviderDisabled(t *testing.T) {
	f := setup(t, nil)
	list := providerList(t, f)
	first := list[0].(map[string]any)
	firstID := first["id"].(string)
	if first["disabled"] != false {
		t.Fatalf("provider awal disabled = %#v, mau false", first["disabled"])
	}

	// Provider aktif tidak boleh dinonaktifkan.
	f.api("POST", "/api/providers/"+firstID, object{"disabled": true}, 400)

	// Buat provider kedua beralias, lalu nonaktifkan.
	created := f.api("POST", "/api/providers", object{"name": "Cadangan", "alias": "cd", "baseUrl": "https://cadangan.invalid/v1", "apiKey": "kunci-cadangan-123", "protocol": "openai"}, 201)
	secondID := created["id"].(string)
	if created["disabled"] != false {
		t.Fatalf("provider baru disabled = %#v, mau false", created["disabled"])
	}
	updated := f.api("POST", "/api/providers/"+secondID, object{"disabled": true}, 200)
	if updated["disabled"] != true || updated["hasApiKey"] != true || updated["active"] != false {
		t.Fatalf("provider nonaktif = %#v", updated)
	}
	// Masih terdaftar di daftar (tidak dihapus) dengan status nonaktif.
	view := providerByID(t, providerList(t, f), secondID)
	if view["disabled"] != true {
		t.Fatalf("daftar provider disabled = %#v", view["disabled"])
	}

	// Provider nonaktif tidak bisa diaktifkan sebagai provider aktif.
	f.api("POST", "/api/providers/"+secondID+"/activate", object{}, 400)

	// Resolusi alias/model melewati provider nonaktif: model "cd/apa"
	// tidak diarahkan ke provider cadangan.
	f.app.mu.Lock()
	cfg, model, err := f.app.data.resolveModelProviderLocked(f.app.data.Settings, "cd/model-uji")
	f.app.mu.Unlock()
	if err != nil || model != "cd/model-uji" || cfg.BaseURL == "https://cadangan.invalid/v1" {
		t.Fatalf("resolusi alias nonaktif = model %q baseUrl %q err=%v", model, cfg.BaseURL, err)
	}

	// Aktifkan kembali (disabled=false): resolusi alias bekerja lagi dan
	// provider bisa diaktifkan.
	f.api("POST", "/api/providers/"+secondID, object{"disabled": false}, 200)
	f.app.mu.Lock()
	cfg, model, err = f.app.data.resolveModelProviderLocked(f.app.data.Settings, "cd/model-uji")
	f.app.mu.Unlock()
	if err != nil || model != "model-uji" || cfg.BaseURL != "https://cadangan.invalid/v1" {
		t.Fatalf("resolusi alias aktif = model %q baseUrl %q err=%v", model, cfg.BaseURL, err)
	}
	f.api("POST", "/api/providers/"+secondID+"/activate", object{}, 200)
	if providerByID(t, providerList(t, f), secondID)["active"] != true {
		t.Fatal("provider cadangan harus aktif setelah diaktifkan kembali")
	}
}
