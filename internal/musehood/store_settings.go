package musehood

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

type nameUpdate struct {
	Name *string `json:"name"`
}
type settingsUpdate struct {
	Owner *nameUpdate `json:"owner"`
	Group *nameUpdate `json:"group"`
	Seats *[]struct {
		nameUpdate
		Code           string    `json:"code"`
		Role           *string   `json:"role"`
		Provider       *string   `json:"provider"`
		Model          *string   `json:"model"`
		Prompt         *string   `json:"prompt"`
		FallbackModel  *string   `json:"fallbackModel"`
		FallbackModels *[]string `json:"fallbackModels"`
		DisabledTools  *[]string `json:"disabledTools"`
		Memory         *string   `json:"memory"`
		Skills         *[]string `json:"skills"`
		AutoMemory     *bool     `json:"autoMemory"`
		DailyBudgetUSD *float64  `json:"dailyBudgetUsd"`
		ModelChat      *string   `json:"modelChat"`
		ModelTools     *string   `json:"modelTools"`
		ModelSummary   *string   `json:"modelSummary"`
		RolePreset     *string   `json:"rolePreset"`
	} `json:"seats"`
	Settings *struct {
		BaseURL              *string            `json:"baseUrl"`
		APIKey               *string            `json:"apiKey"`
		ProviderName         *string            `json:"providerName"`
		GatewayProtocol      *string            `json:"gatewayProtocol"`
		ReviewLevel          *string            `json:"reviewLevel"`
		RoundRobin           *bool              `json:"roundRobin"`
		DemoFallback         *bool              `json:"demoFallback"`
		DarkMode             *bool              `json:"darkMode"`
		Theme                *string            `json:"theme"`
		FontSize             *string            `json:"fontSize"`
		IntegratorSeat       *string            `json:"integratorSeat"`
		ImageProviderID      *string            `json:"imageProviderId"`
		ImageModel           *string            `json:"imageModel"`
		ToolsEnabled         *bool              `json:"toolsEnabled"`
		CodeToolEnabled      *bool              `json:"codeToolEnabled"`
		StreamingEnabled     *bool              `json:"streamingEnabled"`
		SkillsEnabled        *bool              `json:"skillsEnabled"`
		ResponseCacheEnabled *bool              `json:"responseCacheEnabled"`
		ChainReplies         *bool              `json:"chainReplies"`
		Density              *string            `json:"density"`
		NativeToolsEnabled   *bool              `json:"nativeToolsEnabled"`
		LoadBalanceProviders *bool              `json:"loadBalanceProviders"`
		ParallelMode         *bool              `json:"parallelMode"`
		WebhookURL           *string            `json:"webhookUrl"`
		WebhookEnabled       *bool              `json:"webhookEnabled"`
		ToolHooks            *bool              `json:"toolHooks"`
		TelegramBotToken     *string            `json:"telegramBotToken"`
		TelegramChatID       *string            `json:"telegramChatId"`
		TelegramEnabled      *bool              `json:"telegramEnabled"`
		AutoReview           *bool              `json:"autoReview"`
		ReviewerSeat         *string            `json:"reviewerSeat"`
		DailySummaryEnabled  *bool              `json:"dailySummaryEnabled"`
		AutoBackupEnabled    *bool              `json:"autoBackupEnabled"`
		EventLogEnabled      *bool              `json:"eventLogEnabled"`
		DailySummaryTime     *string            `json:"dailySummaryTime"`
		DailySummaryChannel  *string            `json:"dailySummaryChannel"`
		GitHubToken          *string            `json:"githubToken"`
		MemoryEnabled        *bool              `json:"memoryEnabled"`
		OnDemandTools        *bool              `json:"onDemandTools"`
		MaxToolRounds        *int               `json:"maxToolRounds"`
		ModelHealthMinutes   *int               `json:"modelHealthMinutes"`
		ToolPolicies         *map[string]string `json:"toolPolicies"`
		ShellRules           *[]shellRule       `json:"shellRules"`
		CrossVerifyEnabled   *bool              `json:"crossVerifyEnabled"`
		VerifierSeat         *string            `json:"verifierSeat"`
		LSPServers           *map[string]string `json:"lspServers"`
		ClearAPIKey          bool               `json:"clearApiKey"`
	} `json:"settings"`
}

func updateName(dest *string, value *string, label string, max int) error {
	if value == nil {
		return nil
	}
	name := strings.TrimSpace(*value)
	if name == "" || jsLength(name) > max || badName.MatchString(*value) {
		return problem(400, fmt.Sprintf("%s wajib diisi, maksimal %d karakter, tanpa @ atau baris baru.", label, max))
	}
	*dest = name
	return nil
}
func (a *App) updateSettingsLocked(input settingsUpdate) error {
	next := a.data
	next.Seats = slices.Clone(next.Seats)
	next.Providers = slices.Clone(next.Providers)
	if input.Owner != nil {
		if err := updateName(&next.Owner.Name, input.Owner.Name, "Nama pemilik", 80); err != nil {
			return err
		}
	}
	if input.Group != nil {
		if err := updateName(&next.Group.Name, input.Group.Name, "Nama grup", 80); err != nil {
			return err
		}
	}
	if input.Seats != nil {
		for _, patch := range *input.Seats {
			s := next.findSeat(patch.Code)
			if s == nil {
				return problem(400, "Kode kursi tidak dikenal.")
			}
			if err := updateName(&s.Name, patch.Name, "Nama kursi", 40); err != nil {
				return err
			}
			if patch.Role != nil {
				role := strings.TrimSpace(*patch.Role)
				if role == "" || jsLength(role) > 80 || badName.MatchString(role) {
					return problem(400, "Peran kursi wajib diisi, maksimal 80 karakter, tanpa @ atau baris baru.")
				}
				s.Role = role
			}
			if patch.Provider != nil {
				provider := strings.TrimSpace(*patch.Provider)
				if provider != "muse" && provider != "gateway" {
					return problem(400, "Provider kursi harus muse atau gateway.")
				}
				s.Provider = provider
				if provider == "gateway" && s.Model == nil {
					s.Model = ptr("")
				}
			}
			if patch.Model != nil {
				if jsLength(*patch.Model) > 200 || badSetting.MatchString(*patch.Model) {
					return problem(400, "Nama model tidak valid.")
				}
				s.Model = ptr(strings.TrimSpace(*patch.Model))
			}
			if patch.Prompt != nil {
				prompt := strings.TrimSpace(*patch.Prompt)
				if jsLength(prompt) > 4000 || strings.Contains(prompt, "\x00") || strings.Contains(prompt, "\r") {
					return problem(400, "Prompt kustom maksimal 4000 karakter, tanpa karakter kontrol.")
				}
				s.Prompt = prompt
			}
			if patch.FallbackModel != nil {
				if jsLength(*patch.FallbackModel) > 200 || badSetting.MatchString(*patch.FallbackModel) {
					return problem(400, "Nama model fallback tidak valid.")
				}
				s.FallbackModel = strings.TrimSpace(*patch.FallbackModel)
			}
			if patch.FallbackModels != nil {
				if len(*patch.FallbackModels) > 5 {
					return problem(400, "Maksimal 5 model fallback tambahan per kursi.")
				}
				models := make([]string, 0, len(*patch.FallbackModels))
				for _, name := range *patch.FallbackModels {
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					if jsLength(name) > 200 || badSetting.MatchString(name) {
						return problem(400, "Nama model fallback tidak valid.")
					}
					models = append(models, name)
				}
				s.FallbackModels = models
			}
			if patch.DisabledTools != nil {
				if len(*patch.DisabledTools) > 60 {
					return problem(400, "Terlalu banyak tool dinonaktifkan.")
				}
				tools := make([]string, 0, len(*patch.DisabledTools))
				for _, name := range *patch.DisabledTools {
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					if !customToolNamePattern.MatchString(name) {
						return problem(400, "Nama tool tidak valid.")
					}
					tools = append(tools, name)
				}
				s.DisabledTools = tools
			}
			if patch.Memory != nil {
				memory := strings.TrimSpace(*patch.Memory)
				if jsLength(memory) > 4000 || strings.Contains(memory, "\x00") || strings.Contains(memory, "\r") {
					return problem(400, "Memori kursi maksimal 4000 karakter, tanpa karakter kontrol.")
				}
				s.Memory = memory
			}
			if patch.Skills != nil {
				if len(*patch.Skills) > 20 {
					return problem(400, "Maksimal 20 skill per kursi.")
				}
				skills := make([]string, 0, len(*patch.Skills))
				for _, name := range *patch.Skills {
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					if jsLength(name) > 60 || badSetting.MatchString(name) {
						return problem(400, "Nama skill tidak valid.")
					}
					skills = append(skills, name)
				}
				s.Skills = skills
			}
			if patch.AutoMemory != nil {
				enabled := *patch.AutoMemory
				s.AutoMemory = &enabled
			}
			if patch.DailyBudgetUSD != nil {
				if *patch.DailyBudgetUSD < 0 || *patch.DailyBudgetUSD > 100000 {
					return problem(400, "Budget harian kursi harus antara 0 dan 100000 USD.")
				}
				s.DailyBudgetUSD = *patch.DailyBudgetUSD
			}
			for _, taskModel := range []struct {
				value *string
				dest  *string
				label string
			}{
				{patch.ModelChat, &s.ModelChat, "Model chat"},
				{patch.ModelTools, &s.ModelTools, "Model tools"},
				{patch.ModelSummary, &s.ModelSummary, "Model ringkasan"},
			} {
				if taskModel.value == nil {
					continue
				}
				if jsLength(*taskModel.value) > 200 || badSetting.MatchString(*taskModel.value) {
					return problem(400, taskModel.label+" tidak valid.")
				}
				*taskModel.dest = strings.TrimSpace(*taskModel.value)
			}
			if patch.RolePreset != nil {
				preset := strings.TrimSpace(*patch.RolePreset)
				if preset != "" && findRolePreset(preset) == nil {
					return problem(400, "Preset peran kursi tidak dikenal.")
				}
				s.RolePreset = preset
			}
		}
		seen := map[string]bool{}
		for _, s := range next.Seats {
			name := strings.ToLower(s.Name)
			if seen[name] {
				return problem(400, "Nama tiap kursi harus berbeda agar @mention tidak ambigu.")
			}
			seen[name] = true
		}
	}
	if patch := input.Settings; patch != nil {
		if patch.ReviewLevel != nil {
			if _, ok := review[*patch.ReviewLevel]; !ok {
				return problem(400, "Level Review harus Longgar, Santai, Sedang, atau Ketat.")
			}
			next.Settings.ReviewLevel = *patch.ReviewLevel
		}
		if patch.GatewayProtocol != nil {
			proto := strings.TrimSpace(*patch.GatewayProtocol)
			if !validProtocols[proto] {
				return problem(400, "Protokol gateway harus openai, openai-responses, anthropic, gemini, atau ollama.")
			}
			next.Settings.GatewayProtocol = proto
		}
		if patch.ProviderName != nil {
			name := strings.TrimSpace(*patch.ProviderName)
			if jsLength(name) > 80 || badName.MatchString(name) {
				return problem(400, "Nama provider maksimal 80 karakter, tanpa @ atau baris baru.")
			}
			next.Settings.ProviderName = name
		}
		if patch.DarkMode != nil {
			next.Settings.DarkMode = *patch.DarkMode
		}
		if patch.Theme != nil {
			theme := strings.TrimSpace(*patch.Theme)
			if theme != "light" && theme != "dark" && theme != "auto" {
				return problem(400, "Tema harus light, dark, atau auto.")
			}
			next.Settings.Theme = theme
			next.Settings.DarkMode = theme == "dark"
		}
		if patch.FontSize != nil {
			size := strings.TrimSpace(*patch.FontSize)
			if size != "S" && size != "M" && size != "L" {
				return problem(400, "Ukuran font harus S, M, atau L.")
			}
			next.Settings.FontSize = size
		}
		if patch.ToolsEnabled != nil {
			enabled := *patch.ToolsEnabled
			next.Settings.ToolsEnabled = &enabled
		}
		if patch.CodeToolEnabled != nil {
			enabled := *patch.CodeToolEnabled
			next.Settings.CodeToolEnabled = &enabled
		}
		if patch.SkillsEnabled != nil {
			enabled := *patch.SkillsEnabled
			next.Settings.SkillsEnabled = &enabled
		}
		if patch.StreamingEnabled != nil {
			enabled := *patch.StreamingEnabled
			next.Settings.StreamingEnabled = &enabled
		}
		if patch.ResponseCacheEnabled != nil {
			enabled := *patch.ResponseCacheEnabled
			next.Settings.ResponseCacheEnabled = &enabled
		}
		if patch.ChainReplies != nil {
			enabled := *patch.ChainReplies
			next.Settings.ChainReplies = &enabled
		}
		if patch.Density != nil {
			density := strings.TrimSpace(*patch.Density)
			if density != "normal" && density != "compact" {
				return problem(400, "Kepadatan tampilan harus normal atau compact.")
			}
			next.Settings.Density = density
		}
		if patch.NativeToolsEnabled != nil {
			enabled := *patch.NativeToolsEnabled
			next.Settings.NativeToolsEnabled = &enabled
		}
		if patch.LoadBalanceProviders != nil {
			enabled := *patch.LoadBalanceProviders
			next.Settings.LoadBalanceProviders = &enabled
		}
		if patch.ParallelMode != nil {
			enabled := *patch.ParallelMode
			next.Settings.ParallelMode = &enabled
		}
		if patch.WebhookURL != nil {
			webhookURL := strings.TrimSpace(*patch.WebhookURL)
			if webhookURL != "" {
				if err := validateWebhookURL(webhookURL); err != nil {
					return err
				}
			}
			next.Settings.WebhookURL = webhookURL
		}
		if patch.WebhookEnabled != nil {
			enabled := *patch.WebhookEnabled
			next.Settings.WebhookEnabled = &enabled
		}
		if patch.ToolHooks != nil {
			enabled := *patch.ToolHooks
			next.Settings.ToolHooks = &enabled
		}
		if patch.TelegramBotToken != nil && *patch.TelegramBotToken != "" {
			token := strings.TrimSpace(*patch.TelegramBotToken)
			if jsLength(token) > 200 || badSetting.MatchString(token) {
				return problem(400, "Token bot Telegram tidak valid.")
			}
			if !strings.HasPrefix(token, "••••") {
				next.Settings.TelegramBotToken = token
				a.rememberKeyLocked(token)
			}
		}
		if patch.TelegramChatID != nil {
			chatID := strings.TrimSpace(*patch.TelegramChatID)
			if jsLength(chatID) > 64 || badSetting.MatchString(chatID) {
				return problem(400, "Chat ID Telegram tidak valid.")
			}
			next.Settings.TelegramChatID = chatID
		}
		if patch.TelegramEnabled != nil {
			enabled := *patch.TelegramEnabled
			next.Settings.TelegramEnabled = &enabled
		}
		if patch.AutoReview != nil {
			enabled := *patch.AutoReview
			next.Settings.AutoReview = &enabled
		}
		if patch.ReviewerSeat != nil {
			code := strings.TrimSpace(*patch.ReviewerSeat)
			if code != "" && next.findSeat(code) == nil {
				return problem(400, "Kursi peninjau tidak dikenal.")
			}
			next.Settings.ReviewerSeat = code
		}
		if patch.DailySummaryEnabled != nil {
			enabled := *patch.DailySummaryEnabled
			next.Settings.DailySummaryEnabled = &enabled
		}
		if patch.AutoBackupEnabled != nil {
			enabled := *patch.AutoBackupEnabled
			next.Settings.AutoBackupEnabled = &enabled
		}
		applyEventLogEnabled(&next, patch.EventLogEnabled)
		if patch.DailySummaryTime != nil {
			at := strings.TrimSpace(*patch.DailySummaryTime)
			if at != "" {
				if _, err := time.Parse("15:04", at); err != nil {
					return problem(400, "Jam ringkasan harian harus berformat HH:MM.")
				}
			}
			next.Settings.DailySummaryTime = at
		}
		if patch.DailySummaryChannel != nil {
			channel := strings.TrimSpace(*patch.DailySummaryChannel)
			if channel != "" && channel != "inbox" && channel != "webhook" && channel != "telegram" {
				return problem(400, "Saluran ringkasan harian harus inbox, webhook, atau telegram.")
			}
			next.Settings.DailySummaryChannel = channel
		}
		if patch.IntegratorSeat != nil {
			code := strings.TrimSpace(*patch.IntegratorSeat)
			if code == "" || next.findSeat(code) == nil {
				return problem(400, "Kursi integrator tidak dikenal.")
			}
			next.Settings.IntegratorSeat = code
		}
		if err := applyImageSettingsPatch(&next, patch.ImageProviderID, patch.ImageModel); err != nil {
			return err
		}
		if patch.GitHubToken != nil && *patch.GitHubToken != "" {
			token := strings.TrimSpace(*patch.GitHubToken)
			if jsLength(token) > 500 || badSetting.MatchString(token) {
				return problem(400, "Token GitHub tidak valid.")
			}
			if !strings.HasPrefix(token, "••••") {
				next.Settings.GitHubToken = token
				a.rememberKeyLocked(token)
			}
		}
		if patch.MemoryEnabled != nil {
			enabled := *patch.MemoryEnabled
			next.Settings.MemoryEnabled = &enabled
		}
		if patch.OnDemandTools != nil {
			enabled := *patch.OnDemandTools
			next.Settings.OnDemandTools = &enabled
		}
		if patch.MaxToolRounds != nil {
			rounds := *patch.MaxToolRounds
			if rounds < 0 || rounds > maxToolRoundsLimit {
				return problem(400, "Putaran tool maksimum harus 0 (bawaan) atau 1–25.")
			}
			next.Settings.MaxToolRounds = rounds
		}
		if patch.ModelHealthMinutes != nil {
			minutes := *patch.ModelHealthMinutes
			if minutes < 0 || minutes > 1440 {
				return problem(400, "Interval cek kesehatan model harus 0 (mati) sampai 1440 menit.")
			}
			next.Settings.ModelHealthMinutes = &minutes
		}
		if patch.ToolPolicies != nil {
			if len(*patch.ToolPolicies) > 200 {
				return problem(400, "Terlalu banyak kebijakan tool.")
			}
			policies := make(map[string]string, len(*patch.ToolPolicies))
			for name, policy := range *patch.ToolPolicies {
				name = strings.TrimSpace(name)
				policy = strings.TrimSpace(policy)
				if !customToolNamePattern.MatchString(name) {
					return problem(400, "Nama tool kebijakan tidak valid: "+name)
				}
				if policy != "allow" && policy != "prompt" && policy != "deny" {
					return problem(400, "Kebijakan tool harus allow, prompt, atau deny: "+name)
				}
				if policy != "allow" {
					policies[name] = policy
				}
			}
			next.Settings.ToolPolicies = policies
		}
		if patch.ShellRules != nil {
			if len(*patch.ShellRules) > maxShellRules {
				return problem(400, "Terlalu banyak aturan awalan shell.")
			}
			rules := make([]shellRule, 0, len(*patch.ShellRules))
			for _, rule := range *patch.ShellRules {
				prefix := normalizeShellCommand(rule.Prefix)
				decision := strings.TrimSpace(rule.Decision)
				if prefix == "" || jsLength(prefix) > 200 || strings.Contains(prefix, "\x00") {
					return problem(400, "Awalan aturan shell tidak valid: "+rule.Prefix)
				}
				if decision != "allow" && decision != "prompt" && decision != "deny" {
					return problem(400, "Keputusan aturan shell harus allow, prompt, atau deny: "+prefix)
				}
				rules = append(rules, shellRule{Prefix: prefix, Decision: decision})
			}
			next.Settings.ShellRules = rules
		}
		if patch.CrossVerifyEnabled != nil {
			enabled := *patch.CrossVerifyEnabled
			next.Settings.CrossVerifyEnabled = &enabled
		}
		if patch.VerifierSeat != nil {
			code := strings.TrimSpace(*patch.VerifierSeat)
			if code != "" && next.findSeat(code) == nil {
				return problem(400, "Kode kursi pemeriksa tidak dikenal: "+code)
			}
			next.Settings.VerifierSeat = code
		}
		if patch.LSPServers != nil {
			if len(*patch.LSPServers) > 20 {
				return problem(400, "Terlalu banyak server LSP.")
			}
			servers := make(map[string]string, len(*patch.LSPServers))
			for lang, command := range *patch.LSPServers {
				lang = strings.TrimSpace(strings.ToLower(lang))
				command = strings.TrimSpace(command)
				if lang == "" || jsLength(lang) > 30 || badSetting.MatchString(lang) {
					return problem(400, "Nama bahasa LSP tidak valid.")
				}
				if jsLength(command) > 500 || strings.Contains(command, "\x00") {
					return problem(400, "Perintah server LSP tidak valid.")
				}
				if command != "" {
					servers[lang] = command
				}
			}
			next.Settings.LSPServers = servers
		}
		if patch.RoundRobin != nil {
			next.Settings.RoundRobin = *patch.RoundRobin
		}
		if patch.DemoFallback != nil {
			next.Settings.DemoFallback = *patch.DemoFallback
		}
		if patch.BaseURL != nil {
			base := strings.TrimRight(strings.TrimSpace(*patch.BaseURL), "/")
			if base != "" {
				u, err := url.Parse(base)
				if err != nil || u.Hostname() == "" {
					return problem(400, "Base URL harus URL HTTP atau HTTPS yang valid.")
				}
				if !validHTTPURL(u) || u.RawQuery != "" || u.ForceQuery || strings.Contains(base, "#") {
					return problem(400, "Base URL harus HTTP/HTTPS tanpa kredensial, query, atau fragmen.")
				}
				u.Host = strings.ToLower(u.Host)
				next.Settings.BaseURL = strings.TrimRight(u.String(), "/")
			} else {
				next.Settings.BaseURL = ""
			}
		}
		if patch.ClearAPIKey {
			next.Settings.APIKey = ""
		} else if patch.APIKey != nil && *patch.APIKey != "" {
			key := *patch.APIKey
			if jsLength(key) > 4096 || badSetting.MatchString(key) {
				return problem(400, "API key tidak valid.")
			}
			if !strings.HasPrefix(key, "••••") {
				next.Settings.APIKey = strings.TrimSpace(key)
			}
		}
		// Tulis balik field gateway ke provider aktif agar daftar provider
		// tetap konsisten dengan pengaturan tunggal lama. Hanya field yang
		// benar-benar dibawa patch yang disinkronkan, agar patch pengaturan
		// lain (mis. integratorSeat) tidak mengosongkan nama/BaseURL provider.
		if active := next.findProvider(next.Settings.ActiveProviderID); active != nil {
			if patch.BaseURL != nil {
				active.BaseURL = next.Settings.BaseURL
			}
			if patch.APIKey != nil || patch.ClearAPIKey {
				active.APIKey = next.Settings.APIKey
			}
			if patch.ProviderName != nil {
				active.Name = next.Settings.ProviderName
			}
			if patch.GatewayProtocol != nil {
				active.Protocol = next.Settings.GatewayProtocol
			}
		}
		// Bila belum ada provider aktif tetapi settings kini punya gateway
		// (konfigurasi lama lewat /api/settings), buat provider dari
		// settings agar daftar provider selalu mencerminkan gateway yang
		// dipakai.
		if next.findProvider(next.Settings.ActiveProviderID) == nil && strings.TrimSpace(next.Settings.BaseURL) != "" {
			name := strings.TrimSpace(next.Settings.ProviderName)
			if name == "" {
				if u, err := url.Parse(next.Settings.BaseURL); err == nil && u.Hostname() != "" {
					name = u.Hostname()
				} else {
					name = "Gateway Utama"
				}
			}
			proto := next.Settings.GatewayProtocol
			if proto == "" {
				proto = "openai"
			}
			id := "prov-utama"
			if next.findProvider(id) != nil {
				id = newProviderID()
			}
			next.Providers = append(next.Providers, gatewayProvider{ID: id, Name: name, BaseURL: next.Settings.BaseURL, APIKey: next.Settings.APIKey, Protocol: proto})
			next.Settings.ActiveProviderID = id
		}
	}
	if next.Settings.BaseURL != a.data.Settings.BaseURL || next.Settings.APIKey != a.data.Settings.APIKey || next.Settings.GatewayProtocol != a.data.Settings.GatewayProtocol {
		next.Connection = nil
	}
	a.rememberKeyLocked(next.Settings.APIKey)
	if err := a.persistLocked(next); err != nil {
		return err
	}
	a.data = next
	return nil
}

func validHTTPURL(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
