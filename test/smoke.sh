#!/usr/bin/env bash
# End-to-end tests for par. Works on Windows (Git Bash), Linux and macOS.
#   bash test/smoke.sh [path/to/par]
# Prints one line per check and exits 1 if any check fails.
PAR=${1:-par}
case "$PAR" in /*|?:*) ;; */*) PAR="$PWD/$PAR" ;; esac
T=$(mktemp -d); cd "$T" || exit 1
export PAR_HOME="$T/.par"   # keep test runs out of the real state dir
WIN=0; [[ "$OSTYPE" == msys* || "$OSTYPE" == cygwin* ]] && WIN=1
PY=python3; command -v python3 >/dev/null 2>&1 && python3 -c '' 2>/dev/null || PY=python
HAS_PWSH=0; command -v pwsh >/dev/null 2>&1 && HAS_PWSH=1
pass=0; fail=0; skip=0
ok() { if eval "$2"; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1"; fail=$((fail+1)); fi; }
skip() { echo "SKIP $1"; skip=$((skip+1)); }
now_ms() { $PY -c 'import time; print(int(time.time()*1000))'; }
for i in 1 2 3; do printf 'a\nerror x\nend %s\n' $i > f$i.log; done

o=$($PAR version); ok "version prints" '[[ $o == par* ]]'
o=$($PAR run "echo hi" "sh: echo sh" "exit 3"); e=$?
ok "run: 2 ok 1 failed, exit 1" '[[ $e == 1 && $o == *"2 ok, 1 failed"* ]]'
if (( WIN )); then o=$($PAR run "cmd: echo from-cmd"); ok "run: cmd: prefix" '[[ $o == *from-cmd* ]]'; else skip "cmd: prefix (Windows only)"; fi
if (( HAS_PWSH )); then o=$($PAR run "pwsh: 'from-'+'pwsh'"); ok "run: pwsh: prefix" '[[ $o == *from-pwsh* ]]'; else skip "pwsh: prefix (no pwsh)"; fi
s=$(now_ms); $PAR run -q "sleep 2" "sleep 2" "sleep 2" "sleep 2" >/dev/null; ms=$(( $(now_ms) - s ))
ok "run: 4x sleep 2 in parallel < 3.5s ($ms ms)" '(( ms < 3500 ))'
o=$($PAR map "grep -c error {}" ::: f1.log f2.log f3.log)
ok "map: labels + 3 ok" '[[ $o == *"[f2.log] ok"* && $o == *"3 ok"* ]]'
o=$(printf 'f1.log\nf2.log\n' | $PAR map "wc -l < {}")
ok "map: stdin inputs" '[[ $o == *"2 ok"* ]]'
printf 'f3.log\n' > in.txt; o=$($PAR map -i in.txt "head -1 {}")
ok "map: -i file" '[[ $o == *"[f3.log] ok"* ]]'
o=$($PAR race "sleep 5; echo slow" "sleep 1; echo fast"); e=$?
ok "race: fast wins, slow killed" '[[ $e == 0 && $o == *fast* && $o == *"#1 race"* ]]'
if (( WIN )); then
  $PAR race "cmd: ping -n 30 127.0.0.1 >nul" "sleep 1; echo w" >/dev/null; sleep 1
  ok "race: loser process tree killed" '! tasklist //FI "IMAGENAME eq PING.EXE" | grep -qi ping'
else
  $PAR race "sleep 37 & wait" "sleep 1; echo w" >/dev/null; sleep 1
  ok "race: loser process tree killed" '! pgrep -f "sleep 37" >/dev/null'
fi
o=$($PAR seq "echo a" "false" --- "echo never"); e=$?
ok "seq: failure skips later groups" '[[ $e == 1 && $o == *"skipped"* && $o != *"  never"* ]]'
o=$($PAR seq --json --grep x "false" --- "echo x"); e=$?
ok "seq: grep reports zero matches for skipped jobs" '[[ $e == 1 ]] && $PY -c "import json,sys; a,b=json.loads(sys.argv[1])[\"jobs\"]; assert b[\"killed\"]==\"skipped\" and a[\"matched\"]==b[\"matched\"]==0" "$o"'
o=$($PAR run --timeout 2s "sleep 30"); e=$?
ok "timeout: kills + exit 1" '[[ $e == 1 && $o == *TIMEOUT* ]]'
o=$($PAR run "echo ăîșț 🖤")
ok "utf8: bash output" '[[ $(LC_ALL=C grep -cF "ăîșț 🖤" <<<"$o") -ge 2 ]]'
if (( HAS_PWSH )); then o=$($PAR run "pwsh: 'ăîșț 🖤'"); ok "utf8: pwsh output" '[[ $(LC_ALL=C grep -cF "ăîșț 🖤" <<<"$o") -ge 2 ]]'; else skip "utf8: pwsh"; fi
o=$($PAR run "$PY -c \"print('ș'*150+'END')\"")
ok "utf8: long line cut on a character boundary" 'iconv -f utf-8 -t utf-8 <<<"$o" >/dev/null 2>&1'
o=$($PAR run --json "echo j")
ok "json: parses, no matched without grep" '$PY -c "import json,sys; d=json.loads(sys.argv[1]); assert d[\"ok\"]==1 and \"matched\" not in d[\"jobs\"][0]" "$o"'
printf 'a: echo A\nb: echo B\nc: echo C\nafter: a,b\nd: false\ne: echo E\nafter: d\nf: echo F\nafter: e\n' > jobs.txt
o=$($PAR dag jobs.txt); e=$?
ok "dag: deps run, failed dep skips the chain" '[[ $e == 1 && $o == *"3 ok, 1 failed, 2 killed/skipped"* ]]'
printf 'a: echo A\nafter: b\nb: echo B\nafter: a\n' > cyc.txt
$PAR dag cyc.txt >/dev/null 2>&1; e=$?
ok "dag: cycle is a usage error" '[[ $e == 2 ]]'
rm -f st.txt; (sleep 2; echo done > st.txt) &
o=$($PAR watch --every 1s --until done --timeout 20s "cat st.txt 2>/dev/null || echo waiting"); e=$?
ok "watch: --until matches" '[[ $e == 0 && $o == *"matched"* ]]'
$PAR watch --every 1s --until NOPE --timeout 2s "echo x" >/dev/null; e=$?
ok "watch: timeout exit 3" '[[ $e == 3 ]]'
s=$(now_ms); $PAR watch --every 1s --until NOPE --timeout 2s "sleep 30" >/dev/null; e=$?; ms=$(( $(now_ms) - s ))
ok "watch: hung command killed at timeout ($ms ms)" '[[ $e == 3 ]] && (( ms < 6000 ))'
a=$($PAR run --cache 1m "echo c-\$RANDOM-$$"); b=$($PAR run --cache 1m "echo c-\$RANDOM-$$")
ok "cache: second run reused" '[[ $b == *cached* && $(tail -1 <<<"$a") == $(tail -1 <<<"$b") ]]'
rm -f cnt; $PAR run --retry 2 "echo t >> cnt; [ \$(wc -l < cnt) -ge 2 ]" >/dev/null; e=$?
ok "retry: succeeds on try 2" '[[ $e == 0 ]]'
s=$(now_ms); $PAR run -q --rate 120 "true" "true" "true" >/dev/null; ms=$(( $(now_ms) - s ))
ok "rate: 3 starts at 120/min take >= 1s ($ms ms)" '(( ms >= 950 ))'
o=$($PAR run -j 1 --stop-on-fail "false" "echo x" "echo y")
ok "stop-on-fail: later jobs not started" '[[ $o != *"  x"* && $o == *"2 killed/skipped"* ]]'
o=$($PAR run --grep '5$' --tail 50 --budget 3 "seq 1 100")
ok "grep + budget cap" '[[ $o == *"budget reached"* && $o != *"  35"* ]]'
o=$($PAR run --grep '5$' --tail 3 --dedupe "seq 1 100" "seq 1 100")
ok "grep: count before tail and dedupe" '[[ $o == *"[10 matched / 100 lines]"* && $o == *"x2: 75"* && $o != *"x2: 65"* ]]'
o=$($PAR run --json --grep '5$' --tail 1 "seq 1 100" "echo none")
ok "grep: JSON counts include zero" '$PY -c "import json,sys; a,b=json.loads(sys.argv[1])[\"jobs\"]; assert a[\"matched\"]==10 and a[\"out\"]==[\"95\"] and b[\"matched\"]==0" "$o"'
o=$($PAR run -q "true" "false")
ok "-q shows only failures" '[[ $o == *"FAIL 1"* && $o != *"#1 ok"* ]]'
o=$($PAR map --dedupe "echo same; echo {}" ::: u v w)
ok "dedupe: shared line shown once" '[[ $o == *"x3: same"* ]]'
o=$($PAR run --grep '([' "echo x" 2>&1); e=$?
ok "bad regex: exit 2, no panic" '[[ $e == 2 && $o != *panic* ]]'
$PAR nosuchmode >/dev/null 2>&1; e=$?
ok "unknown mode: exit 2" '[[ $e == 2 ]]'
a=$($PAR bg run "sleep 2; echo ONE"); b=$($PAR bg run "echo TWO")
ida=${a%% *}; idb=${b%% *}
ok "bg: unique ids in the same second" '[[ $ida != "$idb" ]]'
o=$($PAR wait "$ida" --timeout 30s); e=$?
ok "bg: wait returns the report" '[[ $e == 0 && $o == *ONE* ]]'
o=$($PAR tail "$idb" 1)
ok "bg: tail" '[[ $o == *TWO* ]]'
c=$($PAR bg run "sleep 60"); idc=${c%% *}; sleep 1; $PAR kill "$idc" >/dev/null
ok "bg: kill" '[[ $($PAR status $idc) == *killed* ]]'
o=$($PAR map -q -j 8 "sleep 0.2; echo {}" ::: $(seq 60)); e=$?
ok "stress: 60 jobs" '[[ $e == 0 && $o == *"60 ok"* ]]'

echo "---- $pass passed, $fail failed, $skip skipped"
cd / && rm -rf "$T"
(( fail == 0 ))
