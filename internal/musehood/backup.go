package musehood

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
)

// backup mengunduh seluruh data (ruang, kursi, provider, pesan, preset,
// statistik) sebagai JSON. Kunci API tidak pernah ikut: semua key dikosongkan.
// backupJSONLocked menyusun isi cadangan (JSON) dengan semua rahasia
// dikosongkan. Dipakai handler GET /api/backup dan backup otomatis
// terjadwal (autobackup.go). Pemanggil wajib memegang a.mu.
func (a *App) backupJSONLocked() ([]byte, error) {
	d := a.data
	d.Providers = slices.Clone(d.Providers)
	for i := range d.Providers {
		d.Providers[i].APIKey = ""
	}
	d.Settings.APIKey = ""
	d.Settings.PINHash = ""
	d.Settings.TOTPSecret = ""
	d.Settings.TOTPLastCounter = 0
	d.Settings.APIToken = ""
	d.Settings.TelegramBotToken = ""
	d.Settings.GitHubToken = ""
	// Nilai env server MCP tidak ikut cadangan (hanya nama kuncinya).
	if len(d.Settings.MCPServers) > 0 {
		servers := slices.Clone(d.Settings.MCPServers)
		for i := range servers {
			if len(servers[i].Env) > 0 {
				env := make(map[string]string, len(servers[i].Env))
				for key := range servers[i].Env {
					env[key] = ""
				}
				servers[i].Env = env
			}
			if len(servers[i].Headers) > 0 {
				headers := make(map[string]string, len(servers[i].Headers))
				for key := range servers[i].Headers {
					headers[key] = ""
				}
				servers[i].Headers = headers
			}
		}
		d.Settings.MCPServers = servers
	}
	d.WorkerToken = ""
	return json.MarshalIndent(a.safeLocked(d), "", "  ")
}

func (a *App) backup(w http.ResponseWriter, r *http.Request) {
	if err := method(w, r, http.MethodGet); err != nil {
		a.writeJSON(w, r, 0, nil, err)
		return
	}
	a.mu.Lock()
	raw, err := a.backupJSONLocked()
	a.mu.Unlock()
	if err != nil {
		a.writeJSON(w, r, 0, nil, problem(500, "Gagal menyusun cadangan."))
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="cadangan-musehood.json"`)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Content-Encoding gzip transparan bagi browser: berkas yang
	// disimpan tetap JSON utuh, hanya transfernya yang lebih kecil.
	w.Write(compressJSONBody(w, r, append(raw, '\n')))
}

// restore mengganti seluruh data dengan isi file cadangan. Kunci API yang
// sudah tersimpan dipertahankan untuk provider dengan ID yang sama, karena
// file cadangan tidak memuat kunci.
func (a *App) restore(w http.ResponseWriter, r *http.Request) {
	if err := method(w, r, http.MethodPost); err != nil {
		a.writeJSON(w, r, 0, nil, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024*1024)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		a.writeJSON(w, r, 0, nil, problem(400, "Isi cadangan tidak dapat dibaca."))
		return
	}
	var incoming data
	if json.Unmarshal(raw, &incoming) != nil || len(incoming.Seats) < 7 || incoming.Messages == nil {
		a.writeJSON(w, r, 0, nil, problem(400, "File cadangan tidak valid."))
		return
	}
	for i, def := range defaultSeats {
		if incoming.Seats[i].Code != def.code {
			a.writeJSON(w, r, 0, nil, problem(400, "Urutan kursi cadangan tidak valid."))
			return
		}
	}
	for _, m := range incoming.Messages {
		if m == nil {
			a.writeJSON(w, r, 0, nil, problem(400, "Pesan cadangan tidak valid."))
			return
		}
	}
	for _, j := range incoming.Jobs {
		if j == nil || j.Index < 0 || j.Index > len(j.Steps) {
			a.writeJSON(w, r, 0, nil, problem(400, "Pekerjaan cadangan tidak valid."))
			return
		}
	}
	a.mu.Lock()
	for i := range incoming.Providers {
		if incoming.Providers[i].APIKey == "" {
			if old := a.data.findProvider(incoming.Providers[i].ID); old != nil {
				incoming.Providers[i].APIKey = old.APIKey
			}
		}
	}
	if incoming.Settings.APIKey == "" {
		if old := a.data.findProvider(incoming.Settings.ActiveProviderID); old != nil {
			incoming.Settings.APIKey = old.APIKey
		}
	}
	// Token GitHub tidak ikut cadangan; yang tersimpan di mesin ini
	// dipertahankan bila cadangan tidak membawanya.
	if incoming.Settings.GitHubToken == "" {
		incoming.Settings.GitHubToken = a.data.Settings.GitHubToken
	}
	// Token API eksternal dan token bot Telegram juga dikosongkan di
	// cadangan; tanpa penjagaan yang sama, restore diam-diam mematikan
	// API eksternal dan jembatan Telegram di mesin ini.
	if incoming.Settings.APIToken == "" {
		incoming.Settings.APIToken = a.data.Settings.APIToken
	}
	if incoming.Settings.TelegramBotToken == "" {
		incoming.Settings.TelegramBotToken = a.data.Settings.TelegramBotToken
	}
	// Nilai env server MCP yang kosong di cadangan diisi ulang dari
	// server bernama sama yang sudah tersimpan di mesin ini.
	for i := range incoming.Settings.MCPServers {
		for key, value := range incoming.Settings.MCPServers[i].Env {
			if value != "" {
				continue
			}
			for _, old := range a.data.Settings.MCPServers {
				if old.Name == incoming.Settings.MCPServers[i].Name {
					if oldValue, ok := old.Env[key]; ok {
						incoming.Settings.MCPServers[i].Env[key] = oldValue
					}
				}
			}
		}
		for key, value := range incoming.Settings.MCPServers[i].Headers {
			if value != "" {
				continue
			}
			for _, old := range a.data.Settings.MCPServers {
				if old.Name == incoming.Settings.MCPServers[i].Name {
					if oldValue, ok := old.Headers[key]; ok {
						incoming.Settings.MCPServers[i].Headers[key] = oldValue
					}
				}
			}
		}
	}
	// PIN dan token pekerja tidak ikut cadangan (backup selalu
	// mengosongkannya); yang aktif di mesin ini selalu dipertahankan agar
	// file restore yang disusun manual tidak bisa mengunci pemilik keluar
	// atau mengganti token pekerja.
	incoming.Settings.PINHash = a.data.Settings.PINHash
	// Secret TOTP juga tidak ikut cadangan; yang aktif di mesin ini
	// dipertahankan agar restore tidak diam-diam mematikan faktor
	// kedua.
	incoming.Settings.TOTPSecret = a.data.Settings.TOTPSecret
	incoming.Settings.TOTPLastCounter = a.data.Settings.TOTPLastCounter
	incoming.WorkerToken = a.data.WorkerToken
	incoming.migrateRooms()
	incoming.migrateProviders()
	// Server MCP dari cadangan disaring: hanya konfigurasi valid dan
	// maksimal maxMCPServers yang dipertahankan.
	{
		valid := incoming.Settings.MCPServers[:0]
		seen := map[string]bool{}
		for _, server := range incoming.Settings.MCPServers {
			if validateMCPServer(server) != nil || seen[server.Name] {
				continue
			}
			seen[server.Name] = true
			valid = append(valid, server)
			if len(valid) >= maxMCPServers {
				break
			}
		}
		incoming.Settings.MCPServers = valid
	}
	// Pekerjaan yang belum selesai dari cadangan tidak punya file antrean di
	// mesin ini; reset langkah aktifnya agar dijalankan ulang, bukan macet.
	for _, j := range incoming.Jobs {
		if j == nil || j.Status == "completed" || j.Index >= len(j.Steps) {
			continue
		}
		s := &j.Steps[j.Index]
		if s.QueueID != "" {
			s.QueueID = ""
			s.QueuedAt = ""
			s.Status = "pending"
			for _, m := range incoming.Messages {
				if m.ID == s.MessageID {
					m.QueueID = ""
					m.Status = "typing"
					m.StatusText = "Menunggu dijalankan ulang setelah pemulihan…"
				}
			}
		}
	}
	for j, cancel := range a.running {
		cancel()
		delete(a.running, j)
	}
	previous := a.data.clone()
	a.data = incoming
	if err := a.saveLocked(); err != nil {
		a.data = previous
		a.mu.Unlock()
		a.writeJSON(w, r, 0, nil, err)
		return
	}
	a.rememberAllSecretsLocked(a.data)
	_ = a.cancelQueueLocked()
	a.tickLocked()
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("{\"ok\":true}\n"))
}
