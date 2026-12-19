package musehood

import (
	"bytes"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
)

func (a *App) rememberKeyLocked(key string) {
	if key != "" && !slices.Contains(a.secrets, key) {
		a.secrets = append(a.secrets, key)
		slices.SortStableFunc(a.secrets, func(s, t string) int { return len(t) - len(s) })
		pairs := make([]string, 0, 4*len(a.secrets))
		const hidden = "[RAHASIA DISEMBUNYIKAN]"
		for _, s := range a.secrets {
			pairs = append(pairs, s, hidden, url.QueryEscape(s), hidden)
			for _, escapeHTML := range []bool{true, false} {
				var b bytes.Buffer
				encoder := json.NewEncoder(&b)
				encoder.SetEscapeHTML(escapeHTML)
				_ = encoder.Encode(s)
				escaped := b.String()[1 : b.Len()-2]
				if escaped != s {
					pairs = append(pairs, escaped, hidden)
				}
			}
		}
		a.redactor = strings.NewReplacer(pairs...)
	}
}

// rememberAllSecretsLocked mendaftarkan semua rahasia tersimpan ke
// redactor. Satu daftar ini dipakai saat proses mulai dan saat
// cadangan dipulihkan, agar rahasia baru tidak terdaftar di satu
// jalur saja. APIToken sengaja tidak didaftarkan: token itu harus
// bisa ditampilkan sekali oleh endpoint regenerate (fitur 42), dan
// bidangnya tetap dikosongkan di state dan cadangan.
func (a *App) rememberAllSecretsLocked(d data) {
	a.rememberKeyLocked(d.Settings.APIKey)
	a.rememberKeyLocked(d.Settings.PINHash)
	a.rememberKeyLocked(d.Settings.TelegramBotToken)
	a.rememberKeyLocked(d.Settings.TOTPSecret)
	a.rememberKeyLocked(d.Settings.GitHubToken)
	a.rememberKeyLocked(d.WorkerToken)
	for _, provider := range d.Providers {
		a.rememberKeyLocked(provider.APIKey)
	}
	for _, server := range d.Settings.MCPServers {
		for _, value := range server.Env {
			a.rememberKeyLocked(value)
		}
		for _, value := range server.Headers {
			a.rememberKeyLocked(value)
		}
	}
}

func (a *App) redactLocked(s string) string {
	if a.redactor == nil {
		return s
	}
	return a.redactor.Replace(s)
}

// Walk JSON string values so a key resembling a property name or a JSON literal
// cannot corrupt the wire format. Called with the app mutex held.
func (a *App) safeLocked(input any) any {
	if a.redactor == nil {
		return input
	}
	raw, _ := json.Marshal(input)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	_ = decoder.Decode(&value)
	var visit func(any) any
	visit = func(v any) any {
		switch x := v.(type) {
		case string:
			return a.redactLocked(x)
		case []any:
			for i, item := range x {
				x[i] = visit(item)
			}
		case map[string]any:
			for k, item := range x {
				x[k] = visit(item)
			}
		}
		return v
	}
	return visit(value)
}
func (a *App) stateLocked() any {
	d := a.data
	// Salin kursi sebelum mengisi DefaultPrompt agar nilai turunan ini tidak
	// bocor ke data tersimpan (irisan Seats berbagi array dengan a.data).
	d.Seats = slices.Clone(d.Seats)
	for i := range d.Seats {
		d.Seats[i].DefaultPrompt = defaultPromptFor(d.Seats[i])
	}
	// Kesehatan kursi diturunkan dari hasil cek provider terakhir agar
	// titik hijau/merah/abu di UI jujur; Present pada salinan ini berarti
	// "sehat" (hijau) dan dipakai hitungan Hadir di header.
	a.overlaySeatHealthLocked(d.Seats)
	// Klien hanya menerima tampilan provider yang aman (hasApiKey/active)
	// lewat field Providers di bawah; provider mentah beserta key-nya
	// tidak pernah masuk tampilan state.
	views := d.providerViews()
	a.overlayHealth(views)
	// Tampilan klien hanya memuat pesan ruang aktif pada branch aktif
	// (fitur 14); pesan ruang/branch lain tetap tersimpan.
	if active := d.activeRoom(); active != nil {
		filtered := make([]*message, 0, len(d.Messages))
		for _, m := range d.Messages {
			if m.RoomID == active.ID && m.branchID() == active.activeBranch() {
				filtered = append(filtered, m)
			}
		}
		d.Messages = filtered
	}
	key := []rune(d.Settings.APIKey)
	masked := ""
	if len(key) > 0 {
		masked = "••••••••"
		if len(key) > 4 {
			masked += string(key[len(key)-4:])
		}
	}
	d.Settings.APIKey = masked
	// Rahasia aplikasi tidak pernah keluar lewat state: hash PIN, token
	// pekerja, token API eksternal, token bot Telegram, dan log audit
	// tool (diakses lewat endpoint khusus).
	hasPin := d.Settings.PINHash != ""
	hasTotp := d.Settings.TOTPSecret != ""
	hasTelegramToken := d.Settings.TelegramBotToken != ""
	hasGithubToken := d.Settings.GitHubToken != ""
	d.Settings.PINHash = ""
	d.Settings.TOTPSecret = ""
	d.Settings.APIToken = ""
	d.Settings.TelegramBotToken = ""
	d.Settings.GitHubToken = ""
	// Nilai env server MCP tidak pernah keluar lewat state (hanya nama
	// kuncinya); salin irisan + peta agar data asli tidak ikut berubah.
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
	d.Settings.TOTPLastCounter = 0
	present := 0
	if d.Owner.Present {
		present++
	}
	for _, s := range d.Seats {
		if s.Present {
			present++
		}
	}
	// Tampilan state dinyatakan eksplisit, bukan menyematkan seluruh
	// blob data: hanya field yang dibaca frontend (tipe State di
	// frontend/src/lib/types.ts) yang keluar. Jobs, jadwal, memori,
	// hub/delegasi, pemakaian skill/harian, offset/pilihan Telegram,
	// log tool, dokumen, dan token pekerja internal atau punya
	// endpoint sendiri (/api/scheduled, /api/memories, /api/tool-log,
	// dokumen per ruang), jadi tidak ikut payload polling/refetch.
	return struct {
		Version      int                   `json:"version"`
		Group        identity              `json:"group"`
		Owner        owner                 `json:"owner"`
		Seats        []seat                `json:"seats"`
		Providers    []gatewayProviderView `json:"providers"`
		Messages     []*message            `json:"messages"`
		Connection   *connection           `json:"connection"`
		Rooms        []map[string]any      `json:"rooms"`
		ActiveRoomID string                `json:"activeRoomId"`
		Presets      []seatPreset          `json:"presets,omitempty"`
		Stats        map[string]*usageStat `json:"stats,omitempty"`
		LoginLog     []loginEvent          `json:"loginLog,omitempty"`
		Settings     struct {
			settings
			HasAPIKey        bool `json:"hasApiKey"`
			HasPin           bool `json:"hasPin"`
			HasTotp          bool `json:"hasTotp"`
			HasTelegramToken bool `json:"hasTelegramToken"`
			HasGithubToken   bool `json:"hasGithubToken"`
		} `json:"settings"`
		Presence struct {
			Present int `json:"present"`
			Total   int `json:"total"`
		} `json:"presence"`
		PendingApprovals []approval     `json:"pendingApprovals"`
		PendingQuestions []question     `json:"pendingQuestions"`
		Reactions        map[string]any `json:"reactions"`
		Ratings          map[string]any `json:"ratings"`
	}{
		Version: d.Version, Group: d.Group, Owner: d.Owner, Seats: d.Seats,
		Providers: views, Messages: d.Messages, Connection: d.Connection,
		Rooms: a.roomViewsLocked(), ActiveRoomID: d.ActiveRoomID,
		Presets: d.Presets, Stats: d.Stats, LoginLog: d.LoginLog,
		Settings: struct {
			settings
			HasAPIKey        bool `json:"hasApiKey"`
			HasPin           bool `json:"hasPin"`
			HasTotp          bool `json:"hasTotp"`
			HasTelegramToken bool `json:"hasTelegramToken"`
			HasGithubToken   bool `json:"hasGithubToken"`
		}{d.Settings, len(key) > 0, hasPin, hasTotp, hasTelegramToken, hasGithubToken},
		Presence: struct {
			Present int `json:"present"`
			Total   int `json:"total"`
		}{present, 1 + len(d.Seats)},
		PendingApprovals: a.pendingApprovals(), PendingQuestions: a.pendingQuestions(),
		Reactions: a.reactionsStatsLocked(), Ratings: a.ratingsStatsLocked(),
	}
}
