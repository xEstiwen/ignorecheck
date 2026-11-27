package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ignorecheck/internal/ignorecheck"
)

func repo(t *testing.T, gitignore string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git is not available: %v %s", err, out)
	}
	files = append(files, ".gitignore")
	for _, f := range files {
		body := "x"
		if f == ".gitignore" {
			body = gitignore
		}
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func exec2(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestExitCodeOneAndReadableReport(t *testing.T) {
	dir := repo(t, "tool\n", "cmd/tool/main.go")
	code, out, _ := exec2(t, dir)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	for _, want := range []string{".gitignore:1  tool  (1 source files ignored)", "cmd/tool/main.go", "fix: anchor it"} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q:\n%s", want, out)
		}
	}
}

func TestExitCodeZeroWhenClean(t *testing.T) {
	dir := repo(t, "/tool\n", "cmd/tool/main.go")
	code, out, _ := exec2(t, dir)
	if code != 0 || !strings.Contains(out, "ok:") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestJSON(t *testing.T) {
	dir := repo(t, "tool\n", "cmd/tool/main.go")
	code, out, _ := exec2(t, "-json", dir)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	var got []ignorecheck.Finding
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
		t.Fatalf("json: %v\n%s", err, out)
	}

	clean := repo(t, "")
	_, out, _ = exec2(t, "-json", clean)
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("clean JSON = %q, want []", out)
	}
}

func TestFlagsAreForwarded(t *testing.T) {
	dir := repo(t, "gen/\n*_gen.go\n", "gen/a.zig", "b_gen.go")
	if code, _, _ := exec2(t, "-allow", "*_gen.go", "-ext", "zig", dir); code != 1 {
		t.Errorf("extra extension was not applied, exit %d", code)
	}
	if code, _, _ := exec2(t, "-allow", "*_gen.go,gen/", dir); code != 0 {
		t.Errorf("allow list was not applied, exit %d", code)
	}
}

func TestUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"not a repo":   {t.TempDir()},
		"two paths":    {"a", "b"},
		"unknown flag": {"-nope"},
	} {
		if code, _, _ := exec2(t, args...); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

func TestVersion(t *testing.T) {
	if _, out, _ := exec2(t, "-version"); strings.TrimSpace(out) != "dev" {
		t.Errorf("version = %q", out)
	}
}
