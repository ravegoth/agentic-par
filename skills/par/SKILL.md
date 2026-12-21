---
name: par
description: Run many shell commands at once with one tool call and get a short, token-cheap report (full logs stay on disk). Use INSTEAD of several sequential shell calls or a subagent whenever you need to run 2+ independent commands, the same command over many inputs (files, hosts, logs), "first one that works" fallbacks, steps with dependencies, polling until something changes, or long jobs in the background.
---

# par: parallel command runner for agents

`par` is on PATH. It prints a compact report (status, time, last lines per job) and keeps each job's full output in a log folder (path on line 1). Read a log only when the summary is not enough.

## Pick the mode

| need | command |
|---|---|
| several different commands now | `par run "cmd1" "cmd2" "cmd3"` |
| same command over many inputs | `par map "grep -c ERROR {}" ::: a.log b.log c.log` (`{}` input, `{#}` index; or `-i list.txt`, or stdin) |
| first success wins (fallbacks, mirrors) | `par race "cmdA" "cmdB"` (losers killed with their process tree) |
| steps in order, parallel inside a step | `par seq "a" "b" --- "c"` (a and b together, then c) |
| real dependencies | `par dag jobs.txt` with `name: cmd` lines and `after: a,b` under a job |
| wait until something changes / appears | `par watch --every 5s --until "READY" --timeout 10m "cmd"` (replaces sleep loops) |
| long job that must outlive this tool call | `par bg run ...` prints an id; later `par wait ID --timeout 10m`, `par tail ID 20`, `par status`, `par kill ID` |

## Flags that save tokens

- `-q` only failures: best default for health checks.
- `--grep RE` keep matching lines. The count in `[10 matched / 100 lines]` (JSON: `matched`) is before tail and dedupe. Check the log if matches were cut. `--tail N` lines per ok job (default 3), `--fail-tail N` (default 15).
- `--dedupe` lines printed by 2+ jobs shown once as `xN: line`.
- `--budget N` hard cap on report lines (default 60).
- `--cache 10m` reuse an identical command + cwd result.
- `--json` for scripts.

## Flags for safety

- `--timeout 2m` per job (kills the tree). Always set one.
- `-j N` workers (default 8), `--retry N` with backoff, `--stop-on-fail`.
- `--rate N` starts per minute: use it for anything hitting the network, with a small `-j`.
- Per-job shell prefix: `bash: `, `sh: `, `pwsh: `, `cmd: ` (Windows). Default bash (Git Bash on Windows).

Exit code: 0 all ok, 1 something failed, 2 usage error, 3 watch/wait timeout.

## Rules

- Prefer one `par` call over N shell calls or a subagent when the commands are independent and you only need their results.
- `map` pastes inputs into the template as-is: write `"{}"` when inputs may contain spaces.
- `par` does not make risky commands safe: same rules as any shell command.
- Output lands in log files on disk: don't run commands that print secrets. `par clean` removes old runs.

## Examples

- error lines across logs: `par map --dedupe --grep 'ERROR|WARN' --tail 3 "tail -300 {}" ::: logs/*.log`
- is the network up: `par race --timeout 20s "ping -c 1 1.1.1.1" "curl -sI https://example.com"`
- lint + test, then build: `par seq --timeout 5m "go vet ./..." "go test ./..." --- "go build ./..."`
- parallel searches: `par run -q --tail 10 "rg -l TODO src" "fd -e py . scripts"`
- wait for a file: `par watch --every 2s --until done --timeout 5m "cat status.txt"`
