# AGENTS.md: working on par

Guide for AI agents (and humans) changing this repo.

## Layout

| path | what |
|---|---|
| `cmd/par/main.go` | CLI entry, flags, usage text, version |
| `cmd/par/run.go` | `run/map/race/seq` modes, worker pool, retries, timeouts, cache |
| `cmd/par/report.go` | the text/JSON report: tail, grep, dedupe, budget |
| `cmd/par/dag.go`, `watch.go`, `jobs.go` | dag mode, watch mode, background jobs + state dir |
| `cmd/par/shell.go` | per-job shell prefixes, UTF-8 environment |
| `cmd/par/proc_windows.go`, `proc_unix.go` | OS-specific: shells, process-tree kill, detaching |
| `cmd/par/par_test.go` | unit tests (`go test ./...`) |
| `test/smoke.sh` | end-to-end tests (bash; Git Bash on Windows) |
| `bench/` | `bench.sh` measures and writes `results.json` + `sample.txt`; `charts.py` draws `docs/*.svg` from them |
| `skills/par/SKILL.md` | the agent skill (also served by the Claude Code plugin) |
| `.claude-plugin/` | `plugin.json` + `marketplace.json`: `/plugin marketplace add ravegoth/agentic-par` |
| `install.sh`, `install.ps1` | one-line installers: download the latest release, verify its SHA-256 |
| `.github/workflows/` | `ci.yml` (fmt, vet, unit + smoke tests on 3 OSes), `release.yml` (tag `v*` builds 6 binaries) |

## Build and test

```sh
go vet ./...
go test ./...
go build -trimpath -o par ./cmd/par        # par.exe on Windows
bash test/smoke.sh ./par                    # must print "0 failed"
GOOS=linux go build -o /dev/null ./cmd/par  # also check the other OSes compile
GOOS=darwin go build -o /dev/null ./cmd/par
```

## Rules

- Standard library only. No dependencies.
- The report is the product: every change keeps output short and predictable. Never print more than `--budget` lines.
- Anything that stops a job must kill its whole process tree (`killTree`), never just the shell.
- OS-specific code goes in `proc_windows.go` / `proc_unix.go`, nothing OS-specific elsewhere.
- New behavior gets a check in `test/smoke.sh`. Keep the usage text, `README.md` and `skill/par/SKILL.md` in sync with flags.
- `gofmt` everything. Never commit binaries (`.gitignore` covers them).
- Benchmark numbers in the README come only from `bench/results.json`. Re-run `bench/bench.sh` and `bench/charts.py` instead of editing numbers by hand.
- Releases: bump `version` in `.claude-plugin/plugin.json`, then push a `vX.Y.Z` tag.
