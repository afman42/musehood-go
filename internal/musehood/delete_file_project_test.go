package musehood

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regresi S9 (verifikasi 4 Des 2026): kursi membuat folder+file di proyek
// default lewat mkdir/write_file, tetapi delete_file hanya mengenal folder
// kerja (sandbox), sehingga file dan folder proyek tidak bisa dihapus dan
// skenario berhenti jujur tanpa selesai. delete_file kini sadar-proyek
// seperti write_file/read_file, dan bisa menghapus folder kosong.
func TestDeleteFileProject(t *testing.T) {
	makeFixture := func(arg string) (fixture, string) {
		f := setup(t, mockToolGateway(t, "delete_file", arg))
		f.api("POST", "/api/settings", object{"seats": []object{{"code": "M01", "model": "toolbot"}}}, 200)
		dir := filepath.Join(f.app.projectsDir(), "default", "uji-vm")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "satu.txt"), []byte("apel"), 0o644); err != nil {
			t.Fatal(err)
		}
		return f, dir
	}
	approve := func(f fixture) []object {
		s := f.wait(func(s object) bool { return len(asObjects(s["pendingApprovals"])) == 1 })
		approval := asObjects(s["pendingApprovals"])[0]
		if approval["kind"] != "delete" {
			t.Fatalf("approval = %v", approval)
		}
		f.api("POST", "/api/approvals/"+approval["id"].(string), object{"approved": true}, 200)
		return f.finish(2)
	}

	// File proyek terhapus sesudah persetujuan.
	f, dir := makeFixture("project:default\nuji-vm/satu.txt")
	f.api("POST", "/api/message", object{"text": "@Plamo hapus uji-vm/satu.txt di proyek default"}, 202)
	msgs := approve(f)
	if !strings.Contains(msgs[1]["text"].(string), "terhapus") {
		t.Fatalf("penghapusan file proyek harus dilaporkan: %v", msgs[1]["text"])
	}
	if _, err := os.Stat(filepath.Join(dir, "satu.txt")); !os.IsNotExist(err) {
		t.Fatalf("file proyek harus terhapus: %v", err)
	}

	// Folder proyek yang tidak kosong ditolak dengan pesan jelas, bukan gagal diam-diam.
	// Penolakan terjadi sebelum persetujuan diminta, jadi tidak ada banner.
	f2, dir2 := makeFixture("project:default\nuji-vm")
	f2.api("POST", "/api/message", object{"text": "@Plamo hapus folder uji-vm di proyek default"}, 202)
	msgs2 := f2.finish(2)
	if !strings.Contains(msgs2[1]["text"].(string), "tidak kosong") {
		t.Fatalf("folder tidak kosong harus dijelaskan: %v", msgs2[1]["text"])
	}
	if _, err := os.Stat(dir2); err != nil {
		t.Fatalf("folder tidak kosong harus tetap ada: %v", err)
	}

	// Folder proyek kosong terhapus.
	f3, dir3 := makeFixture("project:default\nuji-vm")
	if err := os.Remove(filepath.Join(dir3, "satu.txt")); err != nil {
		t.Fatal(err)
	}
	f3.api("POST", "/api/message", object{"text": "@Plamo hapus folder uji-vm di proyek default"}, 202)
	msgs3 := approve(f3)
	if !strings.Contains(msgs3[1]["text"].(string), "terhapus") {
		t.Fatalf("penghapusan folder kosong harus dilaporkan: %v", msgs3[1]["text"])
	}
	if _, err := os.Stat(dir3); !os.IsNotExist(err) {
		t.Fatalf("folder kosong harus terhapus: %v", err)
	}
}
