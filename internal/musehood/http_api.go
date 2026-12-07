package musehood

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a *App) api(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	path := r.URL.Path
	var want string
	switch path {
	case "/api/state", "/api/queue/muse", "/api/stats", "/api/search", "/api/skills", "/api/tools", "/api/tool-log", "/api/event-log", "/api/personas", "/api/update/check", "/api/roles", "/api/memories", "/api/rollout", "/api/rollouts", "/api/git/projects", "/api/git/status", "/api/git/diff", "/api/git/log", "/api/debug/state":
		want = http.MethodGet
	case "/api/providers", "/api/rooms", "/api/presets", "/api/scheduled", "/api/templates", "/api/chains", "/api/mcp-servers":
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			return 0, nil, problem(405, "Metode tidak diizinkan untuk endpoint ini.")
		}
		want = r.Method
	case "/api/settings", "/api/message", "/api/test-connection", "/api/test-model", "/api/progress", "/api/clear", "/api/upload-avatar", "/api/upload-image", "/api/upload-file", "/api/seats", "/api/vote", "/api/login", "/api/logout", "/api/lock", "/api/pin", "/api/totp/setup", "/api/totp/enable", "/api/totp/disable", "/api/debate", "/api/skills/install", "/api/update/apply", "/api/external-token/regenerate", "/api/external/message", "/api/abtest", "/api/ollama/detect", "/api/ollama/add", "/api/review", "/api/commit-workflow", "/api/autoresearch", "/api/git/stage", "/api/git/commit", "/api/git/push", "/api/debug/launch", "/api/debug/breakpoint", "/api/debug/breakpoint/remove", "/api/debug/breakpoint/toggle", "/api/debug/step", "/api/debug/evaluate", "/api/debug/watch", "/api/debug/watch/remove", "/api/debug/stop":
		want = http.MethodPost
	default:
		if strings.HasPrefix(path, "/api/queue/muse/") && !strings.Contains(strings.TrimPrefix(path, "/api/queue/muse/"), "/") {
			want = http.MethodPost
		} else if strings.HasPrefix(path, "/api/seats/") && strings.HasSuffix(path, "/persona") && r.Method == http.MethodPost {
			want = http.MethodPost
		} else if strings.HasPrefix(path, "/api/seats/") && strings.HasSuffix(path, "/clone") && r.Method == http.MethodPost {
			want = http.MethodPost
		} else if strings.HasPrefix(path, "/api/seats/") && !strings.Contains(strings.TrimPrefix(path, "/api/seats/"), "/") {
			want = http.MethodDelete
		} else if strings.HasPrefix(path, "/api/memories/") && !strings.Contains(strings.TrimPrefix(path, "/api/memories/"), "/") && r.Method == http.MethodDelete {
			want = http.MethodDelete
		} else if strings.HasPrefix(path, "/api/rooms/") {
			rest := strings.TrimPrefix(path, "/api/rooms/")
			parts := strings.Split(rest, "/")
			if len(parts) == 1 && parts[0] != "" {
				if r.Method == http.MethodDelete {
					want = http.MethodDelete
				} else if r.Method == http.MethodPost {
					want = http.MethodPost
				} else {
					w.Header().Set("Allow", "POST, DELETE")
					return 0, nil, problem(405, "Metode tidak diizinkan untuk endpoint ini.")
				}
			} else if len(parts) == 2 && (parts[1] == "activate" || parts[1] == "summarize" || parts[1] == "archive" || parts[1] == "branch" || parts[1] == "participants" || parts[1] == "checkpoint" || parts[1] == "rewind" || parts[1] == "todos") && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 3 && parts[1] == "todos" && r.Method == http.MethodDelete {
				want = http.MethodDelete
			} else if len(parts) == 4 && parts[1] == "todos" && parts[3] == "status" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 2 && parts[1] == "documents" && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
				want = r.Method
			} else if len(parts) == 3 && parts[1] == "documents" && r.Method == http.MethodGet {
				want = http.MethodGet
			} else if len(parts) == 3 && parts[1] == "participants" && parts[2] == "remove" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 4 && parts[1] == "documents" && parts[3] == "delete" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/presets/") {
			rest := strings.TrimPrefix(path, "/api/presets/")
			parts := strings.Split(rest, "/")
			if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodDelete {
				want = http.MethodDelete
			} else if len(parts) == 2 && parts[1] == "apply" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/providers/") {
			rest := strings.TrimPrefix(path, "/api/providers/")
			parts := strings.Split(rest, "/")
			if len(parts) == 1 && parts[0] != "" {
				if r.Method == http.MethodDelete {
					want = http.MethodDelete
				} else if r.Method == http.MethodPost {
					want = http.MethodPost
				} else {
					w.Header().Set("Allow", "POST, DELETE")
					return 0, nil, problem(405, "Metode tidak diizinkan untuk endpoint ini.")
				}
			} else if len(parts) == 2 && parts[1] == "activate" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 2 && parts[1] == "models" && r.Method == http.MethodGet {
				want = http.MethodGet
			} else if len(parts) == 2 && parts[1] == "test-models" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 2 && parts[1] == "health" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 2 && parts[1] == "latency-test" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/chains/") {
			rest := strings.TrimPrefix(path, "/api/chains/")
			parts := strings.Split(rest, "/")
			if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else if len(parts) == 2 && (parts[1] == "delete" || parts[1] == "run") && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/abtest/") {
			rest := strings.TrimPrefix(path, "/api/abtest/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "pick" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/approvals/") && !strings.Contains(strings.TrimPrefix(path, "/api/approvals/"), "/") {
			want = http.MethodPost
		} else if strings.HasPrefix(path, "/api/questions/") && !strings.Contains(strings.TrimPrefix(path, "/api/questions/"), "/") {
			want = http.MethodPost
		} else if strings.HasPrefix(path, "/api/mcp-servers/") {
			rest := strings.TrimPrefix(path, "/api/mcp-servers/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "delete" && r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
			}
		} else if strings.HasPrefix(path, "/api/templates/") && !strings.Contains(strings.TrimPrefix(path, "/api/templates/"), "/") {
			if r.Method == http.MethodDelete {
				want = http.MethodDelete
			} else if r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				w.Header().Set("Allow", "POST, DELETE")
				return 0, nil, problem(405, "Metode tidak diizinkan untuk endpoint ini.")
			}
		} else if strings.HasPrefix(path, "/api/scheduled/") && !strings.Contains(strings.TrimPrefix(path, "/api/scheduled/"), "/") {
			if r.Method == http.MethodDelete {
				want = http.MethodDelete
			} else if r.Method == http.MethodPost {
				want = http.MethodPost
			} else {
				w.Header().Set("Allow", "POST, DELETE")
				return 0, nil, problem(405, "Metode tidak diizinkan untuk endpoint ini.")
			}
		} else if _, _, ok := messageAction(path); ok {
			want = http.MethodPost
		} else {
			return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
		}
	}
	if err := method(w, r, want); err != nil {
		return 0, nil, err
	}
	switch path {
	case "/api/login":
		return a.login(w, r)
	case "/api/logout", "/api/lock":
		return a.logout(w, r)
	case "/api/external-token/regenerate":
		return a.respondLocked(200, func() (any, error) {
			token, err := a.regenerateExternalTokenLocked()
			if err != nil {
				return nil, err
			}
			return map[string]any{"token": token}, nil
		})
	case "/api/external/message":
		return a.externalMessage(w, r)
	case "/api/update/check":
		out, err := a.updateCheck(r.Context())
		if err != nil {
			return 0, nil, err
		}
		return 200, mustJSON(out), nil
	case "/api/update/apply":
		out, err := a.updateApply(r.Context())
		if err != nil {
			return 0, nil, err
		}
		return 200, mustJSON(out), nil
	case "/api/pin":
		return a.setPIN(w, r)
	case "/api/totp/setup", "/api/totp/enable", "/api/totp/disable":
		return a.totpEndpoint(w, r)
	case "/api/skills/install":
		var body struct {
			URL       string `json:"url"`
			Overwrite bool   `json:"overwrite"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		name, err := a.installSkill(r.Context(), body.URL, body.Overwrite)
		if err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"name": name, "source": "lokal"}, nil
		})
	case "/api/git/projects", "/api/git/status", "/api/git/diff", "/api/git/log", "/api/git/stage", "/api/git/commit", "/api/git/push":
		return a.gitUI(w, r)
	case "/api/debug/state", "/api/debug/launch", "/api/debug/breakpoint", "/api/debug/breakpoint/remove", "/api/debug/breakpoint/toggle", "/api/debug/step", "/api/debug/evaluate", "/api/debug/watch", "/api/debug/watch/remove", "/api/debug/stop":
		return a.debugUI(w, r)
	case "/api/debate":
		var body struct {
			SeatA  string `json:"seatA"`
			SeatB  string `json:"seatB"`
			Topic  string `json:"topic"`
			RoomID string `json:"roomId"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(202, func() (any, error) {
			j, err := a.submitDebateLocked(body.SeatA, body.SeatB, body.Topic, body.RoomID)
			if err != nil {
				return nil, err
			}
			return a.jobResponseLocked(j), nil
		})
	case "/api/personas":
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"personas": builtinPersonas}, nil
		})
	case "/api/roles":
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"roles": builtinRoles}, nil
		})
	case "/api/chains":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				items := a.data.Chains
				if items == nil {
					items = []promptChain{}
				}
				return map[string]any{"chains": items}, nil
			})
		}
		var input chainInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createChainLocked(input) })
	case "/api/abtest":
		var body struct {
			Text   string `json:"text"`
			ModelA string `json:"modelA"`
			ModelB string `json:"modelB"`
			RoomID string `json:"roomId"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(202, func() (any, error) {
			group, ids, err := a.startABTestLocked(body.Text, body.ModelA, body.ModelB, body.RoomID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"group": group, "messages": ids}, nil
		})
	case "/api/ollama/detect":
		var body struct {
			BaseURL string `json:"baseUrl"`
		}
		if r.ContentLength > 0 {
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
		}
		base, err := validateOllamaBaseURL(body.BaseURL)
		if err != nil {
			return 0, nil, err
		}
		models, err := a.detectOllama(r.Context(), base)
		if err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"baseUrl": base, "models": models}, nil
		})
	case "/api/ollama/add":
		var body struct {
			BaseURL string `json:"baseUrl"`
			Model   string `json:"model"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) { return a.addOllamaProviderLocked(body.BaseURL, body.Model) })
	case "/api/state":
		return a.respondLocked(200, func() (any, error) { return a.stateLocked(), nil })
	case "/api/rooms":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				return map[string]any{"rooms": a.roomViewsLocked(), "activeRoomId": a.data.ActiveRoomID}, nil
			})
		}
		var input roomInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createRoomLocked(input) })
	case "/api/presets":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) { return map[string]any{"presets": a.data.Presets}, nil })
		}
		var body struct {
			Name string `json:"name"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createPresetLocked(body.Name) })
	case "/api/templates":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				items := a.data.Templates
				if items == nil {
					items = []discussionTemplate{}
				}
				return map[string]any{"templates": items}, nil
			})
		}
		var input templateInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createTemplateLocked(input) })
	case "/api/scheduled":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				items := a.data.Scheduled
				if items == nil {
					items = []scheduledMessage{}
				}
				return map[string]any{"scheduled": items}, nil
			})
		}
		var input scheduledInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createScheduledLocked(input) })
	case "/api/skills":
		return a.respondLocked(200, func() (any, error) {
			skills := a.loadSkills()
			for i := range skills {
				skills[i].Usage = a.data.SkillUsage[skills[i].Name]
			}
			return map[string]any{"skills": skills}, nil
		})
	case "/api/tools":
		return a.respondLocked(200, func() (any, error) {
			builtin := make([]string, 0, len(builtinToolNames))
			for name := range builtinToolNames {
				builtin = append(builtin, name)
			}
			slices.Sort(builtin)
			sandboxOK, sandboxReason := a.sandboxStatus()
			sandboxMode := "bubblewrap"
			if !sandboxOK {
				sandboxMode = "fallback"
			}
			return map[string]any{"tools": a.loadCustomTools(), "builtin": builtin, "mcp": a.mcpToolViews(a.data.Settings.MCPServers), "sandbox": map[string]any{"available": sandboxOK, "mode": sandboxMode, "reason": sandboxReason}}, nil
		})
	case "/api/review":
		var input reviewInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(202, func() (any, error) { return a.reviewLocked(input) })
	case "/api/commit-workflow":
		var input commitWorkflowInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		dir, err := a.ensureProject(input.Project)
		if err != nil {
			return 0, nil, problem(400, err.Error())
		}
		ensureProjectGitignore(dir)
		if !input.Approve {
			groups, err := proposeCommitGroups(r.Context(), dir)
			if err != nil {
				return 0, nil, problem(400, err.Error())
			}
			return a.respondLocked(200, func() (any, error) {
				return map[string]any{"groups": groups, "note": "Kirim ulang dengan approve:true (boleh mengubah pesan grup) untuk menjalankan commit. Push terpisah lewat tool github_push."}, nil
			})
		}
		done, err := executeCommitGroups(r.Context(), dir, input.Groups)
		if err != nil {
			return 0, nil, problem(400, err.Error())
		}
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"committed": done}, nil
		})
	case "/api/autoresearch":
		var input autoresearchInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		result, err := a.runAutoresearch(r.Context(), input)
		if err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) { return result, nil })
	case "/api/memories":
		return a.respondLocked(200, func() (any, error) {
			memories := a.data.Memories
			if memories == nil {
				memories = []durableMemory{}
			}
			return map[string]any{"memories": memories}, nil
		})
	case "/api/mcp-servers":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				return map[string]any{"servers": a.mcpServerViewsLocked()}, nil
			})
		}
		var input mcpServerConfig
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			if err := a.upsertMCPServerLocked(input); err != nil {
				return nil, err
			}
			return map[string]any{"servers": a.mcpServerViewsLocked()}, nil
		})
	case "/api/tool-log":
		return a.toolLogEndpoint(w, r)
	case "/api/event-log":
		return a.eventLogEndpoint(w, r)
	case "/api/stats":
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"stats": a.statsWithCostLocked(), "cacheHits": a.cacheHitCount(), "reactions": a.reactionsStatsLocked(), "ratings": a.ratingsStatsLocked()}, nil
		})
	case "/api/rollout":
		messageID := r.URL.Query().Get("messageId")
		return a.respondLocked(200, func() (any, error) {
			m := a.findMessageLocked(messageID)
			if m == nil {
				return nil, problem(404, "Pesan tidak ditemukan.")
			}
			if m.Rollout == nil {
				return nil, problem(404, "Pesan ini tidak punya rollout (balasan lama atau tanpa loop tool).")
			}
			return map[string]any{"messageId": m.ID, "rollout": m.Rollout, "toolCalls": m.ToolCalls, "replay": rolloutReplayText(m)}, nil
		})
	case "/api/rollouts":
		roomID := r.URL.Query().Get("roomId")
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		if limit > 200 {
			limit = 200
		}
		return a.respondLocked(200, func() (any, error) {
			type entry struct {
				MessageID   string `json:"messageId"`
				RoomID      string `json:"roomId"`
				CreatedAt   string `json:"createdAt"`
				Seat        string `json:"seat"`
				SeatName    string `json:"seatName,omitempty"`
				Model       string `json:"model,omitempty"`
				Rounds      int    `json:"rounds"`
				StopReason  string `json:"stopReason"`
				ToolsUsed   int    `json:"toolsUsed"`
				WroteCode   bool   `json:"wroteCode"`
				Verified    bool   `json:"verified"`
				VerifyOK    bool   `json:"verifyOk"`
				CrossVerify string `json:"crossVerify,omitempty"`
			}
			entries := []entry{}
			for i := len(a.data.Messages) - 1; i >= 0 && len(entries) < limit; i-- {
				m := a.data.Messages[i]
				if m.Rollout == nil {
					continue
				}
				if roomID != "" && m.RoomID != roomID {
					continue
				}
				e := entry{
					MessageID: m.ID, RoomID: m.RoomID, CreatedAt: m.CreatedAt,
					Seat: m.Rollout.Seat, SeatName: m.Rollout.SeatName, Model: m.Rollout.Model,
					Rounds: m.Rollout.Rounds, StopReason: m.Rollout.StopReason,
					ToolsUsed: len(m.Rollout.ToolsUsed), WroteCode: m.Rollout.WroteCode,
					Verified: m.Rollout.Verified, VerifyOK: m.Rollout.VerifyOK,
				}
				if m.Rollout.CrossVerify != nil {
					e.CrossVerify = m.Rollout.CrossVerify.Verdict
				}
				entries = append(entries, e)
			}
			return map[string]any{"rollouts": entries}, nil
		})
	case "/api/search":
		query := r.URL.Query()
		filters := searchFilters{
			Seat:            query.Get("seat"),
			Room:            query.Get("room"),
			From:            query.Get("from"),
			To:              query.Get("to"),
			HasImage:        query.Get("hasImage") == "1",
			IncludeArchived: query.Get("includeArchived") == "1",
			Tag:             query.Get("tag"),
		}
		return a.respondLocked(200, func() (any, error) { return a.searchLocked(query.Get("q"), filters), nil })
	case "/api/vote":
		var body struct {
			RoomID string `json:"roomId"`
		}
		if r.ContentLength > 0 {
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
		}
		return a.respondLocked(202, func() (any, error) {
			j, err := a.submitVoteLocked(body.RoomID)
			if err != nil {
				return nil, err
			}
			return a.jobResponseLocked(j), nil
		})
	case "/api/providers":
		if r.Method == http.MethodGet {
			return a.respondLocked(200, func() (any, error) {
				views := a.data.providerViews()
				a.overlayHealth(views)
				return map[string]any{"providers": views}, nil
			})
		}
		var input providerInput
		if err := readObject(w, r, &input); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) { return a.createProviderLocked(input) })
	case "/api/settings":
		var patch settingsUpdate
		if err := readObject(w, r, &patch); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(200, func() (any, error) {
			if err := a.updateSettingsLocked(patch); err != nil {
				return nil, err
			}
			return a.stateLocked(), nil
		})
	case "/api/message":
		var body struct {
			Text       string      `json:"text"`
			ReplyTo    string      `json:"replyTo"`
			ImageURL   string      `json:"imageUrl"`
			Attachment *attachment `json:"attachment"`
			RoomID     string      `json:"roomId"`
			TemplateID string      `json:"templateId"`
			Author     string      `json:"author"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		if body.TemplateID == "" {
			// @file + !cmd ala opencode/pi diperluas sebelum masuk
			// antrean (di luar kunci: !cmd menjalankan proses).
			body.Text = a.expandOwnerMessage(r.Context(), body.Text)
		}
		return a.respondLocked(202, func() (any, error) {
			if body.TemplateID == "" {
				// Slash command: /<nama-template> <teks> menjalankan
				// template diskusi bernama itu (padanan custom
				// commands opencode/pi untuk chat multi-kursi).
				if strings.HasPrefix(strings.TrimSpace(body.Text), "/") {
					name, rest, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body.Text), "/")), " ")
					for _, t := range a.data.Templates {
						if strings.EqualFold(t.Name, name) {
							if strings.TrimSpace(rest) == "" {
								return nil, problem(400, "Slash command /"+name+" butuh teks sesudahnya.")
							}
							j, err := a.submitTemplateLocked(rest, body.RoomID, t.ID)
							if err != nil {
								return nil, err
							}
							return a.jobResponseLocked(j), nil
						}
					}
				}
			}
			if body.TemplateID != "" {
				j, err := a.submitTemplateLocked(body.Text, body.RoomID, body.TemplateID)
				if err != nil {
					return nil, err
				}
				return a.jobResponseLocked(j), nil
			}
			j, err := a.submitLocked(body.Text, body.ReplyTo, body.ImageURL, body.Attachment, body.RoomID, body.Author, false)
			if err != nil {
				return nil, err
			}
			return a.jobResponseLocked(j), nil
		})
	case "/api/progress":
		return a.respondLocked(202, func() (any, error) {
			j, err := a.progressLocked()
			if err != nil {
				return nil, err
			}
			return a.jobResponseLocked(j), nil
		})
	case "/api/clear":
		var body struct {
			RoomID string `json:"roomId"`
		}
		if r.ContentLength > 0 {
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
		}
		return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.clearLocked(body.RoomID) })
	case "/api/queue/muse":
		a.noteWorkerPoll()
		return a.respondLocked(200, func() (any, error) { return map[string]any{"requests": a.pendingLocked()}, nil })
	case "/api/test-connection":
		return a.testConnection(r.Context())
	case "/api/test-model":
		var body struct {
			Model string `json:"model"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.testModel(r.Context(), body.Model)
	case "/api/upload-avatar":
		return a.uploadAvatar(w, r)
	case "/api/upload-image":
		return a.uploadImage(w, r)
	case "/api/upload-file":
		return a.uploadFile(w, r)
	case "/api/seats":
		var body struct {
			Name  string `json:"name"`
			Role  string `json:"role"`
			Model string `json:"model"`
		}
		if err := readObject(w, r, &body); err != nil {
			return 0, nil, err
		}
		return a.respondLocked(201, func() (any, error) {
			created, err := a.createSeatLocked(body.Name, body.Role, body.Model)
			if err != nil {
				return nil, err
			}
			return created, nil
		})
	default:
		if strings.HasPrefix(path, "/api/chains/") {
			rest := strings.TrimPrefix(path, "/api/chains/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "delete" {
				return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.deleteChainLocked(parts[0]) })
			}
			if len(parts) == 2 && parts[1] == "run" {
				var body struct {
					Text   string `json:"text"`
					RoomID string `json:"roomId"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(202, func() (any, error) { return a.runChainLocked(parts[0], body.Text, body.RoomID) })
			}
			if len(parts) == 1 {
				var input chainInput
				if err := readObject(w, r, &input); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.updateChainLocked(parts[0], input) })
			}
		}
		if strings.HasPrefix(path, "/api/abtest/") {
			rest := strings.TrimPrefix(path, "/api/abtest/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "pick" {
				var body struct {
					MessageID string `json:"messageId"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.pickABWinnerLocked(parts[0], body.MessageID) })
			}
		}
		if strings.HasPrefix(path, "/api/templates/") {
			id := strings.TrimPrefix(path, "/api/templates/")
			if r.Method == http.MethodDelete {
				return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.deleteTemplateLocked(id) })
			}
			var input templateInput
			if err := readObject(w, r, &input); err != nil {
				return 0, nil, err
			}
			return a.respondLocked(200, func() (any, error) { return a.updateTemplateLocked(id, input) })
		}
		if strings.HasPrefix(path, "/api/scheduled/") {
			id := strings.TrimPrefix(path, "/api/scheduled/")
			if r.Method == http.MethodDelete {
				return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.deleteScheduledLocked(id) })
			}
			var input scheduledInput
			if err := readObject(w, r, &input); err != nil {
				return 0, nil, err
			}
			return a.respondLocked(200, func() (any, error) { return a.updateScheduledLocked(id, input) })
		}
		if strings.HasPrefix(path, "/api/approvals/") {
			id := strings.TrimPrefix(path, "/api/approvals/")
			var body struct {
				Approved bool `json:"approved"`
			}
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
			if !a.decideApproval(id, body.Approved) {
				return 0, nil, problem(404, "Permintaan persetujuan tidak ditemukan atau sudah kedaluwarsa.")
			}
			return a.respondLocked(200, func() (any, error) { return a.stateLocked(), nil })
		}
		if strings.HasPrefix(path, "/api/questions/") {
			id := strings.TrimPrefix(path, "/api/questions/")
			var body struct {
				Answer string `json:"answer"`
			}
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
			if len([]rune(body.Answer)) > maxAnswerChars {
				return 0, nil, problem(400, "Jawaban terlalu panjang.")
			}
			if !a.answerQuestion(id, body.Answer) {
				return 0, nil, problem(404, "Pertanyaan tidak ditemukan atau sudah kedaluwarsa.")
			}
			return a.respondLocked(200, func() (any, error) { return a.stateLocked(), nil })
		}
		if strings.HasPrefix(path, "/api/mcp-servers/") {
			rest := strings.TrimPrefix(path, "/api/mcp-servers/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "delete" {
				return a.respondLocked(200, func() (any, error) {
					if err := a.deleteMCPServerLocked(parts[0]); err != nil {
						return nil, err
					}
					return map[string]any{"servers": a.mcpServerViewsLocked()}, nil
				})
			}
			return 0, nil, problem(404, "Endpoint API tidak ditemukan.")
		}
		if strings.HasPrefix(path, "/api/memories/") {
			id := strings.TrimPrefix(path, "/api/memories/")
			return a.respondLocked(200, func() (any, error) {
				for i := range a.data.Memories {
					if a.data.Memories[i].ID == id {
						a.data.Memories = append(a.data.Memories[:i], a.data.Memories[i+1:]...)
						return map[string]bool{"ok": true}, a.saveLocked()
					}
				}
				return nil, problem(404, "Memori tidak ditemukan.")
			})
		}
		if strings.HasPrefix(path, "/api/rooms/") {
			rest := strings.TrimPrefix(path, "/api/rooms/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "activate" {
				return a.respondLocked(200, func() (any, error) { return a.activateRoomLocked(parts[0]) })
			}
			if len(parts) == 2 && parts[1] == "archive" {
				var body struct {
					Archived bool `json:"archived"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.archiveRoomLocked(parts[0], body.Archived) })
			}
			if len(parts) == 2 && parts[1] == "summarize" {
				return a.respondLocked(202, func() (any, error) {
					j, err := a.summarizeRoomLocked(parts[0])
					if err != nil {
						return nil, err
					}
					return a.jobResponseLocked(j), nil
				})
			}
			if len(parts) == 2 && parts[1] == "branch" {
				var body struct {
					BranchID string `json:"branchId"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.switchBranchLocked(parts[0], body.BranchID) })
			}
			if len(parts) == 2 && parts[1] == "participants" {
				var body struct {
					Name string `json:"name"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.addParticipantLocked(parts[0], body.Name) })
			}
			if len(parts) == 2 && parts[1] == "checkpoint" {
				var body struct {
					Label string `json:"label"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(201, func() (any, error) {
					room := a.data.findRoom(parts[0])
					if room == nil {
						return nil, problem(404, "Ruang tidak ditemukan.")
					}
					cp, err := a.addCheckpointLocked(room, body.Label)
					if err != nil {
						return nil, err
					}
					return map[string]any{"checkpoint": cp}, a.saveLocked()
				})
			}
			if len(parts) == 2 && parts[1] == "rewind" {
				var body struct {
					CheckpointID string `json:"checkpointId"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) {
					room := a.data.findRoom(parts[0])
					if room == nil {
						return nil, problem(404, "Ruang tidak ditemukan.")
					}
					cp := findCheckpointLocked(room, body.CheckpointID)
					if cp == nil {
						return nil, problem(404, "Checkpoint tidak ditemukan.")
					}
					removed := a.rewindRoomLocked(room, cp)
					if err := a.saveLocked(); err != nil {
						return nil, err
					}
					return map[string]any{"removed": removed, "state": a.stateLocked()}, nil
				})
			}
			if len(parts) == 2 && parts[1] == "todos" {
				var body struct {
					Text string `json:"text"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(201, func() (any, error) {
					room := a.data.findRoom(parts[0])
					if room == nil {
						return nil, problem(404, "Ruang tidak ditemukan.")
					}
					todo, err := a.addRoomTodoLocked(room, body.Text)
					if err != nil {
						return nil, err
					}
					return map[string]any{"todo": todo}, a.saveLocked()
				})
			}
			if len(parts) == 3 && parts[1] == "todos" {
				return a.respondLocked(200, func() (any, error) {
					room := a.data.findRoom(parts[0])
					if room == nil {
						return nil, problem(404, "Ruang tidak ditemukan.")
					}
					if err := a.deleteRoomTodoLocked(room, parts[2]); err != nil {
						return nil, err
					}
					return map[string]bool{"ok": true}, a.saveLocked()
				})
			}
			if len(parts) == 4 && parts[1] == "todos" && parts[3] == "status" {
				var body struct {
					Status string `json:"status"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) {
					room := a.data.findRoom(parts[0])
					if room == nil {
						return nil, problem(404, "Ruang tidak ditemukan.")
					}
					if err := a.updateRoomTodoLocked(room, parts[2], body.Status); err != nil {
						return nil, err
					}
					return map[string]bool{"ok": true}, a.saveLocked()
				})
			}
			if len(parts) == 3 && parts[1] == "participants" && parts[2] == "remove" {
				var body struct {
					Name string `json:"name"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.removeParticipantLocked(parts[0], body.Name) })
			}
			if len(parts) == 2 && parts[1] == "documents" {
				if r.Method == http.MethodGet {
					return a.respondLocked(200, func() (any, error) { return a.listDocumentsLocked(parts[0]) })
				}
				return a.uploadDocument(w, r, parts[0])
			}
			if len(parts) == 3 && parts[1] == "documents" && parts[2] == "search" {
				query := r.URL.Query().Get("q")
				return a.respondLocked(200, func() (any, error) { return a.searchDocumentsLocked(parts[0], query) })
			}
			if len(parts) == 3 && parts[1] == "documents" {
				return a.respondLocked(200, func() (any, error) { return a.getDocumentLocked(parts[0], parts[2]) })
			}
			if len(parts) == 4 && parts[1] == "documents" && parts[3] == "delete" {
				return a.respondLocked(200, func() (any, error) { return map[string]bool{"ok": true}, a.deleteDocumentLocked(parts[0], parts[2]) })
			}
			if len(parts) == 1 {
				if r.Method == http.MethodDelete {
					return a.respondLocked(200, func() (any, error) { return a.deleteRoomLocked(parts[0]) })
				}
				var input roomInput
				if err := readObject(w, r, &input); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.updateRoomLocked(parts[0], input) })
			}
		}
		if strings.HasPrefix(path, "/api/presets/") {
			rest := strings.TrimPrefix(path, "/api/presets/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "apply" {
				return a.respondLocked(200, func() (any, error) { return a.applyPresetLocked(parts[0]) })
			}
			if len(parts) == 1 {
				return a.respondLocked(200, func() (any, error) { return a.deletePresetLocked(parts[0]) })
			}
		}
		if strings.HasPrefix(path, "/api/providers/") {
			rest := strings.TrimPrefix(path, "/api/providers/")
			parts := strings.Split(rest, "/")
			if len(parts) == 2 && parts[1] == "activate" {
				return a.respondLocked(200, func() (any, error) {
					if err := a.activateProviderLocked(parts[0]); err != nil {
						return nil, err
					}
					return a.stateLocked(), nil
				})
			}
			if len(parts) == 2 && parts[1] == "models" {
				return a.fetchProviderModels(r.Context(), parts[0])
			}
			if len(parts) == 2 && parts[1] == "test-models" {
				var body struct {
					Models []string `json:"models"`
				}
				if err := readObject(w, r, &body); err != nil {
					return 0, nil, err
				}
				return a.testProviderModels(r.Context(), parts[0], body.Models)
			}
			if len(parts) == 2 && parts[1] == "health" {
				a.mu.Lock()
				p := a.data.findProvider(parts[0])
				if p == nil {
					a.mu.Unlock()
					return 0, nil, problem(404, "Provider tidak ditemukan.")
				}
				provider := *p
				a.mu.Unlock()
				health := a.checkProviderHealth(r.Context(), provider)
				return a.respondLocked(200, func() (any, error) {
					return map[string]any{"providerId": parts[0], "health": health}, nil
				})
			}
			if len(parts) == 2 && parts[1] == "latency-test" {
				return a.latencyTest(r.Context(), parts[0])
			}
			if len(parts) == 1 {
				if r.Method == http.MethodDelete {
					return a.respondLocked(200, func() (any, error) {
						if err := a.deleteProviderLocked(parts[0]); err != nil {
							return nil, err
						}
						return map[string]bool{"ok": true}, nil
					})
				}
				var input providerInput
				if err := readObject(w, r, &input); err != nil {
					return 0, nil, err
				}
				return a.respondLocked(200, func() (any, error) { return a.updateProviderLocked(parts[0], input) })
			}
		}
		if strings.HasPrefix(path, "/api/seats/") && strings.HasSuffix(path, "/persona") {
			code := strings.TrimSuffix(strings.TrimPrefix(path, "/api/seats/"), "/persona")
			var body struct {
				PersonaID string `json:"personaId"`
			}
			if err := readObject(w, r, &body); err != nil {
				return 0, nil, err
			}
			return a.respondLocked(200, func() (any, error) { return a.applyPersonaLocked(code, body.PersonaID) })
		}
		if strings.HasPrefix(path, "/api/seats/") && strings.HasSuffix(path, "/clone") {
			code := strings.TrimSuffix(strings.TrimPrefix(path, "/api/seats/"), "/clone")
			return a.respondLocked(201, func() (any, error) {
				clone, err := a.cloneSeatLocked(code)
				if err != nil {
					return nil, err
				}
				return map[string]any{"seat": clone}, nil
			})
		}
		if strings.HasPrefix(path, "/api/seats/") && !strings.Contains(strings.TrimPrefix(path, "/api/seats/"), "/") {
			code := strings.TrimPrefix(path, "/api/seats/")
			return a.respondLocked(200, func() (any, error) {
				if err := a.deleteSeatLocked(code); err != nil {
					return nil, err
				}
				return map[string]bool{"ok": true}, nil
			})
		}
		if id, action, ok := messageAction(r.URL.Path); ok {
			return a.messageAction(w, r, id, action)
		}
		var reply workerReply
		if err := readObject(w, r, &reply); err != nil {
			return 0, nil, err
		}
		return a.workerRespond(r.Context(), strings.TrimPrefix(path, "/api/queue/muse/"), reply)
	}
}
func (a *App) jobResponseLocked(j *job) any {
	messages := []*message{}
	for _, m := range a.data.Messages {
		if m.JobID == j.ID {
			messages = append(messages, m)
		}
	}
	queue := []map[string]string{}
	for _, s := range j.Steps {
		if s.QueueID != "" {
			queue = append(queue, map[string]string{"id": s.QueueID, "seat": s.Seat, "kind": s.Kind})
		}
	}
	return map[string]any{"jobId": j.ID, "status": j.Status, "messages": messages, "queue": queue}
}
func (a *App) testConnection(ctx context.Context) (int, json.RawMessage, error) {
	a.mu.Lock()
	cfg := a.data.Settings
	a.mu.Unlock()
	models, err := a.models(ctx, cfg)
	if err != nil {
		return 0, nil, err
	}
	return a.respondLocked(200, func() (any, error) {
		if a.data.Settings.BaseURL != cfg.BaseURL || a.data.Settings.APIKey != cfg.APIKey {
			return nil, problem(409, "Gateway berubah saat diuji. Jalankan Tes Koneksi lagi.")
		}
		c := &connection{Models: models, TestedAt: now()}
		previous := a.data.Connection
		a.data.Connection = c
		if err := a.saveLocked(); err != nil {
			a.data.Connection = previous
			return nil, err
		}
		seats := []map[string]any{}
		for _, s := range a.data.Seats {
			out := map[string]any{"code": s.Code, "name": s.Name, "provider": s.Provider, "available": true}
			if s.Model != nil {
				out["model"] = *s.Model
				out["available"] = slices.Contains(models, *s.Model)
			}
			seats = append(seats, out)
		}
		return map[string]any{"models": models, "seats": seats, "testedAt": c.TestedAt}, nil
	})
}

// testOneModel mengirim satu prompt minimal ke satu model dan melaporkan
// latensi serta cuplikan balasan. Dipakai Tes Model per kursi maupun
// Tes Models massal per provider.
func (a *App) testOneModel(ctx context.Context, cfg settings, model string) (int64, string, error) {
	start := time.Now()
	history := []gatewayMessage{
		{"system", "You are a helpful assistant. Reply concisely."},
		{"user", "Balas dengan satu kata: OK"},
	}
	raw, err := a.protocolChat(ctx, cfg, model, history)
	if err != nil {
		return 0, "", err
	}
	text, err := parseProtocolText(protocolOf(cfg), string(raw))
	if err != nil {
		return 0, "", err
	}
	reply := strings.TrimSpace(text)
	if runes := []rune(reply); len(runes) > 200 {
		reply = string(runes[:200]) + "…"
	}
	return time.Since(start).Milliseconds(), reply, nil
}

// testModel mengirim satu prompt minimal ke model gateway aktif dan
// melaporkan apakah model benar-benar menjawab, beserta latensi dan cuplikan
// balasan. Berbeda dengan Tes Koneksi (yang hanya mengambil daftar model),
// endpoint ini membuktikan model bisa dipakai.
func (a *App) testModel(ctx context.Context, model string) (int, json.RawMessage, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return 0, nil, problem(400, "Nama model wajib diisi untuk diuji.")
	}
	if jsLength(model) > 200 || badSetting.MatchString(model) {
		return 0, nil, problem(400, "Nama model tidak valid.")
	}
	a.mu.Lock()
	cfg := a.data.Settings
	cfg, testName := a.data.resolveModelProviderLocked(cfg, model)
	a.mu.Unlock()
	latency, reply, err := a.testOneModel(ctx, cfg, testName)
	if err != nil {
		return 0, nil, err
	}
	result := map[string]any{"ok": true, "model": model, "latencyMs": latency, "reply": reply, "testedAt": now()}
	return a.respondLocked(200, func() (any, error) { return result, nil })
}

// fetchProviderModels mengambil daftar model dari satu provider tanpa harus
// menjadikannya aktif. Untuk provider aktif, hasilnya juga disimpan ke
// Connection seperti Tes Koneksi, supaya status ketersediaan model kursi ikut
// diperbarui.
func (a *App) fetchProviderModels(ctx context.Context, id string) (int, json.RawMessage, error) {
	a.mu.Lock()
	p := a.data.findProvider(id)
	if p == nil {
		a.mu.Unlock()
		return 0, nil, problem(404, "Provider tidak ditemukan.")
	}
	cfg := a.data.providerConfig(a.data.Settings, *p)
	active := p.ID == a.data.Settings.ActiveProviderID
	a.mu.Unlock()
	models, err := a.models(ctx, cfg)
	if err != nil {
		return 0, nil, err
	}
	if !active {
		return a.respondLocked(200, func() (any, error) {
			return map[string]any{"providerId": id, "models": models, "testedAt": now()}, nil
		})
	}
	return a.respondLocked(200, func() (any, error) {
		c := &connection{Models: models, TestedAt: now()}
		previous := a.data.Connection
		a.data.Connection = c
		if err := a.saveLocked(); err != nil {
			a.data.Connection = previous
			return nil, err
		}
		return map[string]any{"providerId": id, "models": models, "testedAt": c.TestedAt}, nil
	})
}

const maxTestModels = 10

// testProviderModels menguji tiap model dari daftar (maksimal 10) dengan satu
// prompt minimal dan melaporkan hasilnya per model. Model yang gagal tidak
// menghentikan pengujian model lain; total waktu dibatasi 180 detik.
func (a *App) testProviderModels(ctx context.Context, id string, models []string) (int, json.RawMessage, error) {
	if len(models) == 0 {
		return 0, nil, problem(400, "Daftar model untuk diuji wajib diisi.")
	}
	if len(models) > maxTestModels {
		return 0, nil, problem(400, "Maksimal 10 model dapat diuji sekaligus.")
	}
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
	results := []map[string]any{}
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || jsLength(model) > 200 || badSetting.MatchString(model) {
			results = append(results, map[string]any{"model": model, "ok": false, "error": "Nama model tidak valid."})
			continue
		}
		latency, reply, err := a.testOneModel(ctx, cfg, model)
		if err != nil {
			// Tampilkan error gateway asli (terpotong): publicError
			// menyamarkannya menjadi pesan penyimpanan yang menyesatkan
			// sehingga model mati tidak bisa didiagnosis dari UI.
			results = append(results, map[string]any{"model": model, "ok": false, "error": truncateRunes(err.Error(), 300)})
			continue
		}
		results = append(results, map[string]any{"model": model, "ok": true, "latencyMs": latency, "reply": reply})
	}
	return a.respondLocked(200, func() (any, error) {
		return map[string]any{"providerId": id, "results": results}, nil
	})
}
func (a *App) workerRespond(ctx context.Context, id string, reply workerReply) (int, json.RawMessage, error) {
	a.mu.Lock()
	s := a.activeQueueLocked(id)
	if s == nil {
		a.mu.Unlock()
		return 0, nil, problem(404, "Request Muse tidak ditemukan atau sudah selesai.")
	}
	kind := s.Kind
	_, err := a.readQueueRequest(id)
	_, existsErr := os.Stat(a.queuePath("responses", id))
	a.mu.Unlock()
	if err != nil {
		return 0, nil, problem(404, "File request Muse tidak ditemukan.")
	}
	if existsErr == nil {
		return 0, nil, problem(409, "Request Muse sudah memiliki respons.")
	}
	if !errors.Is(existsErr, os.ErrNotExist) {
		return 0, nil, existsErr
	}
	validated, err := a.validateWorker(ctx, kind, reply)
	if err != nil {
		return 0, nil, err
	}
	return a.respondLocked(200, func() (any, error) {
		if a.activeQueueLocked(id) == nil {
			return nil, problem(404, "Request Muse tidak ditemukan atau sudah selesai.")
		}
		file := a.queuePath("responses", id)
		if _, err := os.Stat(file); err == nil {
			return nil, problem(409, "Request Muse sudah memiliki respons.")
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		validated.Text = a.redactLocked(validated.Text)
		validated.Error = a.redactLocked(validated.Error)
		if err := writeJSONFile(file, validated); err != nil {
			return nil, err
		}
		a.tickLocked()
		return map[string]any{"ok": true, "id": id}, nil
	})
}
func avatarFor(d *data, target string) *string {
	switch target {
	case "group":
		return &d.Group.Avatar
	case "owner":
		return &d.Owner.Avatar
	default:
		if s := d.findSeat(target); s != nil {
			return &s.Avatar
		}
		return nil
	}
}
func (a *App) uploadAvatar(w http.ResponseWriter, r *http.Request) (int, json.RawMessage, error) {
	r.Body = http.MaxBytesReader(w, r.Body, avatarLimit+64*1024)
	if err := r.ParseMultipartForm(avatarLimit + 64*1024); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return 0, nil, problem(413, "Ukuran avatar maksimal 2 MB.")
		}
		return 0, nil, problem(400, "Unggahan avatar harus berupa multipart yang valid.")
	}
	defer r.MultipartForm.RemoveAll()
	target := r.FormValue("target")
	if len(r.MultipartForm.File["avatar"]) != 1 {
		return 0, nil, problem(400, "Pilih satu file gambar untuk diunggah.")
	}
	file, _, err := r.FormFile("avatar")
	if err != nil {
		return 0, nil, problem(400, "Pilih file gambar untuk diunggah.")
	}
	defer file.Close()
	raw, large, err := limitedRead(file, avatarLimit)
	if large {
		return 0, nil, problem(413, "Ukuran avatar maksimal 2 MB.")
	}
	if err != nil {
		return 0, nil, err
	}
	return a.respondLocked(200, func() (any, error) {
		dest := avatarFor(&a.data, target)
		if dest == nil {
			return nil, problem(400, "Target avatar harus group, owner, atau kode kursi.")
		}
		path, err := a.saveImage(raw, "avatars")
		if err != nil {
			return nil, err
		}
		previous := *dest
		*dest = path
		if err := a.saveLocked(); err != nil {
			*dest = previous
			_ = os.Remove(filepath.Join(a.dir, path[1:]))
			return nil, err
		}
		return map[string]string{"avatar": path, "target": target}, nil
	})
}
