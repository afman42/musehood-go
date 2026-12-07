package musehood

import (
	"strings"
)

type identity struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}
type owner struct {
	identity
	Present bool `json:"present"`
}
type seat struct {
	identity
	Code          string  `json:"code"`
	Role          string  `json:"role"`
	Provider      string  `json:"provider"`
	Model         *string `json:"model,omitempty"`
	Prompt        string  `json:"prompt,omitempty"`
	DefaultPrompt string  `json:"defaultPrompt,omitempty"`
	Present       bool    `json:"present"`
	// Health adalah kesehatan provider+model kursi (titik hijau/merah/abu).
	// Hanya diisi pada salinan state untuk klien (stateLocked); tidak pernah
	// disimpan ke data.json. Nil berarti belum pernah dicek.
	Health *providerHealth `json:"health,omitempty"`
	// FallbackModel adalah model cadangan (boleh berformat alias/model) yang
	// dicoba sekali bila panggilan chat model utama gagal. Kosong = tanpa fallback.
	FallbackModel string `json:"fallbackModel,omitempty"`
	// FallbackModels adalah rantai model cadangan tambahan yang dicoba
	// berurutan setelah FallbackModel bila panggilan sebelumnya gagal.
	FallbackModels []string `json:"fallbackModels,omitempty"`
	// DisabledTools adalah nama tool yang dinonaktifkan khusus untuk kursi
	// ini (kosong = semua tool aktif sesuai saklar global).
	DisabledTools []string `json:"disabledTools,omitempty"`
	// Memory adalah catatan persisten kursi yang disisipkan ke system prompt
	// setiap kali kursi menjawab, dan tetap ada setelah chat dibersihkan.
	Memory string `json:"memory,omitempty"`
	// Skills adalah nama skill (folder skills/) yang aktif untuk kursi ini;
	// badan skill disisipkan ke system prompt.
	Skills []string `json:"skills,omitempty"`
	// AutoMemory mengizinkan kursi ini menulis sendiri 1-3 poin memori
	// singkat dari ringkasan ruang ke Memory-nya (fitur 3). Nil = MATI.
	AutoMemory *bool `json:"autoMemory,omitempty"`
	// DailyBudgetUSD adalah batas biaya harian kursi ini (fitur 5); nol = tanpa batas.
	DailyBudgetUSD float64 `json:"dailyBudgetUsd,omitempty"`
	// ModelChat/ModelTools/ModelSummary adalah model per jenis tugas
	// (fitur 6). Kosong berarti memakai Model.
	ModelChat    string `json:"modelChat,omitempty"`
	ModelTools   string `json:"modelTools,omitempty"`
	ModelSummary string `json:"modelSummary,omitempty"`
	// RolePreset adalah preset peran kursi (fitur 22): "", "reviewer",
	// "coder", "peneliti", "editor", "pengajar", atau "analis". Prompt
	// presetnya digabung ke system prompt kursi (beda dari Role bebas).
	RolePreset string `json:"rolePreset,omitempty"`
}

// modelForTask mengembalikan nama model kursi ini untuk jenis tugas ("chat", "tools", "summary"); kosong pada field tugas berarti Model.
func (s seat) modelForTask(task string) string {
	taskModel := ""
	switch task {
	case "tools":
		taskModel = s.ModelTools
	case "summary":
		taskModel = s.ModelSummary
	default:
		taskModel = s.ModelChat
	}
	if strings.TrimSpace(taskModel) != "" {
		return taskModel
	}
	if s.Model == nil {
		return ""
	}
	return *s.Model
}

// fallbackChain mengembalikan daftar model cadangan kursi secara berurutan:
// FallbackModel (lama) lalu FallbackModels, tanpa duplikat dan tanpa model utama.
func (s seat) fallbackChain() []string {
	seen := map[string]bool{}
	chain := []string{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		if s.Model != nil && name == strings.TrimSpace(*s.Model) {
			return
		}
		seen[name] = true
		chain = append(chain, name)
	}
	add(s.FallbackModel)
	for _, name := range s.FallbackModels {
		add(name)
	}
	return chain
}

// toolDisabled melaporkan apakah tool tertentu dinonaktifkan untuk kursi ini.
func (s seat) toolDisabled(name string) bool {
	for _, disabled := range s.DisabledTools {
		if disabled == name {
			return true
		}
	}
	return false
}

type settings struct {
	BaseURL          string `json:"baseUrl"`
	APIKey           string `json:"apiKey"`
	ProviderName     string `json:"providerName"`
	GatewayProtocol  string `json:"gatewayProtocol"`
	ActiveProviderID string `json:"activeProviderId"`
	RoundRobin       bool   `json:"roundRobin"`
	ReviewLevel      string `json:"reviewLevel"`
	DemoFallback     bool   `json:"demoFallback"`
	DarkMode         bool   `json:"darkMode"`
	// IntegratorSeat adalah kode kursi yang menutup pipeline "Tugas:"
	// (Hasil Akhir - Integrasi) dan menjawab "Tanya Progres". Kosong = "MUSE".
	IntegratorSeat string `json:"integratorSeat,omitempty"`
	// ImageProviderID + ImageModel adalah provider/model khusus pembuatan
	// gambar (tool generate_image). Kosong = pakai provider kursi, lalu
	// fallback layanan gambar gratis Pollinations.
	ImageProviderID string `json:"imageProviderId,omitempty"`
	ImageModel      string `json:"imageModel,omitempty"`
	// ToolsEnabled mengizinkan kursi gateway memakai tool (web_search,
	// fetch_url, file sandbox, current_time). Nil berarti aktif.
	ToolsEnabled *bool `json:"toolsEnabled,omitempty"`
	// CodeToolEnabled mengizinkan tool run_code (eksekusi kode di sandbox
	// dengan persetujuan pemilik untuk pola berbahaya). Nil berarti aktif.
	CodeToolEnabled *bool `json:"codeToolEnabled,omitempty"`
	// SkillsEnabled adalah saklar utama skill kursi (SKILL.md): bila mati,
	// skill yang dipilih per kursi tidak disisipkan ke system prompt.
	// Nil berarti aktif.
	SkillsEnabled *bool `json:"skillsEnabled,omitempty"`
	// StreamingEnabled mengizinkan balasan gateway ditampilkan bertahap
	// (streaming SSE) selagi model menjawab. Nil berarti aktif.
	StreamingEnabled *bool `json:"streamingEnabled,omitempty"`
	// Theme adalah tema tampilan: "light", "dark", atau "auto" (ikuti
	// sistem). Kosong = pakai DarkMode lama.
	Theme string `json:"theme,omitempty"`
	// FontSize adalah ukuran teks antarmuka: "S", "M", atau "L".
	FontSize string `json:"fontSize,omitempty"`
	// PINHash adalah hash PIN aplikasi dalam format "salt:hash" (hex).
	// Kosong = PIN tidak aktif. Nilai ini tidak pernah dikirim ke klien.
	PINHash string `json:"pinHash,omitempty"`
	// TOTPSecret adalah secret TOTP (base32) faktor kedua login; kosong = tidak aktif, tidak pernah keluar lewat state/cadangan.
	TOTPSecret string `json:"totpSecret,omitempty"`
	// TOTPLastCounter adalah counter TOTP terakhir yang diterima login (penjaga replay).
	TOTPLastCounter uint64 `json:"totpLastCounter,omitempty"`
	// ResponseCacheEnabled mengizinkan cache respons gateway untuk
	// permintaan identik. Nil berarti MATI (kebalikan saklar lain).
	ResponseCacheEnabled *bool `json:"responseCacheEnabled,omitempty"`
	// ChainReplies membuat kursi berikutnya pada Diskusi Bergilir
	// menanggapi balasan kursi sebelumnya secara eksplisit. Nil = MATI.
	ChainReplies *bool `json:"chainReplies,omitempty"`
	// Density adalah kepadatan tampilan: "normal" atau "compact".
	Density string `json:"density,omitempty"`
	// NativeToolsEnabled mengizinkan tool-calling native OpenAI
	// (tools[] + tool_calls) untuk protokol openai (fitur 10).
	// Nil berarti aktif; kegagalan jalur native jatuh ke protokol teks.
	NativeToolsEnabled *bool `json:"nativeToolsEnabled,omitempty"`
	// LoadBalanceProviders mengizinkan percobaan provider lain dengan
	// model bernama sama bila provider kursi gagal total (fitur 12).
	// Nil berarti MATI.
	LoadBalanceProviders *bool `json:"loadBalanceProviders,omitempty"`
	// ParallelMode membuat kursi-kursi satu putaran diskusi berjalan
	// konkuren (fitur 15). Nil berarti MATI.
	ParallelMode *bool `json:"parallelMode,omitempty"`
	// WebhookURL/WebhookEnabled adalah webhook keluar saat balasan
	// kursi selesai (fitur 41). Nil berarti MATI.
	WebhookURL     string `json:"webhookUrl,omitempty"`
	WebhookEnabled *bool  `json:"webhookEnabled,omitempty"`
	// ToolHooks mengaktifkan peristiwa webhook tool.pre/tool.post di
	// sekitar setiap panggilan tool. Nil berarti MATI.
	ToolHooks *bool `json:"toolHooks,omitempty"`
	// APIToken adalah token API eksternal (fitur 42); tidak pernah keluar lewat state.
	APIToken string `json:"apiToken,omitempty"`
	// TelegramBotToken/TelegramChatID/TelegramEnabled adalah jembatan
	// Telegram (fitur 43). Token tidak pernah tampil di state.
	TelegramBotToken string `json:"telegramBotToken,omitempty"`
	TelegramChatID   string `json:"telegramChatId,omitempty"`
	TelegramEnabled  *bool  `json:"telegramEnabled,omitempty"`
	// AutoReview mengizinkan kursi peninjau mengoreksi balasan kursi lain
	// sebelum disimpan final (fitur 25). Nil berarti MATI.
	AutoReview *bool `json:"autoReview,omitempty"`
	// ReviewerSeat adalah kode kursi peninjau untuk AutoReview.
	// Kosong berarti kursi integrator.
	ReviewerSeat string `json:"reviewerSeat,omitempty"`
	// DailySummaryEnabled mengizinkan ringkasan harian terjadwal
	// (fitur 27). Nil berarti MATI.
	DailySummaryEnabled *bool `json:"dailySummaryEnabled,omitempty"`
	// AutoBackupEnabled mengizinkan backup otomatis harian ke folder
	// backups/ (7 terakhir). Nil berarti AKTIF.
	AutoBackupEnabled *bool `json:"autoBackupEnabled,omitempty"`
	EventLogEnabled   *bool `json:"eventLogEnabled,omitempty"` // log proses JSONL di logs/; nil = aktif
	// ModelHealthMinutes adalah interval cek kesehatan per model
	// (fetch + tes model yang dipakai kursi). Nil = 30 menit; 0 = mati.
	ModelHealthMinutes *int `json:"modelHealthMinutes,omitempty"`
	// DailySummaryTime adalah jam ringkasan harian "HH:MM" Asia/Jakarta; kosong = "21:00".
	DailySummaryTime string `json:"dailySummaryTime,omitempty"`
	// DailySummaryChannel adalah saluran ringkasan harian: "inbox"
	// (ruang utama saja), "webhook", atau "telegram". Kosong = "inbox".
	DailySummaryChannel string `json:"dailySummaryChannel,omitempty"`
	// MCPServers adalah konfigurasi server MCP stdio (maks 5) yang
	// tool-nya diekspos ke kursi sebagai mcp_<server>_<tool>. Nilai
	// env tidak pernah keluar lewat state/cadangan.
	MCPServers []mcpServerConfig `json:"mcpServers,omitempty"`
	// LSPServers adalah perintah language server per bahasa untuk tool
	// lsp_* (mis. "go" -> "gopls"). Kosong = deteksi bawaan (gopls
	// untuk Go bila terpasang).
	LSPServers map[string]string `json:"lspServers,omitempty"`
	// GitHubToken adalah token GitHub untuk tool github_* (opsional;
	// tanpa token hanya baca publik). Tidak pernah keluar lewat
	// state/cadangan.
	GitHubToken string `json:"githubToken,omitempty"`
	// MemoryEnabled adalah saklar memori durable bersama (tool
	// memory_*/learn). Nil berarti aktif.
	MemoryEnabled *bool `json:"memoryEnabled,omitempty"`
	// ToolPolicies adalah kebijakan per tool: "allow", "prompt"
	// (persetujuan pemilik), atau "deny" (dilarang). Tool tanpa entri
	// memakai perilaku bawaan tool itu.
	ToolPolicies map[string]string `json:"toolPolicies,omitempty"`
	// OnDemandTools membuat system prompt hanya memuat deskripsi penuh
	// tool inti + daftar nama tool lain (deskripsi diambil lewat tool
	// tool_info). Nil berarti MATI.
	OnDemandTools *bool `json:"onDemandTools,omitempty"`
	// MaxToolRounds adalah batas putaran tool per balasan kursi
	// (loop tulis→jalankan→perbaiki→verifikasi). 0/kosong berarti
	// bawaan defaultMaxToolRounds; rentang aman 1–25.
	MaxToolRounds int `json:"maxToolRounds,omitempty"`
	// ShellRules adalah aturan awalan perintah shell (execpolicy-style,
	// Book 2): perintah yang token awalnya cocok mendapat allow
	// (hanya perintah sederhana non-berbahaya), prompt (persetujuan
	// pemilik), atau deny. Tanpa aturan cocok, shell selalu prompt
	// seperti sebelumnya.
	ShellRules []shellRule `json:"shellRules,omitempty"`
	// CrossVerifyEnabled mengizinkan verifikasi wajib tugas kode oleh
	// kursi pemeriksa terpisah (Book 2 bab 6). Nil berarti AKTIF;
	// bila tidak ada kursi pemeriksa yang bisa dipakai, verifikasi
	// kursi penulis berlaku dengan catatan jujur.
	CrossVerifyEnabled *bool `json:"crossVerifyEnabled,omitempty"`
	// VerifierSeat adalah kode kursi pemeriksa untuk verifikasi
	// lintas-kursi. Kosong berarti memakai ReviewerSeat, lalu kursi
	// integrator.
	VerifierSeat string `json:"verifierSeat,omitempty"`
}

func (s settings) responseCacheOn() bool {
	return s.ResponseCacheEnabled != nil && *s.ResponseCacheEnabled
}

func (s settings) chainRepliesOn() bool {
	return s.ChainReplies != nil && *s.ChainReplies
}

func (s settings) streamingOn() bool {
	return s.StreamingEnabled == nil || *s.StreamingEnabled
}

func (s settings) toolsOn() bool {
	return s.ToolsEnabled == nil || *s.ToolsEnabled
}

func (s settings) codeToolOn() bool {
	return s.CodeToolEnabled == nil || *s.CodeToolEnabled
}

func (s settings) skillsOn() bool {
	return s.SkillsEnabled == nil || *s.SkillsEnabled
}

func (s settings) nativeToolsOn() bool {
	return s.NativeToolsEnabled == nil || *s.NativeToolsEnabled
}

func (s settings) loadBalanceOn() bool {
	return s.LoadBalanceProviders != nil && *s.LoadBalanceProviders
}

func (s settings) parallelOn() bool {
	return s.ParallelMode != nil && *s.ParallelMode
}

func (s settings) autoReviewOn() bool {
	return s.AutoReview != nil && *s.AutoReview
}

func (s settings) crossVerifyOn() bool {
	return s.CrossVerifyEnabled == nil || *s.CrossVerifyEnabled
}

func (s settings) dailySummaryOn() bool {
	return s.DailySummaryEnabled != nil && *s.DailySummaryEnabled
}

func (s settings) memoryOn() bool {
	return s.MemoryEnabled == nil || *s.MemoryEnabled
}

func (s settings) onDemandOn() bool {
	return s.OnDemandTools != nil && *s.OnDemandTools
}

// maxToolRounds mengembalikan batas putaran tool per balasan: nilai
// setting bila 1–25, bawaan defaultMaxToolRounds bila 0/kosong/negatif,
// dan dipotong ke maxToolRoundsLimit bila di atas rentang aman.
func (s settings) maxToolRounds() int {
	if s.MaxToolRounds <= 0 {
		return defaultMaxToolRounds
	}
	if s.MaxToolRounds > maxToolRoundsLimit {
		return maxToolRoundsLimit
	}
	return s.MaxToolRounds
}

// dailySummaryTime mengembalikan jam ringkasan harian ("21:00" bila kosong).
func (s settings) dailySummaryTime() string {
	if t := strings.TrimSpace(s.DailySummaryTime); t != "" {
		return t
	}
	return "21:00"
}

// dailySummaryChannel mengembalikan saluran ringkasan harian
// ("inbox" bila kosong).
func (s settings) dailySummaryChannel() string {
	if c := strings.TrimSpace(s.DailySummaryChannel); c != "" {
		return c
	}
	return "inbox"
}

// gatewayProvider adalah satu konfigurasi gateway kustom yang tersimpan.
// APIKey tidak pernah dikirim ke klien apa adanya; daftar yang dibaca klien
// memakai gatewayProviderView di bawah.
type gatewayProvider struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Alias    string `json:"alias,omitempty"`
	BaseURL  string `json:"baseUrl"`
	APIKey   string `json:"apiKey"`
	Protocol string `json:"protocol"`
	// PriceInputPer1M/PriceOutputPer1M adalah harga USD per 1 juta token
	// untuk estimasi biaya di statistik. Nol = belum diisi.
	PriceInputPer1M  float64 `json:"priceInputPer1M,omitempty"`
	PriceOutputPer1M float64 `json:"priceOutputPer1M,omitempty"`
	// DailyLimitUSD adalah batas biaya harian provider ini (USD);
	// panggilan model baru ditolak bila biaya hari ini mencapainya.
	// Nol = tanpa batas.
	DailyLimitUSD float64 `json:"dailyLimitUsd,omitempty"`
	// Disabled menonaktifkan provider tanpa menghapusnya: dilewati cek
	// kesehatan otomatis dan resolusi alias/model kursi, dan tidak bisa
	// diaktifkan sebagai provider aktif. API key tetap tersimpan.
	Disabled bool `json:"disabled,omitempty"`
}

// gatewayProviderView adalah tampilan aman satu provider untuk klien.
type gatewayProviderView struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Alias            string          `json:"alias,omitempty"`
	BaseURL          string          `json:"baseUrl"`
	Protocol         string          `json:"protocol"`
	HasAPIKey        bool            `json:"hasApiKey"`
	Active           bool            `json:"active"`
	Disabled         bool            `json:"disabled"`
	PriceInputPer1M  float64         `json:"priceInputPer1M,omitempty"`
	PriceOutputPer1M float64         `json:"priceOutputPer1M,omitempty"`
	DailyLimitUSD    float64         `json:"dailyLimitUsd,omitempty"`
	Health           *providerHealth `json:"health,omitempty"`
	// ModelHealth adalah kesehatan per model dari cek berkala
	// (kunci: nama model). Hanya diisi pada salinan untuk klien.
	ModelHealth map[string]providerHealth `json:"modelHealth,omitempty"`
}
type message struct {
	ID         string      `json:"id"`
	CreatedAt  string      `json:"createdAt"`
	AuthorType string      `json:"authorType"`
	Seat       string      `json:"seat,omitempty"`
	JobID      string      `json:"jobId"`
	Text       string      `json:"text"`
	Status     string      `json:"status"`
	StatusText string      `json:"statusText,omitempty"`
	QueueID    string      `json:"queueId,omitempty"`
	Label      string      `json:"label,omitempty"`
	Error      string      `json:"error,omitempty"`
	ImageURL   string      `json:"imageUrl,omitempty"`
	Attachment *attachment `json:"attachment,omitempty"`
	Demo       bool        `json:"demo,omitempty"`
	ReplyTo    string      `json:"replyTo,omitempty"`
	Reactions  []reaction  `json:"reactions,omitempty"`
	EditedAt   string      `json:"editedAt,omitempty"`
	// RoomID adalah ruang tempat pesan ini berada. Kosong pada data lama
	// berarti ruang bawaan (dimigrasi saat data dimuat).
	RoomID string `json:"roomId,omitempty"`
	// Pinned menandai pesan tersemat pemilik.
	Pinned bool `json:"pinned,omitempty"`
	// Votes dan BestAnswer diisi hasil voting jawaban terbaik.
	Votes int `json:"votes,omitempty"`
	// ToolsUsed mencatat tool yang dipakai kursi gateway untuk pesan ini.
	ToolsUsed []string `json:"toolsUsed,omitempty"`
	// Sources mencatat potongan dokumen ruang yang dipakai balasan ini
	// (fitur 33): tiap entri menunjuk dokumen + nomor potongan yang
	// benar-benar disisipkan ke prompt kursi, beserta skor relevansinya.
	// Kind "sitasi" berarti kursi menulis sitasi [nama#nomor] itu;
	// "kutipan" berarti balasan mengutip teks potongan itu kata per kata.
	Sources []messageSource `json:"sources,omitempty"`
	// ToolCalls mencatat detail tiap pemanggilan tool (nama, argumen ringkas,
	// pratinjau hasil) untuk kartu hasil tool di tampilan.
	ToolCalls []toolCallRecord `json:"toolCalls,omitempty"`
	// Rollout adalah catatan persisten balasan ini (putaran, tool,
	// pemulihan, verifikasi) untuk diperiksa/diputar ulang lewat
	// /api/rollout (Book 2 bab 3).
	Rollout    *rolloutRecord `json:"rollout,omitempty"`
	BestAnswer bool           `json:"bestAnswer,omitempty"`
	// BranchID adalah branch percakapan pesan ini (fitur 14). Kosong
	// berarti branch utama "main".
	BranchID string `json:"branchId,omitempty"`
	// Tags adalah label bebas pemilik pada pesan (fitur 17), maks 5.
	Tags []string `json:"tags,omitempty"`
	// Author adalah nama pengirim pesan pemilik (fitur 21, ruang
	// bersama multi-pengguna). Kosong berarti pemilik utama.
	Author string `json:"author,omitempty"`
	// Model adalah nama model yang menghasilkan balasan ini (diisi untuk
	// balasan gateway dan uji A/B, fitur 23).
	Model string `json:"model,omitempty"`
	// ABGroup/ABLabel/ABWinner menandai pasangan uji A/B model
	// (fitur 23): dua pesan berbagi ABGroup, label "A"/"B", dan pemenang
	// pilihan pemilik.
	ABGroup  string `json:"abGroup,omitempty"`
	ABLabel  string `json:"abLabel,omitempty"`
	ABWinner bool   `json:"abWinner,omitempty"`
	// ChainID/ChainStep menandai hasil langkah rantai prompt (fitur 24).
	ChainID   string `json:"chainId,omitempty"`
	ChainStep int    `json:"chainStep,omitempty"`
	// OriginalText menyimpan teks asli balasan sebelum koreksi otomatis
	// kursi peninjau (fitur 25); hanya diisi bila koreksi mengubah teks.
	OriginalText string `json:"originalText,omitempty"`
	// Rating adalah penilaian pemilik atas balasan kursi (fitur 30):
	// -1 (buruk), 0 (netral), 1 (bagus).
	Rating int `json:"rating,omitempty"`
}

// branchID mengembalikan branch pesan ini ("main" bila kosong).
func (m *message) branchID() string {
	if m.BranchID == "" {
		return "main"
	}
	return m.BranchID
}

// toolCallRecord adalah satu pemanggilan tool oleh kursi untuk satu pesan.
type toolCallRecord struct {
	Name   string `json:"name"`
	Arg    string `json:"arg,omitempty"`
	Result string `json:"result,omitempty"`
	OK     bool   `json:"ok"`
}
type reaction struct {
	Emoji   string `json:"emoji"`
	Count   int    `json:"count"`
	ByOwner bool   `json:"byOwner"`
}
type attachment struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mime string `json:"mime"`
}
type step struct {
	Seat      string `json:"seat"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	MessageID string `json:"messageId,omitempty"`
	QueueID   string `json:"queueId,omitempty"`
	QueuedAt  string `json:"queuedAt,omitempty"`
	Label     string `json:"label,omitempty"`
}

// messageSource adalah satu potongan dokumen yang dipakai sebuah balasan.
// Chunk memakai nomor 1-based di dalam dokumennya; Text menyimpan isi
// potongan agar sitasi tetap bisa dibuka walau dokumen sudah dihapus.
type messageSource struct {
	DocID   string `json:"docId"`
	DocName string `json:"docName"`
	Chunk   int    `json:"chunk"`
	Score   int    `json:"score"`
	Kind    string `json:"kind"`
	Text    string `json:"text,omitempty"`
}

type job struct {
	ID          string `json:"id"`
	Prompt      string `json:"prompt"`
	Kind        string `json:"kind"`
	CreatedAt   string `json:"createdAt"`
	CompletedAt string `json:"completedAt,omitempty"`
	Status      string `json:"status"`
	Index       int    `json:"index"`
	Steps       []step `json:"steps"`
	// RoomID adalah ruang tempat pekerjaan ini berjalan.
	RoomID string `json:"roomId,omitempty"`
	// BranchID adalah branch percakapan pekerjaan ini (fitur 14).
	BranchID string `json:"branchId,omitempty"`
	// Candidates adalah ID pesan jawaban yang dinilai pada pekerjaan voting.
	Candidates []string `json:"candidates,omitempty"`
	// docSources adalah potongan dokumen yang disisipkan ke prompt
	// langkah terakhir pekerjaan ini (fitur 33). Hanya di memori,
	// tidak disimpan: dipakai untuk memvalidasi sitasi balasan.
	docSources []scoredChunk
}
type activeTask struct {
	JobID         string  `json:"jobId"`
	Title         string  `json:"title"`
	LastCompleted *string `json:"lastCompleted"`
	CurrentStep   *string `json:"currentStep"`
	Status        string  `json:"status"`
	CreatedAt     string  `json:"createdAt"`
	CompletedAt   string  `json:"completedAt,omitempty"`
	RoomID        string  `json:"roomId,omitempty"`
}

// room adalah satu ruang grup terpisah dengan riwayat pesan dan susunan
// kursi sendiri. SeatCodes kosong berarti semua kursi ikut di ruang ini.
type room struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	CreatedAt string   `json:"createdAt"`
	SeatCodes []string `json:"seatCodes,omitempty"`
	// Summary adalah ringkasan diskusi terakhir (untuk kompaksi konteks);
	// SummaryCount adalah jumlah pesan ruang saat ringkasan dibuat.
	Summary      string `json:"summary,omitempty"`
	SummaryCount int    `json:"summaryCount,omitempty"`
	// Pinned menaruh ruang di urutan teratas daftar ruang.
	Pinned bool `json:"pinned,omitempty"`
	// SeatOrder adalah urutan bicara kustom ruang (kode kursi). Kosong =
	// urutan kursi global. Kursi peserta yang tidak tercantum menyusul
	// di belakang dalam urutan global.
	SeatOrder []string `json:"seatOrder,omitempty"`
	// Archived menyembunyikan ruang dari bilah ruang; ruang arsip tetap
	// bisa dicari (dengan parameter khusus) dan dipulihkan dari Pengaturan.
	Archived bool `json:"archived,omitempty"`
	// ActiveBranch adalah branch percakapan yang sedang ditampilkan
	// (fitur 14). Kosong berarti "main".
	ActiveBranch string `json:"activeBranch,omitempty"`
	// Icon adalah emoji/teks pendek ruang (fitur 19, maks 8 rune).
	Icon string `json:"icon,omitempty"`
	// Color adalah warna aksen ruang berformat #rrggbb (fitur 19).
	Color string `json:"color,omitempty"`
	// DisabledTools adalah tool yang dinonaktifkan khusus di ruang ini
	// (fitur 25), digabung dengan disabledTools kursi.
	DisabledTools []string `json:"disabledTools,omitempty"`
	// Participants adalah nama tamu terdaftar di ruang ini (fitur 21,
	// ruang bersama multi-pengguna), maks 10 nama unik.
	Participants []string `json:"participants,omitempty"`
	// SubagentOf adalah ID ruang induk bila ruang ini adalah ruang
	// subagent (sesi anak dari tool spawn_subagent). Kosong = ruang
	// biasa. Ruang subagent tidak boleh men-spawn subagent lagi.
	SubagentOf string `json:"subagentOf,omitempty"`
	// PendingInputs adalah masukan send_input (tanpa interrupt) yang
	// menunggu pekerjaan ruang subagent ini selesai; dijalankan satu
	// per satu sebagai pekerjaan lanjutan.
	PendingInputs []string `json:"pendingInputs,omitempty"`
	// Checkpoints adalah titik balik percakapan ruang (checkpoint/
	// rewind gaya omp): rewind memotong pesan sesudah checkpoint.
	Checkpoints []roomCheckpoint `json:"checkpoints,omitempty"`
	// Todos adalah checklist langkah ruang (tool todo_*), maks 100.
	Todos []roomTodo `json:"todos,omitempty"`
	// Goal adalah objektif persisten ruang (goal mode): disuntikkan ke
	// system prompt kursi selama terisi.
	Goal string `json:"goal,omitempty"`
	// PlanMode membatasi kursi ruang ini hanya memakai tool kelas Read
	// sampai pemilik menyetujui rencana (plan mode).
	PlanMode bool `json:"planMode,omitempty"`
	// VibeMode menjadikan kursi integrator direktur: instruksi sistem
	// direktur disuntikkan agar ia mengarahkan pekerja lewat
	// spawn_subagent/hub (vibe mode).
	VibeMode bool `json:"vibeMode,omitempty"`
}

// roomCheckpoint adalah satu titik balik percakapan ruang.
type roomCheckpoint struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	MessageID string `json:"messageId"`
	CreatedAt string `json:"createdAt"`
}

// roomTodo adalah satu item checklist ruang. Status: "pending",
// "active", "done", atau "blocked".
type roomTodo struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// activeBranch mengembalikan branch aktif ruang ("main" bila kosong).
func (r *room) activeBranch() string {
	if r == nil || r.ActiveBranch == "" {
		return "main"
	}
	return r.ActiveBranch
}

// presetSeat adalah salinan konfigurasi satu kursi di dalam preset.
type presetSeat struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	Provider       string   `json:"provider"`
	Model          *string  `json:"model,omitempty"`
	Prompt         string   `json:"prompt,omitempty"`
	FallbackModel  string   `json:"fallbackModel,omitempty"`
	FallbackModels []string `json:"fallbackModels,omitempty"`
	DisabledTools  []string `json:"disabledTools,omitempty"`
	Memory         string   `json:"memory,omitempty"`
	Skills         []string `json:"skills,omitempty"`
	RolePreset     string   `json:"rolePreset,omitempty"`
}

// seatPreset adalah templat susunan kursi yang bisa disimpan dan dimuat ulang.
type seatPreset struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	CreatedAt string       `json:"createdAt"`
	Seats     []presetSeat `json:"seats"`
}

// usageStat adalah agregat pemakaian gateway untuk satu kunci statistik
// ("seat:<kode>" atau "model:<provider>/<model>").
type usageStat struct {
	Requests         int    `json:"requests"`
	Success          int    `json:"success"`
	Failed           int    `json:"failed"`
	TotalLatencyMs   int64  `json:"totalLatencyMs"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	LastAt           string `json:"lastAt,omitempty"`
}

// dailyUsage adalah pemakaian token dan estimasi biaya satu kursi dalam
// satu hari (fitur 5). CostUSD dihitung dari harga token provider.
type dailyUsage struct {
	TokensIn  int64   `json:"tokensIn"`
	TokensOut int64   `json:"tokensOut"`
	CostUSD   float64 `json:"costUsd"`
}

// loginEvent adalah satu entri audit percobaan masuk PIN (fitur 28).
type loginEvent struct {
	Time    string `json:"time"`
	IP      string `json:"ip"`
	Success bool   `json:"success"`
}

type connection struct {
	Models   []string `json:"models"`
	TestedAt string   `json:"testedAt"`
}
type data struct {
	Version    int               `json:"version"`
	Group      identity          `json:"group"`
	Owner      owner             `json:"owner"`
	Seats      []seat            `json:"seats"`
	Settings   settings          `json:"settings"`
	Providers  []gatewayProvider `json:"providers"`
	Messages   []*message        `json:"messages"`
	Jobs       []*job            `json:"jobs"`
	Task       *activeTask       `json:"activeTask"`
	Connection *connection       `json:"connection"`
	// Rooms adalah daftar ruang grup; ActiveRoomID adalah ruang yang sedang
	// ditampilkan. Data lama tanpa ruang dimigrasi ke satu ruang bawaan.
	Rooms        []room                `json:"rooms"`
	ActiveRoomID string                `json:"activeRoomId"`
	Presets      []seatPreset          `json:"presets,omitempty"`
	Stats        map[string]*usageStat `json:"stats,omitempty"`
	// Scheduled adalah pesan terjadwal (sekali kirim & berulang).
	Scheduled []scheduledMessage `json:"scheduled,omitempty"`
	// Templates adalah preset pipeline diskusi.
	Templates []discussionTemplate `json:"templates,omitempty"`
	// WorkerToken adalah token acak untuk endpoint antrean pekerja Muse
	// saat PIN aktif. Tidak pernah dikirim ke klien lewat API/state.
	WorkerToken string `json:"workerToken,omitempty"`
	// ToolLog adalah log audit pemakaian tool oleh kursi (maks 500 entri).
	ToolLog []toolLogEntry `json:"toolLog,omitempty"`
	// DailyUsage adalah pemakaian token+biaya per tanggal ("2006-01-02")
	// per kode kursi (fitur 5 budget harian).
	DailyUsage map[string]map[string]*dailyUsage `json:"dailyUsage,omitempty"`
	// ProviderDailyUsage adalah pemakaian token+biaya per tanggal per ID
	// provider, untuk penegakan batas belanja harian provider.
	ProviderDailyUsage map[string]map[string]*dailyUsage `json:"providerDailyUsage,omitempty"`
	// SkillUsage adalah hitungan pemakaian skill per nama skill
	// (fitur 27), dihitung saat skill disuntikkan ke system prompt.
	SkillUsage map[string]int `json:"skillUsage,omitempty"`
	// LoginLog adalah audit percobaan masuk PIN (fitur 28), maks 200 entri.
	LoginLog []loginEvent `json:"loginLog,omitempty"`
	// TelegramOffset: offset update terakhir (fitur 43). TelegramPrefsByChat: pilihan kursi/ruang per chat dari menu inline.
	TelegramOffset      int64                        `json:"telegramOffset,omitempty"`
	TelegramPrefsByChat map[string]telegramChatPrefs `json:"telegramPrefsByChat,omitempty"`
	// Chains adalah rantai prompt tersimpan (fitur 24), maks 20.
	Chains []promptChain `json:"chains,omitempty"`
	// Documents adalah dokumen terlampir per ruang untuk konteks RAG
	// sederhana (fitur 26); teks chunk saja, ikut cadangan.
	Documents []roomDocument `json:"documents,omitempty"`
	// LastDailySummary adalah tanggal ("2006-01-02", Asia/Jakarta)
	// ringkasan harian terakhir dibuat (fitur 27).
	LastDailySummary string `json:"lastDailySummary,omitempty"`
	// Memories adalah memori durable bersama antar-kursi/sesi (tool
	// memory_*), maks 500 entri FIFO.
	Memories []durableMemory `json:"memories,omitempty"`
	// HubMessages adalah antrean pesan antar-kursi (tool hub_*):
	// persisten di data, tahan restart; Delivered menandai sudah
	// dibaca kursi tujuan lewat hub_inbox.
	HubMessages []hubMessageRecord `json:"hubMessages,omitempty"`
	// Delegations adalah delegasi sub-tugas antar-kursi (hub_delegate):
	// status pending/running/done/failed + hasil dari kursi tujuan.
	Delegations []hubDelegation `json:"delegations,omitempty"`
}

// durableMemory adalah satu fakta/pelajaran persisten bersama.
type durableMemory struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	Tags      []string `json:"tags,omitempty"`
	SeatCode  string   `json:"seatCode,omitempty"`
	CreatedAt string   `json:"createdAt"`
	// Scope: "" atau "shared" = terlihat semua kursi; "seat" = hanya
	// kursi SeatCode yang bisa me-recall-nya (memori per kursi).
	Scope string `json:"scope,omitempty"`
}

// hubMessageRecord adalah satu pesan antrean hub antar-kursi.
type hubMessageRecord struct {
	ID        string `json:"id"`
	FromSeat  string `json:"fromSeat"`
	ToSeat    string `json:"toSeat"`
	RoomID    string `json:"roomId"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
	Delivered bool   `json:"delivered,omitempty"`
}

// hubDelegation adalah satu delegasi sub-tugas antar-kursi.
type hubDelegation struct {
	ID         string `json:"id"`
	FromSeat   string `json:"fromSeat"`
	ToSeat     string `json:"toSeat"`
	RoomID     string `json:"roomId"`
	Task       string `json:"task"`
	Status     string `json:"status"` // pending | running | done | failed
	Result     string `json:"result,omitempty"`
	Error      string `json:"error,omitempty"`
	CreatedAt  string `json:"createdAt"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

// toolLogEntry adalah satu catatan audit pemakaian tool.
type toolLogEntry struct {
	Time       string `json:"time"`
	SeatCode   string `json:"seatCode"`
	SeatName   string `json:"seatName"`
	Room       string `json:"room,omitempty"`
	Tool       string `json:"tool"`
	Arg        string `json:"arg,omitempty"`
	OK         bool   `json:"ok"`
	DurationMs int64  `json:"durationMs"`
}
