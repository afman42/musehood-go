package musehood

import "testing"

// TestStateViewOmitsInternalFields: /api/state hanya membawa field yang
// dibaca frontend (tipe State di frontend/src/lib/types.ts). Field
// internal (jobs, jadwal, memori, hub, delegasi, pemakaian skill/harian,
// offset Telegram, ringkasan harian) punya endpoint sendiri atau murni
// internal, jadi tidak boleh ikut payload polling/SSE refetch.
func TestStateViewOmitsInternalFields(t *testing.T) {
	f := setup(t, nil)
	f.app.mu.Lock()
	f.app.data.Scheduled = []scheduledMessage{{ID: "s1", Text: "jadwal"}}
	f.app.data.Memories = []durableMemory{{ID: "m1", Text: "memori"}}
	f.app.data.HubMessages = []hubMessageRecord{{ID: "h1", Text: "hub"}}
	f.app.data.Delegations = []hubDelegation{{ID: "d1"}}
	f.app.data.SkillUsage = map[string]int{"skill": 3}
	f.app.data.DailyUsage = map[string]map[string]*dailyUsage{"2026-12-19": {"M01": {CostUSD: 1}}}
	f.app.data.ProviderDailyUsage = map[string]map[string]*dailyUsage{"2026-12-19": {"p1": {CostUSD: 1}}}
	f.app.data.TelegramOffset = 42
	f.app.data.TelegramPrefsByChat = map[string]telegramChatPrefs{"1": {}}
	f.app.data.LastDailySummary = "2026-12-19"
	f.app.data.Settings.TOTPLastCounter = 7
	f.app.mu.Unlock()

	s := f.state()
	for _, key := range []string{
		"jobs", "scheduled", "memories", "hubMessages", "delegations",
		"skillUsage", "dailyUsage", "providerDailyUsage", "telegramOffset",
		"telegramPrefsByChat", "lastDailySummary", "workerToken", "toolLog",
		"documents",
	} {
		if _, ok := s[key]; ok {
			t.Errorf("/api/state masih membawa field internal %q", key)
		}
	}
	settings, _ := s["settings"].(object)
	if _, ok := settings["totpLastCounter"]; ok {
		t.Errorf("/api/state settings masih membawa totpLastCounter")
	}
	// Field yang dibaca frontend tetap ada.
	for _, key := range []string{
		"version", "group", "owner", "seats", "settings", "providers",
		"messages", "connection", "rooms", "activeRoomId", "presence",
		"pendingApprovals", "pendingQuestions", "reactions", "ratings",
	} {
		if _, ok := s[key]; !ok {
			t.Errorf("/api/state kehilangan field frontend %q", key)
		}
	}
}
