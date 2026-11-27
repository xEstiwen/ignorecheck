package ignorecheck

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Finding struct {
	Pattern    string   `json:"pattern"`
	Source     string   `json:"source"`
	Line       int      `json:"line"`
	Count      int      `json:"count"`
	Files      []string `json:"files"`
	Suggestion string   `json:"suggestion"`
}

type Options struct {
	Dir        string
	Extensions []string
	SkipDirs   []string
	// Allow lists ignore patterns that are known to hide source on purpose.
	Allow       []string
	MaxExamples int
}

var defaultExtensions = split("go py rs ts tsx js jsx mjs java kt c h cc cpp hpp cs rb php swift sh ps1 sql proto tf lua ex exs")

var defaultSkipDirs = split("node_modules vendor dist build target out bin obj __pycache__ .venv venv env .next .nuxt .cache coverage .git .idea .vscode site-packages .gradle .tox .mypy_cache .pytest_cache .terraform tmp")

func split(s string) []string { return strings.Fields(s) }

func set(trimDot bool, lists ...[]string) map[string]bool {
	m := map[string]bool{}
	for _, l := range lists {
		for _, v := range l {
			if trimDot {
				v = strings.TrimPrefix(v, ".")
			}
			m[strings.ToLower(v)] = true
		}
	}
	return m
}

func git(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // fixed git subcommands
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

// Run reports source files that .gitignore keeps out of the repository,
// grouped by the rule responsible.
func Run(ctx context.Context, o Options) ([]Finding, error) {
	if o.Dir == "" {
		o.Dir = "."
	}
	if o.MaxExamples <= 0 {
		o.MaxExamples = 5
	}
	exts := set(true, defaultExtensions, o.Extensions)
	skip := set(false, defaultSkipDirs, o.SkipDirs)

	rootOut, err := git(ctx, o.Dir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	root := strings.TrimSpace(string(rootOut))

	listed, err := git(ctx, root, nil, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return nil, err
	}

	var files []string
	for _, entry := range strings.Split(string(listed), "\x00") {
		if entry == "" || hasSkipped(entry, skip) {
			continue
		}
		if strings.HasSuffix(entry, "/") {
			found, err := walk(root, strings.TrimSuffix(entry, "/"), exts, skip)
			if err != nil {
				return nil, err
			}
			files = append(files, found...)
		} else if isSource(entry, exts) {
			files = append(files, entry)
		}
	}
	files = unique(files)
	if len(files) == 0 {
		return nil, nil
	}

	var stdin bytes.Buffer
	for _, f := range files {
		stdin.WriteString(f)
		stdin.WriteByte(0)
	}
	checked, err := git(ctx, root, stdin.Bytes(), "check-ignore", "-v", "-z", "--stdin")
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, a := range o.Allow {
		allowed[a] = true
	}
	var out []Finding
	for _, f := range group(checked, o.MaxExamples) {
		if !allowed[f.Pattern] {
			out = append(out, f)
		}
	}
	return out, nil
}

func unique(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, f := range in {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func hasSkipped(p string, skip map[string]bool) bool {
	for _, part := range strings.Split(strings.TrimSuffix(p, "/"), "/") {
		if skip[strings.ToLower(part)] {
			return true
		}
	}
	return false
}

func isSource(p string, exts map[string]bool) bool {
	return exts[strings.ToLower(strings.TrimPrefix(path.Ext(p), "."))]
}

func walk(root, dir string, exts, skip map[string]bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skip[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if isSource(d.Name(), exts) {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out, err
}

// group parses `git check-ignore -v -z` output: source, line, pattern and
// path, each terminated by a NUL byte.
func group(raw []byte, maxExamples int) []Finding {
	fields := strings.Split(string(raw), "\x00")
	byRule := map[string]*Finding{}
	var order []string
	for i := 0; i+3 < len(fields); i += 4 {
		source, lineStr, pattern, file := fields[i], fields[i+1], fields[i+2], fields[i+3]
		if pattern == "" {
			continue
		}
		line, _ := strconv.Atoi(lineStr)
		key := source + ":" + lineStr + ":" + pattern
		f, ok := byRule[key]
		if !ok {
			f = &Finding{Pattern: pattern, Source: source, Line: line, Suggestion: suggest(pattern)}
			byRule[key] = f
			order = append(order, key)
		}
		f.Count++
		if len(f.Files) < maxExamples {
			f.Files = append(f.Files, file)
		}
	}
	out := make([]Finding, 0, len(order))
	for _, k := range order {
		out = append(out, *byRule[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func suggest(pattern string) string {
	if strings.HasPrefix(pattern, "!") {
		return "review this rule"
	}
	if !strings.ContainsAny(pattern, "/*?[") {
		return "anchor it to the repository root with a leading slash: /" + pattern
	}
	return "narrow the pattern, or re-include the source with a ! rule"
}
