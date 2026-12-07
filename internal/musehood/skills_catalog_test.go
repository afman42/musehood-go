package musehood

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestSkillCatalogPromptRelevan: katalog menampilkan skill yang relevan
// dengan tugas (nama + deskripsi saja, progressive disclosure) dan
// menandai skill yang sudah aktif di kursi.
func TestSkillCatalogPromptRelevan(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	writeSkill(t, app, "golang-testing", "---\nname: golang-testing\ndescription: Menulis dan menjalankan tes Go dengan table-driven tests.\n---\nIsi skill testing.")
	writeSkill(t, app, "resep-masakan", "---\nname: resep-masakan\ndescription: Resep masakan rumahan.\n---\nIsi skill masakan.")

	s := seat{Skills: []string{"resep-masakan"}}
	catalog := app.skillCatalogPrompt(s, "tolong tulis tes Go untuk fungsi ini")
	if !strings.Contains(catalog, "<available_skills>") || !strings.Contains(catalog, "<name>golang-testing</name>") {
		t.Fatalf("katalog harus memuat golang-testing: %q", catalog)
	}
	if !strings.Contains(catalog, "<name>resep-masakan</name>") || !strings.Contains(catalog, "<active>true</active>") {
		t.Fatalf("skill aktif harus ditandai: %q", catalog)
	}
	if strings.Contains(catalog, "Isi skill testing") {
		t.Fatalf("badan skill tidak boleh masuk katalog: %q", catalog)
	}
	if !strings.Contains(catalog, "tool skill") {
		t.Fatalf("katalog harus mengarahkan ke tool skill: %q", catalog)
	}
}

// TestToolSkillLoadBadanUtuh: tool skill memuat badan utuh melebihi batas
// lama 6000 karakter (langkah akhir tidak hilang), dibungkus
// <skill_content>, dan menaikkan hitungan pemakaian.
func TestToolSkillLoadBadanUtuh(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	longBody := "Langkah awal.\n" + strings.Repeat("Baris pengisi prosedur skill.\n", 300) + "LANGKAH-AKHIR-TUNTAS"
	writeSkill(t, app, "skill-panjang", "---\nname: skill-panjang\ndescription: Skill panjang multi-langkah.\n---\n"+longBody)

	out := app.toolSkillLoad("skill-panjang")
	if !strings.Contains(out, `<skill_content name="skill-panjang">`) || !strings.Contains(out, "LANGKAH-AKHIR-TUNTAS") {
		t.Fatalf("badan utuh harus termuat: %.200q…", out)
	}
	if app.data.SkillUsage["skill-panjang"] != 1 {
		t.Fatalf("hitungan pemakaian = %d", app.data.SkillUsage["skill-panjang"])
	}

	// Lewat jalur tool penuh dengan argumen JSON terstruktur.
	result, _ := app.runTool(context.Background(), settings{}, seat{}, "skill", `{"name":"skill-panjang"}`, true)
	if !strings.Contains(result, "LANGKAH-AKHIR-TUNTAS") {
		t.Fatalf("argumen JSON harus bekerja: %.200q…", result)
	}
}

// TestToolSkillLoadTidakDitemukan: nama salah menghasilkan error dengan
// saran skill terdekat, bukan kegagalan diam.
func TestToolSkillLoadTidakDitemukan(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	writeSkill(t, app, "golang-testing", "---\nname: golang-testing\ndescription: Tes Go.\n---\nIsi.")

	out := app.toolSkillLoad("golang-test")
	if !strings.Contains(out, "tidak ditemukan") || !strings.Contains(out, "golang-testing") {
		t.Fatalf("error harus menyarankan skill terdekat: %q", out)
	}
	if got := app.toolSkillLoad(""); !strings.Contains(got, "Error:") {
		t.Fatalf("argumen kosong harus error: %q", got)
	}
}

// TestSkillsPromptTetapDipotong: injeksi system prompt untuk skill aktif
// tetap dibatasi maxSkillBodyChars walau badan tersimpan utuh.
func TestSkillsPromptTetapDipotong(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	longBody := strings.Repeat("x", maxSkillBodyChars+500) + "EKOR"
	writeSkill(t, app, "skill-panjang", "---\nname: skill-panjang\ndescription: Panjang.\n---\n"+longBody)

	prompt := app.skillsPrompt(seat{Skills: []string{"skill-panjang"}})
	if strings.Contains(prompt, "EKOR") || !strings.Contains(prompt, "tool skill") {
		t.Fatalf("prompt harus dipotong dengan petunjuk tool skill: %.120q…", prompt)
	}
	skill, ok := app.findSkill("skill-panjang")
	if !ok || !strings.HasSuffix(skill.Body, "EKOR") {
		t.Fatalf("badan tersimpan harus utuh")
	}
}

// TestSkillCatalogDescRuneSafeTruncation: deskripsi skill di katalog
// tidak boleh terbelah di tengah rune saat dipotong ke
// maxSkillCatalogDescChars.
func TestSkillCatalogDescRuneSafeTruncation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{dir: t.TempDir()}
	// Deskripsi "x" + 100 emoji (401 byte): pemotongan byte ke 160
	// akan jatuh di tengah emoji.
	writeSkill(t, app, "emoji-desc", "---\nname: emoji-desc\ndescription: "+"x"+strings.Repeat("😀", 100)+"\n---\nIsi.")
	catalog := app.skillCatalogPrompt(seat{Skills: []string{"emoji-desc"}}, "emoji-desc")
	if !utf8.ValidString(catalog) {
		t.Fatalf("katalog memuat UTF-8 tidak valid")
	}
	if !strings.Contains(catalog, "<name>emoji-desc</name>") {
		t.Fatalf("katalog harus memuat skill: %q", catalog)
	}
}
