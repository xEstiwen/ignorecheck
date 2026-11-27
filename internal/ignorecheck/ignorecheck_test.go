package ignorecheck

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func newRepo(t *testing.T, gitignore string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git is not available: %v %s", err, out)
	}
	if gitignore != "" {
		write(t, dir, ".gitignore", gitignore)
	}
	for _, f := range files {
		write(t, dir, f, "x")
	}
	return dir
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, o Options) []Finding {
	t.Helper()
	o.Dir = dir
	got, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestUnanchoredNameSwallowsSourceDirectories(t *testing.T) {
	dir := newRepo(t, "tool\ntool.exe\n", "cmd/tool/main.go", "internal/tool/run.go", "internal/tool/run_test.go", "main.go")
	got := run(t, dir, Options{})
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want 1", got)
	}
	f := got[0]
	if f.Pattern != "tool" || f.Count != 3 || f.Line != 1 || f.Source != ".gitignore" {
		t.Errorf("finding = %+v", f)
	}
	if !strings.Contains(f.Suggestion, "/tool") {
		t.Errorf("suggestion = %q, want the anchored form", f.Suggestion)
	}
}

func TestAnchoredBinaryIsFine(t *testing.T) {
	dir := newRepo(t, "/tool\n/tool.exe\n", "cmd/tool/main.go", "internal/tool/run.go")
	write(t, dir, "tool", "binary")
	write(t, dir, "tool.exe", "binary")
	if got := run(t, dir, Options{}); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestBuildOutputIsExpected(t *testing.T) {
	dir := newRepo(t, "node_modules/\ndist/\ntarget/\n__pycache__/\n.venv/\n",
		"node_modules/lib/index.js", "dist/app.js", "target/debug/x.rs", "pkg/__pycache__/a.py", ".venv/lib/site.py", "src/app.ts")
	if got := run(t, dir, Options{}); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestNonSourceFilesAreIgnored(t *testing.T) {
	dir := newRepo(t, "*.log\n.env\nsecrets/\n", "app.log", ".env", "secrets/key.pem", "main.go")
	if got := run(t, dir, Options{}); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestWildcardRuleIsReportedWithGenericAdvice(t *testing.T) {
	dir := newRepo(t, "*_gen.go\n", "a_gen.go", "pkg/b_gen.go", "c.go")
	got := run(t, dir, Options{})
	if len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("findings = %+v", got)
	}
	if strings.Contains(got[0].Suggestion, "anchor") {
		t.Errorf("a wildcard rule should not get the anchoring advice: %q", got[0].Suggestion)
	}
}

func TestAllowSilencesKnownRules(t *testing.T) {
	dir := newRepo(t, "*_gen.go\n", "a_gen.go")
	if got := run(t, dir, Options{Allow: []string{"*_gen.go"}}); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestExtraExtensionsAndSkipDirs(t *testing.T) {
	dir := newRepo(t, "gen/\nvendored/\n", "gen/a.zig", "vendored/b.go")
	if got := run(t, dir, Options{}); len(got) != 1 || got[0].Files[0] != "vendored/b.go" {
		t.Fatalf("default run = %+v", got)
	}
	got := run(t, dir, Options{Extensions: []string{".zig"}, SkipDirs: []string{"vendored"}})
	if len(got) != 1 || got[0].Files[0] != "gen/a.zig" {
		t.Fatalf("customised run = %+v", got)
	}
}

func TestGroupsByRuleAndCapsExamples(t *testing.T) {
	dir := newRepo(t, "a\nb\n", "a/1.go", "a/2.go", "a/3.go", "a/4.go", "b/1.go")
	got := run(t, dir, Options{MaxExamples: 2})
	if len(got) != 2 {
		t.Fatalf("findings = %+v", got)
	}
	if got[0].Pattern != "a" || got[0].Count != 4 || len(got[0].Files) != 2 {
		t.Errorf("first finding = %+v, want the larger group first with 2 examples", got[0])
	}
	if got[1].Pattern != "b" || got[1].Count != 1 {
		t.Errorf("second finding = %+v", got[1])
	}
}

func TestPathsWithSpaces(t *testing.T) {
	dir := newRepo(t, "my dir/\n", "my dir/main.go")
	got := run(t, dir, Options{})
	if len(got) != 1 || got[0].Files[0] != "my dir/main.go" {
		t.Fatalf("findings = %+v", got)
	}
}

func TestRunFromSubdirectory(t *testing.T) {
	dir := newRepo(t, "tool\n", "cmd/tool/main.go", "docs/readme.md")
	got := run(t, filepath.Join(dir, "docs"), Options{})
	if len(got) != 1 {
		t.Fatalf("findings = %+v", got)
	}
}

func TestCleanRepo(t *testing.T) {
	dir := newRepo(t, "", "main.go")
	if got := run(t, dir, Options{}); len(got) != 0 {
		t.Fatalf("findings = %+v", got)
	}
}

func TestNotARepository(t *testing.T) {
	if _, err := Run(context.Background(), Options{Dir: t.TempDir()}); err == nil {
		t.Fatal("want an error outside a git repository")
	}
}

func TestSuggest(t *testing.T) {
	cases := map[string]string{
		"scout":     "/scout",
		"*_gen.go":  "narrow",
		"cmd/tool":  "narrow",
		"/anchored": "narrow",
		"!keep":     "review",
	}
	for pattern, want := range cases {
		if got := suggest(pattern); !strings.Contains(got, want) {
			t.Errorf("suggest(%q) = %q, want it to contain %q", pattern, got, want)
		}
	}
}
