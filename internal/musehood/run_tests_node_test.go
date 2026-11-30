package musehood

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// nodeTestReady melaporkan apakah `node` tersedia dan mendukung --test (≥18).
func nodeTestReady(t *testing.T) bool {
	t.Helper()
	out, err := exec.Command("node", "--version").Output()
	if err != nil {
		return false
	}
	return nodeMajorVersion(string(out)) >= 18
}

func writeNodeDemoProject(t *testing.T, app *App, name, testBody string) {
	t.Helper()
	dir := app.projectDir(name)
	if err := os.MkdirAll(filepath.Join(dir, "test"), 0o777); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"package.json":         `{"name":"demo","version":"1.0.0","type":"module","scripts":{"start":"node server.js"}}` + "\n",
		"server.js":            "export const tambah = (a, b) => a + b;\n",
		"test/server.test.mjs": testBody,
	}
	for rel, body := range files {
		if err := writeProjectFile(filepath.Join(dir, rel), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
}

// Regresi keluhan 30 Nov 2026: proyek Node dengan test/server.test.mjs
// (tanpa script "test" di package.json) tidak terdeteksi run_tests.
func TestRunTestsNodeTestFiles(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node ≥18 tidak tersedia")
	}
	app := codeApp(t)
	writeNodeDemoProject(t, app, "nodedemo", `import { test } from "node:test";
import assert from "node:assert";
import { tambah } from "../server.js";
test("tambah", () => { assert.equal(tambah(2, 3), 5); });
`)
	out := runProjectTool(t, app, "run_tests", "project:nodedemo")
	if strings.Contains(out, "tidak ada tes terdeteksi") {
		t.Fatalf("run_tests tidak mendeteksi test/server.test.mjs: %q", out)
	}
	if !strings.Contains(out, "SUKSES") || !strings.Contains(out, "node --test") {
		t.Fatalf("run_tests node = %q", out)
	}
	if !strings.Contains(out, "1 lulus") {
		t.Fatalf("ringkasan node --test tidak memuat jumlah lulus: %q", out)
	}
}

func TestRunTestsNodeTestFilesFailing(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node ≥18 tidak tersedia")
	}
	app := codeApp(t)
	writeNodeDemoProject(t, app, "nodefail", `import { test } from "node:test";
import assert from "node:assert";
test("sengaja gagal", () => { assert.equal(1, 2); });
`)
	out := runProjectTool(t, app, "run_tests", "project:nodefail")
	if !strings.Contains(out, "GAGAL") || !strings.Contains(out, "1 gagal") {
		t.Fatalf("run_tests node gagal = %q", out)
	}
}

func TestRunTestsNoTestsAccurateError(t *testing.T) {
	app := codeApp(t)
	dir := app.projectDir("notests")
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := writeProjectFile(filepath.Join(dir, "server.js"), []byte("console.log(1);\n")); err != nil {
		t.Fatal(err)
	}
	out := runProjectTool(t, app, "run_tests", "project:notests")
	if !strings.Contains(out, "tidak ada tes terdeteksi") || !strings.Contains(out, "*.test.mjs") {
		t.Fatalf("pesan error run_tests tidak akurat: %q", out)
	}
}

// Node lama (<18, tanpa --test): run_tests tidak berhenti di error,
// melainkan menjalankan file tes langsung dengan node dan melaporkannya.
func TestRunTestsNodeOldDirectFallback(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node tidak tersedia")
	}
	nodeMajorOverrideForTest = 12
	defer func() { nodeMajorOverrideForTest = -1 }()
	app := codeApp(t)
	writeNodeDemoProject(t, app, "nodeold", `import assert from "node:assert";
import { tambah } from "../server.js";
assert.equal(tambah(2, 3), 5);
console.log("ok");
`)
	out := runProjectTool(t, app, "run_tests", "project:nodeold")
	if !strings.Contains(out, "SUKSES") || !strings.Contains(out, "node langsung: 1 file lulus") {
		t.Fatalf("run_tests Node lama jalur langsung = %q", out)
	}
	if !strings.Contains(out, "tidak mendukung") {
		t.Fatalf("catatan jalur cadangan tidak ada: %q", out)
	}
}

func TestRunTestsNodeOldDirectFallbackFailing(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node tidak tersedia")
	}
	nodeMajorOverrideForTest = 12
	defer func() { nodeMajorOverrideForTest = -1 }()
	app := codeApp(t)
	writeNodeDemoProject(t, app, "nodeoldfail", `import assert from "node:assert";
assert.equal(1, 2);
`)
	out := runProjectTool(t, app, "run_tests", "project:nodeoldfail")
	if !strings.Contains(out, "GAGAL") || !strings.Contains(out, "1 file gagal") {
		t.Fatalf("run_tests Node lama gagal = %q", out)
	}
}

// Node lama + runner terpasang di node_modules/.bin: runner dipakai.
func TestRunTestsNodeOldRunnerFallback(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node tidak tersedia")
	}
	nodeMajorOverrideForTest = 12
	defer func() { nodeMajorOverrideForTest = -1 }()
	app := codeApp(t)
	writeNodeDemoProject(t, app, "noderunner", `import assert from "node:assert";
assert.equal(1, 1);
`)
	bin := filepath.Join(app.projectDir("noderunner"), "node_modules", ".bin", "mocha")
	if err := os.MkdirAll(filepath.Dir(bin), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho mocha-palsu-ok\n"), 0o777); err != nil {
		t.Fatal(err)
	}
	out := runProjectTool(t, app, "run_tests", "project:noderunner")
	if !strings.Contains(out, "SUKSES") || !strings.Contains(out, "runner terpasang mocha") {
		t.Fatalf("run_tests Node lama runner = %q", out)
	}
}

// Script test ada tetapi npm tidak ditemukan di sandbox: jatuh ke node --test.
func TestRunTestsNpmMissingFallback(t *testing.T) {
	if !nodeTestReady(t) {
		t.Skip("node ≥18 tidak tersedia")
	}
	if _, err := os.Stat("/usr/bin/npm"); err == nil {
		t.Skip("npm tersedia di /usr/bin; jalur npm test yang dipakai")
	}
	app := codeApp(t)
	dir := app.projectDir("npmmissing")
	if err := os.MkdirAll(filepath.Join(dir, "test"), 0o777); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"package.json":         `{"name":"demo","type":"module","scripts":{"test":"node --test"}}` + "\n",
		"test/server.test.mjs": "import { test } from \"node:test\";\nimport assert from \"node:assert\";\ntest(\"x\", () => { assert.equal(1, 1); });\n",
	}
	for rel, body := range files {
		if err := writeProjectFile(filepath.Join(dir, rel), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	out := runProjectTool(t, app, "run_tests", "project:npmmissing")
	if !strings.Contains(out, "SUKSES") || !strings.Contains(out, "npm tidak ditemukan") || !strings.Contains(out, "node --test: 1 lulus") {
		t.Fatalf("run_tests npm hilang = %q", out)
	}
}

func TestFindNodeRunner(t *testing.T) {
	dir := t.TempDir()
	if name, _ := findNodeRunner(dir); name != "" {
		t.Fatalf("findNodeRunner kosong = %q", name)
	}
	binDir := filepath.Join(dir, "node_modules", ".bin")
	if err := os.MkdirAll(binDir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "mocha"), []byte("#!/bin/sh\n"), 0o777); err != nil {
		t.Fatal(err)
	}
	if name, _ := findNodeRunner(dir); name != "mocha" {
		t.Fatalf("findNodeRunner = %q, mau mocha", name)
	}
	if err := os.WriteFile(filepath.Join(binDir, "jest"), []byte("#!/bin/sh\n"), 0o777); err != nil {
		t.Fatal(err)
	}
	if name, _ := findNodeRunner(dir); name != "jest" {
		t.Fatalf("findNodeRunner = %q, mau jest (prioritas)", name)
	}
}

func TestNodeMajorVersion(t *testing.T) {
	cases := map[string]int{
		"v12.22.9\n":  12,
		"v18.19.0":    18,
		"v24.22.1\n":  24,
		"":            0,
		"bukan versi": 0,
	}
	for in, want := range cases {
		if got := nodeMajorVersion(in); got != want {
			t.Errorf("nodeMajorVersion(%q) = %d, mau %d", in, got, want)
		}
	}
}

func TestIsNodeTestFile(t *testing.T) {
	yes := []string{
		"test/server.test.mjs",
		"server.test.js",
		"src/app.test.cjs",
		"tests/helper.mjs",
		"__tests__/x.js",
		"test/nested/deep.mjs",
	}
	no := []string{
		"server.js",
		"src/index.mjs",
		"test_foo.py",
		"contest/winner.js",
		"latest.js",
		"testdata/fixture.js",
	}
	for _, rel := range yes {
		if !isNodeTestFile(rel) {
			t.Errorf("isNodeTestFile(%q) = false, mau true", rel)
		}
	}
	for _, rel := range no {
		if isNodeTestFile(rel) {
			t.Errorf("isNodeTestFile(%q) = true, mau false", rel)
		}
	}
}
