package musehood

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Tes regresi Fix 3: rollback gagal-simpan harus membatalkan mutasi
// sungguhan, bukan hanya header struct. `previous := a.data` menyalin
// header slice/map saja — elemen yang diubah di tempat (isi pesan,
// memori kursi, entri map) tetap berubah walau a.data dikembalikan.
// clone() harus menyalin dalam tiap slice/map/pointer.

func richDataForCloneTest() data {
	truePtr := true
	model := "hc/DeepSeek-V4.1-Flash"
	d := data{
		Version: 1,
		Group:   identity{"Musehood", "/avatars/group.svg"},
		Owner:   owner{identity{"Arman", "/avatars/owner.svg"}, true},
		Seats: []seat{{
			identity: identity{"Plamo", "/avatars/m01.svg"}, Code: "M01", Role: "Pelaksana",
			Provider: "gateway", Model: &model, Memory: "ingat A",
			FallbackModels: []string{"rs/kimi-k3.1-pro"}, DisabledTools: []string{"run_shell"},
			Skills: []string{"golang-testing"}, AutoMemory: &truePtr,
			Health: &providerHealth{OK: true, LatencyMs: 120},
		}},
		Settings: settings{
			RoundRobin: true, ToolsEnabled: &truePtr,
			MCPServers: []mcpServerConfig{{Name: "s1", Args: []string{"--x"}, Env: map[string]string{"K": "V"}}},
			LSPServers: map[string]string{"go": "gopls"}, ToolPolicies: map[string]string{"run_shell": "prompt"},
			ShellRules: []shellRule{{Prefix: "ls", Decision: "allow"}},
		},
		Providers: []gatewayProvider{{ID: "prov-1", Name: "hc", Alias: "hc", BaseURL: "https://x", APIKey: "k"}},
		Messages: []*message{{
			ID: "m1", Text: "halo", Status: "completed",
			Reactions:  []reaction{{Emoji: "👍", Count: 1}},
			ToolsUsed:  []string{"run_shell"},
			Sources:    []messageSource{{DocID: "d1", DocName: "doc", Chunk: 1, Score: 5}},
			ToolCalls:  []toolCallRecord{{Name: "run_shell", Arg: "ls", OK: true}},
			Tags:       []string{"t1"},
			Attachment: &attachment{URL: "/uploads/a.png", Name: "a.png"},
			Rollout: &rolloutRecord{Seat: "M01", ToolsUsed: []string{"run_shell"},
				CrossVerify: &crossVerifyRecord{Seat: "M02", Verdict: "OK", Tools: []string{"run_tests"}}},
		}},
		Jobs:       []*job{{ID: "j1", Prompt: "kerjakan", Status: "processing", Steps: []step{{Seat: "M01", Kind: "chat", Status: "pending"}}}},
		Connection: &connection{Models: []string{"a", "b"}, TestedAt: "t"},
		Rooms: []room{{ID: "room-utama", Name: "Utama", SeatCodes: []string{"M01"},
			Todos:       []roomTodo{{ID: "td1", Text: "kerjakan X", Status: "pending"}},
			Checkpoints: []roomCheckpoint{{ID: "c1", Label: "awal"}}}},
		Presets: []seatPreset{{ID: "p1", Name: "P", Seats: []presetSeat{{
			Code: "M01", Model: &model, Skills: []string{"golang-testing"},
		}}}},
		Stats:               map[string]*usageStat{"seat:M01": {Requests: 3}},
		Scheduled:           []scheduledMessage{{ID: "s1", Text: "ingatkan"}},
		ToolLog:             []toolLogEntry{{Tool: "run_shell", SeatCode: "M01"}},
		DailyUsage:          map[string]map[string]*dailyUsage{"2026-12-08": {"M01": {TokensIn: 10}}},
		ProviderDailyUsage:  map[string]map[string]*dailyUsage{"prov-1": {"2026-12-08": {TokensIn: 5}}},
		SkillUsage:          map[string]int{"golang-testing": 2},
		LoginLog:            []loginEvent{{Time: "t", IP: "1.2.3.4", Success: true}},
		TelegramPrefsByChat: map[string]telegramChatPrefs{"123": {Seat: "M01"}},
		Documents:           []roomDocument{{ID: "d1", Name: "doc", Chunks: []string{"isi satu"}}},
		Memories:            []durableMemory{{ID: "mem1", Text: "fakta A", Tags: []string{"tag1"}, SeatCode: "M01"}},
		HubMessages:         []hubMessageRecord{{ID: "h1", Text: "pesan hub"}},
		Delegations:         []hubDelegation{{ID: "dg1", Status: "pending"}},
	}
	return d
}

func TestDataCloneDeep(t *testing.T) {
	orig := richDataForCloneTest()
	cloned := orig.clone()
	if !reflect.DeepEqual(orig, cloned) {
		t.Fatal("clone harus sama persis dengan aslinya sebelum mutasi")
	}

	// Mutasi dalam pada salinan ASLI — klon tidak boleh ikut berubah.
	orig.Seats[0].Memory = "diubah"
	orig.Seats[0].Skills[0] = "diubah"
	*orig.Seats[0].Model = "diubah"
	orig.Seats[0].FallbackModels = append(orig.Seats[0].FallbackModels, "baru")
	orig.Seats[0].Health.OK = false
	*orig.Seats[0].AutoMemory = false
	*orig.Settings.ToolsEnabled = false
	orig.Settings.MCPServers[0].Args[0] = "diubah"
	orig.Settings.MCPServers[0].Env["K"] = "diubah"
	orig.Settings.LSPServers["go"] = "diubah"
	orig.Settings.ToolPolicies["run_shell"] = "deny"
	orig.Settings.ShellRules[0].Prefix = "diubah"
	orig.Messages[0].Text = "diubah"
	orig.Messages[0].ToolCalls[0].Name = "diubah"
	orig.Messages[0].Tags = append(orig.Messages[0].Tags, "baru")
	orig.Messages[0].Attachment.Name = "diubah"
	orig.Messages[0].Rollout.ToolsUsed[0] = "diubah"
	orig.Messages[0].Rollout.CrossVerify.Tools[0] = "diubah"
	orig.Messages = append(orig.Messages, &message{ID: "m2"})
	orig.Jobs[0].Steps[0].Status = "diubah"
	orig.Connection.Models[0] = "diubah"
	orig.Rooms[0].SeatCodes[0] = "diubah"
	orig.Rooms[0].Todos[0].Text = "diubah"
	orig.Presets[0].Seats[0].Skills[0] = "diubah"
	orig.Stats["seat:M01"].Requests = 99
	orig.Scheduled[0].Text = "diubah"
	orig.ToolLog[0].Tool = "diubah"
	orig.DailyUsage["2026-12-08"]["M01"].TokensIn = 99
	orig.ProviderDailyUsage["prov-1"]["2026-12-08"].TokensIn = 99
	orig.SkillUsage["golang-testing"] = 99
	orig.LoginLog[0].IP = "diubah"
	prefs := orig.TelegramPrefsByChat["123"]
	prefs.Seat = "diubah"
	orig.TelegramPrefsByChat["123"] = prefs
	orig.Documents[0].Chunks[0] = "diubah"
	orig.Memories[0].Text = "diubah"
	orig.Memories[0].Tags[0] = "diubah"
	orig.HubMessages[0].Text = "diubah"
	orig.Delegations[0].Status = "diubah"

	want := richDataForCloneTest()
	if !reflect.DeepEqual(cloned, want) {
		t.Fatalf("klon ikut berubah sesudah aslinya dimutasi:\nklon: %+v\nmau: %+v", cloned, want)
	}
}

// TestDataCloneRollbackPattern membuktikan pola call-site: snapshot
// dengan clone, mutasi, lalu kembalikan — semua mutasi harus hilang.
func TestDataCloneRollbackPattern(t *testing.T) {
	d := richDataForCloneTest()
	previous := d.clone()
	d.Seats[0].Memory = "baru"
	d.Messages[0].Text = "baru"
	d.Messages = append(d.Messages, &message{ID: "m2", Text: "baru"})
	d.Memories = append(d.Memories, durableMemory{ID: "mem2", Text: "baru"})
	d.Stats["seat:M01"].Requests = 99
	d = previous
	if !reflect.DeepEqual(d, richDataForCloneTest()) {
		t.Fatal("rollback dengan clone harus mengembalikan semua mutasi")
	}
}

// failStore adalah backend penyimpanan yang selalu gagal menyimpan
// (simulasi disk penuh) untuk menguji rollback jalur memori.
type failStore struct{ err error }

func (failStore) load() (data, error) { return data{}, errors.New("muat gagal") }
func (s failStore) save(data) error   { return s.err }

// TestMemoryToolsRollbackOnSaveError: toolMemoryRetain, toolMemoryEdit
// (update/delete), dan toolLearn harus memutar balik mutasi memorinya
// bila saveLocked gagal — sebelumnya ketiganya tidak memutar balik
// sama sekali.
func TestMemoryToolsRollbackOnSaveError(t *testing.T) {
	app := &App{dir: t.TempDir(), store: failStore{err: errors.New("disk penuh (simulasi)")}, data: data{
		Memories: []durableMemory{{ID: "mem1", Text: "fakta A", Tags: []string{"t1"}, SeatCode: "M01"}},
	}}
	s := seat{Code: "M01", Name: "Plamo"}
	cfg := settings{}
	if out := app.toolMemoryRetain(cfg, s, "fakta baru"); !strings.Contains(out, "gagal menyimpan") {
		t.Fatalf("retain harus gagal menyimpan, dapat %q", out)
	}
	if len(app.data.Memories) != 1 || app.data.Memories[0].Text != "fakta A" {
		t.Fatalf("retain gagal harus memutar balik: %+v", app.data.Memories)
	}
	if out := app.toolMemoryEdit(cfg, "update mem1\nteks baru"); !strings.Contains(out, "gagal menyimpan") {
		t.Fatalf("edit update harus gagal menyimpan, dapat %q", out)
	}
	if app.data.Memories[0].Text != "fakta A" {
		t.Fatalf("edit update gagal harus memutar balik, dapat %q", app.data.Memories[0].Text)
	}
	if out := app.toolMemoryEdit(cfg, "delete mem1"); !strings.Contains(out, "gagal menyimpan") {
		t.Fatalf("edit delete harus gagal menyimpan, dapat %q", out)
	}
	if len(app.data.Memories) != 1 {
		t.Fatalf("edit delete gagal harus memutar balik: %d entri", len(app.data.Memories))
	}
	if out := app.toolLearn(cfg, s, "Judul\nisi pelajaran"); !strings.Contains(out, "gagal menyimpan") {
		t.Fatalf("learn harus gagal menyimpan, dapat %q", out)
	}
	if len(app.data.Memories) != 1 {
		t.Fatalf("learn gagal harus memutar balik: %d entri", len(app.data.Memories))
	}
}
