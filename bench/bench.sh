#!/usr/bin/env bash
# Benchmark: par vs one command per tool call. Writes bench/results.json (read by bench/charts.py).
#   bash bench/bench.sh [path/to/par]
# Needs python3 (or python). Token counts use ttok (pip install ttok) when present, else chars/4.
PAR=${1:-par}
case "$PAR" in /*|?:*) ;; */*) PAR="$PWD/$PAR" ;; esac
OUT="$(cd "$(dirname "$0")" && pwd)/results.json"
T=$(mktemp -d); cd "$T" || exit 1
export PAR_HOME="$T/.par"
PY=python3; python3 -c '' 2>/dev/null || PY=python
now_ms() { $PY -c 'import time; print(int(time.time()*1000))'; }
tok() { if command -v ttok >/dev/null; then ttok 2>/dev/null; else echo $(( $(wc -c) / 4 )); fi; }
median3() { printf '%s\n' "$@" | sort -n | sed -n 2p; }

# 1. wall time: N independent jobs that each wait ~1 s (a request, a build step, a test shard)
time_rows=""
for n in 1 2 4 8 16 32; do
  s=$(now_ms); for _ in $(seq "$n"); do sleep 1; done; seq_ms=$(( $(now_ms) - s ))
  runs=()
  for _ in 1 2 3; do
    s=$(now_ms); $PAR map -q "sleep 1 # {}" ::: $(seq "$n") >/dev/null; runs+=( $(( $(now_ms) - s )) )
  done
  par_ms=$(median3 "${runs[@]}")
  echo "jobs=$n sequential=${seq_ms}ms par=${par_ms}ms" >&2
  time_rows+="{\"jobs\":$n,\"sequential_ms\":$seq_ms,\"par_ms\":$par_ms},"
done

# 2. tokens: "check N service logs for problems" (synthetic logs, fixed seed)
$PY - <<'PY'
import random
random.seed(7)
for n in range(1, 33):
    with open(f"svc{n:02d}.log", "w") as f:
        for i in range(400):
            t = f"2026-12-19T10:{i//60:02d}:{i%60:02d}Z"
            r = random.random()
            if r < 0.02 and n % 3 == 0:
                f.write(f"{t} ERROR db: connection refused (host=db{n}.internal port=5432)\n")
            elif r < 0.10:
                f.write("WARN  cache: slow lookup on key=session (812ms)\n")
            else:
                f.write(f"{t} INFO  http: GET /api/items/{random.randint(1,999)} 200 {random.randint(3,90)}ms\n")
PY
tok_rows=""
for n in 1 2 4 8 16 32; do
  files=$(ls svc*.log | head -"$n")
  # baseline A: one call per log, reading its tail
  raw=$(for f in $files; do echo "\$ tail -100 $f"; tail -100 "$f"; done)
  # baseline B: a careful agent, one call per log, filtering each
  flt=$(for f in $files; do echo "\$ tail -100 $f | grep -E 'ERROR|WARN'"; tail -100 "$f" | grep -E 'ERROR|WARN'; done)
  # par: one call, warnings collapsed by --dedupe
  # shellcheck disable=SC2086
  p=$($PAR map --dedupe --grep 'ERROR|WARN' --tail 3 "tail -100 {}" ::: $files)
  a=$(printf '%s' "$raw" | tok); b=$(printf '%s' "$flt" | tok); c=$(printf '%s' "$p" | tok)
  echo "logs=$n tail=$a tail_grep=$b par=$c" >&2
  tok_rows+="{\"logs\":$n,\"calls_baseline\":$n,\"tokens_tail\":$a,\"tokens_tail_grep\":$b,\"tokens_par\":$c},"
  [[ $n == 8 ]] && sample="$p"
done

os=$($PY -c 'import platform; print(platform.system(), platform.release())')
printf '{"os":"%s","time":[%s],"tokens":[%s]}\n' "$os" "${time_rows%,}" "${tok_rows%,}" | $PY -m json.tool > "$OUT"
echo "wrote $OUT" >&2
# sample report for the README terminal image; the logs path is replaced so no local path leaks
SAMPLE="$(dirname "$OUT")/sample.txt"
{ echo "\$ par map --dedupe --grep 'ERROR|WARN' \"tail -100 {}\" ::: svc*.log"
  printf '%s\n' "$sample" | sed -E 's#logs .*$#logs ~/.cache/par/r1219-2124#'; } > "$SAMPLE"
echo "wrote $SAMPLE" >&2
cd / && rm -rf "$T"
