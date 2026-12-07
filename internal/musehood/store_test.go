package musehood

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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

// --- Fix 2: data.json korup → pulih otomatis dari cadangan terbaru ---

// writeJSONTo menulis value sebagai JSON ke path (dipakai tes pemulihan).
func writeJSONTo(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDataRecoversFromNewestBackup(t *testing.T) {
	dir := t.TempDir()
	// Cadangan (rahasia sudah dikosongkan seperti backupJSONLocked).
	backup := defaultData()
	backup.Rooms[0].Name = "Utama-Pulih"
	backup.Providers = []gatewayProvider{{ID: "prov-1", Name: "hc", Alias: "hc", BaseURL: "https://x", APIKey: ""}}
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSONTo(t, filepath.Join(dir, "backups", "backup-20261207-050000.json"), backup)
	// data.json korup: JSON sintaks valid tapi gagal validasi (kursi < 7),
	// dengan rahasia yang harus diselamatkan.
	corrupt := defaultData()
	corrupt.Settings.PINHash = "garam:hash-palsu"
	corrupt.Settings.APIKey = "kunci-palsu"
	corrupt.Settings.GitHubToken = "gh-palsu"
	corrupt.Providers = []gatewayProvider{{ID: "prov-1", Name: "hc", Alias: "hc", BaseURL: "https://x", APIKey: "kunci-provider"}}
	corrupt.Seats = corrupt.Seats[:6]
	corruptRaw, err := json.Marshal(corrupt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data.json"), corruptRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := loadData(dir)
	if err != nil {
		t.Fatalf("loadData harus pulih dari cadangan, dapat error: %v", err)
	}
	if d.Rooms[0].Name != "Utama-Pulih" {
		t.Fatalf("data pulih harus dari cadangan, dapat ruang %q", d.Rooms[0].Name)
	}
	// Rahasia dari berkas korup diselamatkan (cadangan mengosongkannya).
	if d.Settings.PINHash != "garam:hash-palsu" {
		t.Errorf("PINHash harus diselamatkan dari berkas korup, dapat %q", d.Settings.PINHash)
	}
	if d.Settings.APIKey != "kunci-palsu" {
		t.Errorf("APIKey harus diselamatkan, dapat %q", d.Settings.APIKey)
	}
	if d.Settings.GitHubToken != "gh-palsu" {
		t.Errorf("GitHubToken harus diselamatkan, dapat %q", d.Settings.GitHubToken)
	}
	if len(d.Providers) != 1 || d.Providers[0].APIKey != "kunci-provider" {
		t.Errorf("APIKey provider harus diselamatkan, dapat %+v", d.Providers)
	}
	// Berkas korup dikarantina (bukan ditimpa diam-diam) dan data.json
	// kini berisi data pulih.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	quarantined := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "data.json.corrupt-") {
			quarantined = true
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, corruptRaw) {
				t.Error("berkas karantina harus berisi bytes data.json yang korup")
			}
		}
	}
	if !quarantined {
		t.Error("data.json korup harus dikarantina ke data.json.corrupt-<waktu>")
	}
	if _, err := loadData(dir); err != nil {
		t.Fatalf("muat ulang sesudah pulih harus jalan: %v", err)
	}
}

func TestLoadDataCorruptWithoutBackupFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte("{tidak valid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadData(dir); err == nil {
		t.Fatal("data.json korup tanpa cadangan harus tetap error")
	}
}

func TestLoadDataCorruptBackupAlsoFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backups", "backup-20261208-050000.json"), []byte("{rusak"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte("{rusak juga"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadData(dir); err == nil {
		t.Fatal("data.json korup + cadangan korup harus tetap error")
	}
}

func TestLoadDataValidUnchanged(t *testing.T) {
	dir := t.TempDir()
	want := defaultData()
	writeJSONTo(t, filepath.Join(dir, "data.json"), want)
	d, err := loadData(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rooms[0].Name != want.Rooms[0].Name {
		t.Fatalf("data valid harus dibaca apa adanya: %+v", d.Rooms[0])
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "data.json.corrupt-") {
			t.Fatalf("data valid tidak boleh membuat karantina: %s", e.Name())
		}
	}
}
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
	if out := app.toolMemoryEdit(cfg, s, "update mem1\nteks baru"); !strings.Contains(out, "gagal menyimpan") {
		t.Fatalf("edit update harus gagal menyimpan, dapat %q", out)
	}
	if app.data.Memories[0].Text != "fakta A" {
		t.Fatalf("edit update gagal harus memutar balik, dapat %q", app.data.Memories[0].Text)
	}
	if out := app.toolMemoryEdit(cfg, s, "delete mem1"); !strings.Contains(out, "gagal menyimpan") {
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
