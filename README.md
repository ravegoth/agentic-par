<div align="center">

# par

**Run many shell commands in one tool call.**<br>
A parallel command runner built for AI coding agents: short, token-cheap reports, full logs on disk.

[![CI](https://github.com/ravegoth/agentic-par/actions/workflows/ci.yml/badge.svg)](https://github.com/ravegoth/agentic-par/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ravegoth/agentic-par?color=257de0&label=release)](https://github.com/ravegoth/agentic-par/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/ravegoth/agentic-par.svg)](https://pkg.go.dev/github.com/ravegoth/agentic-par/cmd/par)
[![Go](https://img.shields.io/github/go-mod/go-version/ravegoth/agentic-par?color=00add8&logo=go&logoColor=white)](go.mod)
[![Platforms](https://img.shields.io/badge/platform-windows%20%7C%20linux%20%7C%20macOS-555)](#install)
[![Dependencies](https://img.shields.io/badge/dependencies-0-success)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)<br>
[![Claude Code plugin](https://img.shields.io/badge/Claude%20Code-plugin-d97757)](#for-ai-agents)
[![Works with](https://img.shields.io/badge/works%20with-Codex%20%7C%20Gemini%20CLI%20%7C%20Cursor%20%7C%20Aider-8a63d2)](#for-ai-agents)

<br>

<img src="docs/hero.svg" alt="par: 6.9× faster on 32 jobs, 98.7% fewer tokens checking 32 logs, 32 tool calls become 1" width="900">

[Install](#install) · [Usage](#usage) · [For AI agents](#for-ai-agents) · [Benchmarks](#benchmarks) · [Build](#build-from-source)

</div>

---

AI coding agents (Claude Code, Codex CLI, Gemini CLI, Cursor, Aider...) run shell commands **one tool call at a time** and read **every line** each command prints. Checking 8 logs, pinging 5 hosts or running 6 test shards costs 8 round trips and thousands of tokens of noise, or a whole subagent.

`par` runs them **all at once, in one call**, and prints a **short report**: status, time and the last lines of each job. Every job's full output stays on disk, so the agent opens a log only when it needs to. One static binary, zero dependencies, Windows, Linux and macOS. Think `xargs -P` or GNU parallel, but with output written for an LLM context window.

<div align="center">
<img src="docs/terminal.svg" alt="Terminal: par map checks 8 service logs in one call; repeated warnings collapse to one line, the one real error stands out" width="900">
</div>

## Install

| | |
|---|---|
| **Linux, macOS** | `curl -fsSL https://raw.githubusercontent.com/ravegoth/agentic-par/main/install.sh \| sh` |
| **Windows** (PowerShell) | `irm https://raw.githubusercontent.com/ravegoth/agentic-par/main/install.ps1 \| iex` |
| **Scoop** (Windows) | `scoop install https://github.com/ravegoth/agentic-par/releases/latest/download/par.json` |
| **Go** | `go install github.com/ravegoth/agentic-par/cmd/par@latest` |
| **Manual** | download a binary from [Releases](https://github.com/ravegoth/agentic-par/releases/latest), put `par` on your `PATH` |

The installers pick the right binary for your OS and CPU and verify its SHA-256 before installing. Check with `par version`.

## Usage

```sh
par run   "npm test" "npm run lint" "tsc --noEmit"     # run in parallel
par map   "wc -l {}" ::: *.csv                         # one job per input ({} input, {#} index; -i FILE or stdin)
par race  "curl -sf mirror-a/x" "curl -sf mirror-b/x"  # first exit-0 wins, the rest are killed
par seq   "go vet ./..." "go test ./..." --- "go build ./cmd/par"   # groups in order, parallel inside
par dag   jobs.txt                                     # "name: cmd" lines, "after: a,b" for dependencies
par watch --every 5s --until READY "curl -s localhost:8080/health"  # instead of sleep loops
par bg    run "npm run build" "npm test"               # detached: par status | wait ID | tail ID | kill ID
```

Per-job shell: prefix a command with `bash: `, `sh: `, `pwsh: `, `cmd: ` or `powershell: ` (the last two on Windows). Default is bash; on Windows that means Git Bash, never the WSL launcher.

| flag | what it does |
|---|---|
| `-j N` | parallel workers (default 8) |
| `--timeout 2m` | per-job timeout; kills the whole process tree |
| `--retry N` | retry failed jobs, backoff 1 s, 2 s, 4 s... |
| `--rate N` | max job starts per minute (be polite to APIs) |
| `--stop-on-fail` | stop everything after the first failure |
| `-q` | show only failed jobs |
| `--grep RE` | keep matching lines and show the count before tail and dedupe, e.g. `[10 matched / 100 lines]` (JSON: `matched`, including zero) |
| `--tail N` / `--fail-tail N` | lines shown per ok / failed job (default 3 / 15) |
| `--budget N` | hard cap on report lines (default 60) |
| `--dedupe` | lines printed by 2+ jobs are shown once as `xN: line` |
| `--cache 10m` | reuse the result of an identical command + cwd |
| `--json` | machine-readable report |
| `-i FILE` | `map` inputs from a file |

Exit code: `0` all ok · `1` something failed · `2` usage error · `3` watch/wait timeout.<br>
Logs: `%LOCALAPPDATA%\par` (Windows), `~/.cache/par` (Linux), `~/Library/Caches/par` (macOS), or `$PAR_HOME`. Runs older than 7 days are removed automatically.

<details>
<summary><b>dag file example</b></summary>

```text
# name: command        (an "after:" line applies to the job above it)
lint: go vet ./...
test: go test ./...
build: go build -o par ./cmd/par
after: lint, test
```

`lint` and `test` run together; `build` runs only if both succeed. A failed job skips everything that depends on it.
</details>

## For AI agents

Give your agent the skill and it reaches for `par` instead of a chain of tool calls.

**Claude Code** (plugin):

```text
/plugin marketplace add ravegoth/agentic-par
/plugin install par@agentic-par
```

**Codex CLI, Gemini CLI, Cursor, others:** copy [`skills/par/SKILL.md`](skills/par/SKILL.md) to `~/.agents/skills/par/SKILL.md`, or paste this into your `AGENTS.md` / `GEMINI.md` / rules file:

> When you need to run 2+ independent shell commands, the same command over many inputs, fallbacks, or polling, use one `par` call (`par run`, `map`, `race`, `seq`, `dag`, `watch`, `bg`) instead of several tool calls or a subagent. Add `-q` for health checks, `--grep` and `--dedupe` to cut output, `--timeout` always, `--rate` for anything on the network. Read a job's log only if the summary is not enough.

The binary must be on `PATH` either way ([Install](#install)).

**Working on this repo?** Read [`AGENTS.md`](AGENTS.md): layout, build, tests and the rules for changes.

## Benchmarks

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/scaling-time-dark.svg">
  <img alt="Wall time vs number of jobs: one tool call per job grows linearly to 34 s for 32 jobs; par stays under 5 s" src="docs/scaling-time-light.svg" width="820">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/scaling-tokens-dark.svg">
  <img alt="Tokens read vs number of logs, log scale: 88,240 with tail, 4,832 with tail | grep, 1,119 with par for 32 logs" src="docs/scaling-tokens-light.svg" width="820">
</picture>

| 32 jobs / 32 logs | one command per tool call | **par** |
|---|---|---|
| tool calls | 32 | **1** |
| wall time (jobs wait ~1 s each) | 34.3 s | **4.9 s** (6.9× faster) |
| tokens read, logs filtered with grep | 4,832 | **1,119** (−77%) |
| tokens read, raw log tails | 88,240 | **1,119** (−98.7%) |

Every number comes from [`bench/bench.sh`](bench/bench.sh) (writes [`bench/results.json`](bench/results.json); charts are drawn from it by [`bench/charts.py`](bench/charts.py)). Times are medians of 3 runs with the default `-j 8`; tokens are counted with `ttok`. Your numbers will differ with the task, the shape will not. With a single job, par adds about 0.1 s of overhead.

## Build from source

```sh
git clone https://github.com/ravegoth/agentic-par && cd agentic-par
go build -trimpath -ldflags "-s -w" -o par ./cmd/par   # par.exe on Windows
go test ./...                                          # unit tests
bash test/smoke.sh ./par                               # 35 end-to-end checks (Git Bash on Windows)
```

Needs Go (version in [`go.mod`](go.mod)), nothing else.

## How it works

Each job runs in its own shell with stdin closed and stdout + stderr written to `<run>/<n>.log`. A worker pool (`-j`) starts jobs, optionally rate-limited. Timeouts, races, `--stop-on-fail` and Ctrl+C kill the job's **whole process tree** (`taskkill /T` on Windows, process groups elsewhere), so nothing keeps running behind your back. When the jobs finish, `par` reads the logs, applies `--grep`, `--tail`, `--dedupe` and `--budget`, and prints the report. UTF-8 is forced for Python, PowerShell and `cmd`.

## License

[MIT](LICENSE)

<sub>parallel command runner · run shell commands in parallel · AI agent tools · Claude Code plugin · Claude Code skill · Codex CLI · Gemini CLI · Cursor · reduce LLM token usage · fewer tool calls · GNU parallel alternative · xargs -P alternative · kill process tree · Go CLI · Windows · Linux · macOS</sub>
