package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// report prints the summary (or JSON) and returns the exit code.
func report(o *opts, mode string, rs []result, el time.Duration) int {
	ok, fail, killed := 0, 0, 0
	for i := range rs {
		r := &rs[i]
		if r.Log != "" {
			r.Lines, r.Out = readLines(r.Log, o.grep)
			if o.grep != nil {
				matched := len(r.Out) // before tail and dedupe; zero is meaningful
				r.Matched = &matched
			}
		}
		keep := o.tail
		if r.Exit != 0 && r.Killed != "race" {
			keep = o.failTail
		}
		if len(r.Out) > keep {
			r.Out = r.Out[len(r.Out)-keep:]
		}
		switch {
		case r.Killed == "race" || r.Killed == "skipped" || r.Killed == "stopped":
			killed++
		case r.Exit == 0:
			ok++
		default:
			fail++
		}
		if j := r.N - 1; j >= 0 && j < len(o.labels) {
			r.Label = o.labels[j]
		}
	}
	var common []string
	if o.dedupe {
		common = dedupe(rs)
	}
	code := 0
	if fail > 0 || (mode == "race" && ok == 0) {
		code = 1
	}
	if o.asJSON {
		b, _ := json.Marshal(map[string]any{"common": common, "mode": mode, "ok": ok, "failed": fail, "killed": killed, "secs": el.Seconds(), "logs": o.runDir, "jobs": rs})
		fmt.Println(string(b))
		return code
	}
	budget := o.budget
	fmt.Printf("par %s: %d ok, %d failed, %d killed/skipped · %.1fs · logs %s\n", mode, ok, fail, killed, el.Seconds(), o.runDir)
	for _, l := range common {
		if budget <= 0 {
			break
		}
		fmt.Println("  " + short(l, 200))
		budget--
	}
	for _, r := range rs {
		isFail := r.Exit != 0 && r.Killed != "race" && r.Killed != "skipped" && r.Killed != "stopped"
		if o.quiet && !isFail {
			continue
		}
		tag := "ok"
		switch {
		case r.Killed == "race" || r.Killed == "skipped" || r.Killed == "stopped":
			tag = r.Killed
		case r.Killed == "timeout":
			tag = "TIMEOUT"
		case isFail:
			tag = fmt.Sprintf("FAIL %d", r.Exit)
		}
		extra := ""
		if r.Tries > 1 {
			extra = fmt.Sprintf(" try%d", r.Tries)
		}
		if r.Cached {
			extra += " cached"
		}
		if r.Dup > 0 && len(r.Out) == 0 {
			extra += " (= common lines above)"
		} else if r.Dup > 0 {
			extra += fmt.Sprintf(" (+%d common)", r.Dup)
		}
		lab, cw := "", 90
		if r.Label != "" {
			lab, cw = " ["+short(r.Label, 60)+"]", 50
		}
		hid := ""
		if r.Matched != nil {
			hid = fmt.Sprintf(" [%d matched / %d lines]", *r.Matched, r.Lines)
		} else if r.Lines > len(r.Out)+r.Dup {
			hid = fmt.Sprintf(" [%d lines]", r.Lines)
		}
		fmt.Printf("#%d%s %s %.1fs%s%s  %s\n", r.N, lab, tag, r.Secs, extra, hid, short(r.Cmd, cw))
		for _, l := range r.Out {
			if budget <= 0 {
				break
			}
			fmt.Println("  " + short(l, 200))
			budget--
		}
	}
	if budget <= 0 {
		fmt.Println("(output budget reached; full logs in the logs dir)")
	}
	return code
}

// dedupe removes lines printed by 2+ jobs from each job and returns them once as "xN: line".
func dedupe(rs []result) []string {
	cnt, order := map[string]int{}, []string{}
	for _, r := range rs {
		seen := map[string]bool{}
		for _, l := range r.Out {
			if !seen[l] {
				seen[l] = true
				if cnt[l] == 0 {
					order = append(order, l)
				}
				cnt[l]++
			}
		}
	}
	var common []string
	for _, l := range order {
		if cnt[l] > 1 {
			common = append(common, fmt.Sprintf("x%d: %s", cnt[l], l))
		}
	}
	for i := range rs {
		var keep []string
		for _, l := range rs[i].Out {
			if cnt[l] < 2 {
				keep = append(keep, l)
			} else {
				rs[i].Dup++
			}
		}
		rs[i].Out = keep
	}
	return common
}

// short collapses whitespace and cuts the middle out of long strings, on character boundaries.
func short(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n/2-2]) + " … " + string(r[len(r)-n/2+2:])
}
