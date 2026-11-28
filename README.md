# ignorecheck

Find source files that your `.gitignore` is hiding from the repository.

A rule like `tool`, written to ignore a build output named `tool`, also matches every directory called `tool`. `git add -A` then silently skips `cmd/tool/` and `internal/tool/`, the commit looks fine, and CI stays green because the missing packages are simply not there to fail. The first sign is usually a user cloning a repository without its main code.

```
$ ignorecheck
.gitignore:1  tool  (2 source files ignored)
  cmd/tool/main.go
  internal/tool/run.go
  fix: anchor it to the repository root with a leading slash: /tool
```

The exit code is `1` when source files are being ignored, `0` when the repository is clean and `2` on errors, so it works as a pre-push hook or a CI step.

## Useful if you

- publish repositories where a build output has the same name as a source directory
- want a pre-push or CI guard against a bad ignore rule
- inherit a repository and want to know what its `.gitignore` is hiding

## Intent

`ignorecheck` reports, it does not repair. It never edits `.gitignore` or touches the working tree.

## How it works

It asks git which files are untracked and ignored (`git ls-files --others --ignored`), keeps those with a source file extension, skips directories where ignoring is the norm (`node_modules`, `dist`, `target`, `.venv`, and similar), and asks `git check-ignore -v` which rule is responsible. Findings are grouped by rule, so one bad line shows up once, with a count and a few example files.

It only reads. It does not modify the repository or `.gitignore`.

## Build

```bash
git clone https://github.com/xEstiwen/ignorecheck.git
cd ignorecheck
go build -o ignorecheck ./cmd/ignorecheck
```

Requires `git` on the `PATH`.

## Usage

```bash
ignorecheck                 # current repository
ignorecheck path/to/repo
ignorecheck -json
ignorecheck -allow "*_gen.go" -ext zig
```

| Flag | |
|---|---|
| `-allow` | ignore patterns that hide source on purpose, for example generated code |
| `-ext` | extra source file extensions, comma separated |
| `-skip-dir` | extra directory names where ignoring is expected |
| `-examples` | files shown per rule, default 5 |
| `-json` | machine readable output |

In CI:

```yaml
- run: go run github.com/xEstiwen/ignorecheck/cmd/ignorecheck@latest
```

Pin a released version instead of `@latest` for reproducible builds.

## Limits

- It judges by file extension. A source file in an unlisted language is not noticed, use `-ext` to add it.
- Intentionally ignored generated code is reported until you list its pattern with `-allow`.
- It does not detect source files that were never created, only files that exist on disk and are ignored.
- `git status --ignored` shows the same raw information. This tool adds the filtering and the grouping by rule. I did not find a dedicated tool for this, which does not prove there is none.

## Development

```bash
go test ./...
golangci-lint run
```

## Contributing

Bug reports and pull requests are welcome. For anything bigger than a fix, open an issue first so we can agree on the direction. Run `go test ./...` and `golangci-lint run` before sending a change, and add a test for the behaviour you touched.

## License

MIT
