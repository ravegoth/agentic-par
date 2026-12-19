package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type dagJob struct {
	name, cmd string
	after     []string
}

// parseDag reads "name: cmd" lines; an "after: a,b" line adds dependencies to the job above it.
func parseDag(file string) ([]*dagJob, error) {
	lines, err := fileLines(file)
	if err != nil {
		return nil, err
	}
	var jobs []*dagJob
	idx := map[string]*dagJob{}
	for _, l := range lines {
		if strings.HasPrefix(l, "#") {
			continue
		}
		if strings.HasPrefix(l, "after:") && len(jobs) > 0 {
			for _, a := range strings.Split(l[len("after:"):], ",") {
				if a = strings.TrimSpace(a); a != "" {
					jobs[len(jobs)-1].after = append(jobs[len(jobs)-1].after, a)
				}
			}
			continue
		}
		k := strings.Index(l, ": ")
		if k < 0 {
			continue
		}
		j := &dagJob{name: strings.TrimSpace(l[:k]), cmd: strings.TrimSpace(l[k+2:])}
		if idx[j.name] != nil {
			return nil, fmt.Errorf("job %q defined twice", j.name)
		}
		jobs = append(jobs, j)
		idx[j.name] = j
	}
	for _, j := range jobs {
		for _, a := range j.after {
			if idx[a] == nil {
				return nil, fmt.Errorf("%s waits for unknown job %q", j.name, a)
			}
		}
	}
	return jobs, nil
}

// runDag runs jobs in waves: every job whose dependencies all succeeded runs in the next wave.
// A job whose dependency failed is skipped.
func runDag(o *opts, file string) int {
	jobs, err := parseDag(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "par dag:", err)
		return 2
	}
	t0 := time.Now()
	done := map[string]int{} // name -> exit code (-1 = skipped)
	var all []result
	n := 1
	for len(done) < len(jobs) {
		var wave []*dagJob
		skipped := false
		for _, j := range jobs {
			if _, ok := done[j.name]; ok {
				continue
			}
			ready, blocked := true, false
			for _, a := range j.after {
				e, ok := done[a]
				if !ok {
					ready = false
				} else if e != 0 {
					blocked = true
				}
			}
			if blocked {
				done[j.name] = -1
				all = append(all, result{N: n, Cmd: j.name + ": " + j.cmd, Exit: -1, Killed: "skipped"})
				n++
				skipped = true
			} else if ready {
				wave = append(wave, j)
			}
		}
		if len(wave) == 0 {
			if skipped { // skipping may unblock nothing new but lets dependents be skipped next pass
				continue
			}
			fmt.Fprintln(os.Stderr, "par dag: cycle in dependencies")
			return 2
		}
		cmds := make([]string, len(wave))
		for i, j := range wave {
			cmds[i] = j.cmd
		}
		rs := execute(o, cmds, n, false)
		for i, r := range rs {
			r.Cmd = wave[i].name + ": " + r.Cmd
			done[wave[i].name] = r.Exit
			all = append(all, r)
		}
		n += len(wave)
	}
	return report(o, "dag", all, time.Since(t0))
}
