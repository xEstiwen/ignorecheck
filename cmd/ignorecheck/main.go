package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"ignorecheck/internal/ignorecheck"
)

var version = "dev"

type list []string

func (l *list) String() string { return strings.Join(*l, ",") }

func (l *list) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*l = append(*l, p)
		}
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run returns 0 when nothing was found, 1 when source files are being
// ignored and 2 on usage or git errors.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ignorecheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var ext, skip, allow list
	fs.Var(&ext, "ext", "extra source file extensions, comma separated")
	fs.Var(&skip, "skip-dir", "extra directory names that are expected to be ignored")
	fs.Var(&allow, "allow", "ignore patterns known to hide source on purpose")
	asJSON := fs.Bool("json", false, "print findings as JSON")
	examples := fs.Int("examples", 5, "files shown per rule")
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	}
	dir := "."
	if fs.NArg() > 1 {
		_, _ = fmt.Fprintln(stderr, "ignorecheck: at most one path")
		return 2
	}
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}

	findings, err := ignorecheck.Run(ctx, ignorecheck.Options{
		Dir: dir, Extensions: ext, SkipDirs: skip, Allow: allow, MaxExamples: *examples,
	})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "ignorecheck:", err)
		return 2
	}

	if *asJSON {
		if findings == nil {
			findings = []ignorecheck.Finding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(findings); err != nil {
			_, _ = fmt.Fprintln(stderr, "ignorecheck:", err)
			return 2
		}
	} else {
		writeText(stdout, findings)
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

func writeText(w io.Writer, findings []ignorecheck.Finding) {
	if len(findings) == 0 {
		_, _ = fmt.Fprintln(w, "ok: no source files are hidden by .gitignore")
		return
	}
	for _, f := range findings {
		_, _ = fmt.Fprintf(w, "%s:%d  %s  (%d source files ignored)\n", f.Source, f.Line, f.Pattern, f.Count)
		for _, file := range f.Files {
			_, _ = fmt.Fprintf(w, "  %s\n", file)
		}
		if f.Count > len(f.Files) {
			_, _ = fmt.Fprintf(w, "  ... and %d more\n", f.Count-len(f.Files))
		}
		_, _ = fmt.Fprintf(w, "  fix: %s\n\n", f.Suggestion)
	}
}
