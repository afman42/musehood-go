package musehood

import (
	"strings"
	"testing"
)

func TestMarkdownToTelegramV2(t *testing.T) {
	cases := map[string]string{
		"**tebal**":                       "*tebal*",
		"__tebal__":                       "*tebal*",
		"*miring*":                        "_miring_",
		"_miring_":                        "_miring_",
		"~~coret~~":                       "~coret~",
		"||rahasia||":                     "||rahasia||",
		"`kode`":                          "`kode`",
		"# Judul Besar":                   "*Judul Besar*",
		"### Sub judul":                   "*Sub judul*",
		"- item satu":                     "• item satu",
		"* item dua":                      "• item dua",
		"1. pertama":                      `1\. pertama`,
		"2) kedua":                        `2\. kedua`,
		"> kutipan penting":               ">kutipan penting",
		"[situs](https://example.com)":    "[situs](https://example.com)",
		"teks biasa.":                     `teks biasa\.`,
		"snake_case tetap":                `snake\_case tetap`,
		"**tidak ditutup":                 `\*\*tidak ditutup`,
		"harga $5 + pajak (10%)!":         `harga $5 \+ pajak \(10%\)\!`,
		"**tebal dan *miring* di dalam**": "*tebal dan _miring_ di dalam*",
		"a | b {c} = d":                   `a \| b \{c\} \= d`,
	}
	for in, want := range cases {
		if got := markdownToTelegramV2(in); got != want {
			t.Errorf("markdownToTelegramV2(%q) = %q, mau %q", in, got, want)
		}
	}

	// Blok kode: isi hanya meng-escape backtick + backslash, bahasa dipertahankan.
	block := markdownToTelegramV2("```go\nfmt.Println(\"a.b\") // *bukan miring*\n```")
	wantBlock := "```go\nfmt.Println(\"a.b\") // *bukan miring*\n```"
	if block != wantBlock {
		t.Errorf("blok kode salah:\n%q\nmau:\n%q", block, wantBlock)
	}
	// Blok kode tidak ditutup: fence penutup ditambahkan.
	open := markdownToTelegramV2("```\nkode")
	if !strings.HasSuffix(open, "```") {
		t.Errorf("blok kode terbuka tidak ditutup: %q", open)
	}
	// Contoh balasan kursi utuh dengan sintaks dasar.
	reply := markdownToTelegramV2("# Hasil\n\nSelesai **100%** tanpa error.\n\n- langkah *pertama*\n- langkah `kedua`\n\n> catatan: lihat [dokumen](https://example.com/a_b)")
	for _, want := range []string{"*Hasil*", `*100%*`, "• langkah _pertama_", "• langkah `kedua`", ">catatan: lihat [dokumen](https://example.com/a_b)"} {
		if !strings.Contains(reply, want) {
			t.Errorf("balasan utuh hilang %q di:\n%s", want, reply)
		}
	}

	// Tabel sempit -> blok kode monospace, kolom diratakan spasi.
	narrow := markdownToTelegramV2("| Nama | Skor |\n| --- | --- |\n| Ana | 9 |\n| Budi | 10 |")
	wantNarrow := "```\nNama | Skor\n-----+-----\nAna  | 9\nBudi | 10\n```"
	if narrow != wantNarrow {
		t.Errorf("tabel sempit salah:\n%q\nmau:\n%q", narrow, wantNarrow)
	}
	// Tabel lebar (>40 karakter) -> daftar "Kolom: nilai" per baris.
	wide := markdownToTelegramV2("| Nama Panjang | Keterangan Sangat Panjang | Nilai |\n| --- | --- | --- |\n| sesuatu | penjelasan yang cukup panjang | 42 |")
	if strings.Contains(wide, "```") {
		t.Errorf("tabel lebar tidak boleh jadi blok kode:\n%s", wide)
	}
	for _, want := range []string{"Nama Panjang: sesuatu", "Keterangan Sangat Panjang: penjelasan yang cukup panjang", "Nilai: 42"} {
		if !strings.Contains(wide, want) {
			t.Errorf("tabel lebar hilang %q di:\n%s", want, wide)
		}
	}
	// Baris berpipa tanpa pemisah bukan tabel.
	plain := markdownToTelegramV2("pilih a | b saja")
	if plain != `pilih a \| b saja` {
		t.Errorf("baris pipa biasa salah: %q", plain)
	}
}
