package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type result struct {
	N       int      `json:"n"`
	Cmd     string   `json:"cmd"`
	Exit    int      `json:"exit"`
	Secs    float64  `json:"secs"`
	Tries   int      `json:"tries"`
	Killed  string   `json:"killed,omitempty"` // timeout | race | stopped | skipped
	Lines   int      `json:"lines"`
	Matched *int     `json:"matched,omitempty"`
	Out     []string `json:"out,omitempty"`
	Log     string   `json:"log"`
	Cached  bool     `json:"cached,omitempty"`
	Label   string   `json:"input,omitempty"`
	Dup     int      `json:"dup_lines,omitempty"`
	started time.Time
}

func runMode(mode string, args []string, jobID string) int {
	o := &opts{}
	fs := flag.NewFlagSet(mode, flag.ExitOnError)
	rest := parseFlags(fs, args, o)
	cleanOld(7 * 24 * time.Hour)
	o.runDir = newRunDir(jobID)
	var groups [][]string
	switch mode {
	case "map":
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "par map: need a template")
			return 2
		}
		tpl, inputs := rest[0], []string{}
		for i, a := range rest[1:] {
			if a == ":::" {
				inputs = append(inputs, rest[i+2:]...)
				break
			}
		}
		if o.inFile != "" {
			lines, err := fileLines(o.inFile)
			if err != nil {
				fmt.Fprintln(os.Stderr, "par map:", err)
				return 2
			}
			inputs = append(inputs, lines...)
		}
		if len(inputs) == 0 {
			if st, _ := os.Stdin.Stat(); st != nil && st.Mode()&os.ModeCharDevice == 0 {
				inputs = append(inputs, readerLines(os.Stdin)...)
			}
		}
		groups = [][]string{expandMap(tpl, inputs)}
		o.labels = inputs
	case "seq":
		cur := []string{}
		for _, a := range rest {
			if a == "---" {
				groups = append(groups, cur)
				cur = []string{}
				continue
			}
			cur = append(cur, a)
		}
		groups = append(groups, cur)
	case "dag":
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "par dag: need a jobs file")
			return 2
		}
		return finish(o, jobID, runDag(o, rest[0]))
	default:
		groups = [][]string{rest}
	}
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	if total == 0 {
		fmt.Fprintln(os.Stderr, "par "+mode+": no commands")
		return 2
	}
	t0 := time.Now()
	var all []result
	n := 1
	for gi, g := range groups {
		rs := execute(o, g, n, mode == "race")
		all = append(all, rs...)
		n += len(g)
		if mode == "seq" && failed(rs) > 0 && gi < len(groups)-1 {
			for _, rg := range groups[gi+1:] {
				for _, c := range rg {
					all = append(all, result{N: n, Cmd: c, Exit: -1, Killed: "skipped"})
					n++
				}
			}
			break
		}
	}
	return finish(o, jobID, report(o, mode, all, time.Since(t0)))
}

// expandMap builds one command per input: {} is the input, {#} its 1-based index.
// Without {} the input is appended, like xargs.
func expandMap(tpl string, inputs []string) []string {
	cmds := make([]string, 0, len(inputs))
	for i, in := range inputs {
		c := strings.ReplaceAll(tpl, "{#}", strconv.Itoa(i+1))
		if strings.Contains(c, "{}") {
			c = strings.ReplaceAll(c, "{}", in)
		} else {
			c += " " + in
		}
		cmds = append(cmds, c)
	}
	return cmds
}

// finish marks a background job as done so status/wait can see it.
func finish(o *opts, jobID string, code int) int {
	if jobID != "" {
		os.WriteFile(filepath.Join(o.runDir, "done"), []byte(strconv.Itoa(code)), 0o644)
	}
	return code
}

func failed(rs []result) int {
	f := 0
	for _, r := range rs {
		if r.Exit != 0 && r.Killed != "race" {
			f++
		}
	}
	return f
}

// execute runs commands with a worker pool. race: the first exit-0 cancels the rest.
func execute(o *opts, cmds []string, startN int, race bool) []result {
	res := make([]result, len(cmds))
	root, stop := context.WithCancel(baseCtx)
	defer stop()
	stopAll, stopAllFn := context.WithCancel(context.Background())
	defer stopAllFn()
	sem := make(chan struct{}, o.j)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var gap time.Duration
	if o.rate > 0 {
		gap = time.Duration(float64(time.Minute) / o.rate)
	}
	next := time.Now()
	skip := func(i int, c string) { res[i] = result{N: startN + i, Cmd: c, Exit: -1, Killed: "skipped"} }
	for i, c := range cmds {
		if root.Err() != nil {
			skip(i, c)
			continue
		}
		sem <- struct{}{}
		if root.Err() != nil { // stopped (race won / stop-on-fail / Ctrl+C) while waiting for a slot
			<-sem
			skip(i, c)
			continue
		}
		if gap > 0 {
			mu.Lock()
			if d := time.Until(next); d > 0 {
				time.Sleep(d)
			}
			next = time.Now().Add(gap)
			mu.Unlock()
		}
		wg.Add(1)
		go func(i int, c string) {
			defer wg.Done()
			defer func() { <-sem }()
			r := runOne(root, o, startN+i, c, stopAll)
			res[i] = r
			if race && r.Exit == 0 && r.Killed == "" {
				stop()
			}
			if o.stopFail && r.Exit != 0 && r.Killed == "" {
				stopAllFn()
				stop()
			}
		}(i, c)
	}
	wg.Wait()
	return res
}

// runOne runs one command with retries and timeout, writing all output to its log file.
func runOne(parent context.Context, o *opts, n int, c string, stopAll context.Context) result {
	r := result{N: n, Cmd: c, Log: filepath.Join(o.runDir, fmt.Sprintf("%d.log", n)), started: time.Now()}
	ck := ""
	if o.cache > 0 {
		wd, _ := os.Getwd()
		ck = cacheKey(o.shell + "\x00" + wd + "\x00" + c)
		if cachedResult(ck, o.cache, &r) {
			return r
		}
	}
	defer func() {
		if ck != "" && r.Killed == "" {
			storeCache(ck, r)
		}
	}()
	lf, err := os.Create(r.Log)
	if err != nil {
		r.Exit = 127
		return r
	}
	defer lf.Close()
	for try := 0; try <= o.retry; try++ {
		r.Tries = try + 1
		if try > 0 {
			fmt.Fprintf(lf, "\n--- retry %d ---\n", try)
			select {
			case <-time.After(time.Duration(1<<uint(try-1)) * time.Second):
			case <-parent.Done():
			}
		}
		var ctx context.Context
		var cancel context.CancelFunc
		if o.timeout > 0 {
			ctx, cancel = context.WithTimeout(parent, o.timeout)
		} else {
			ctx, cancel = context.WithCancel(parent)
		}
		cmd := shellCmd(o.shell, c) // not CommandContext: that kills only the shell, we kill the tree
		cmd.Stdin = nil
		cmd.Stdout, cmd.Stderr = lf, lf
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(lf, "start error:", err)
			r.Exit = 127
			cancel()
			continue
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err = <-done:
		case <-ctx.Done():
			killTree(cmd.Process)
			err = <-done
			switch {
			case errors.Is(ctx.Err(), context.DeadlineExceeded):
				r.Killed = "timeout"
			case stopAll.Err() != nil || baseCtx.Err() != nil:
				r.Killed = "stopped"
			default:
				r.Killed = "race"
			}
		}
		cancel()
		r.Exit = 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				r.Exit = ee.ExitCode()
			} else {
				r.Exit = 1
			}
		}
		if r.Exit == 0 || r.Killed == "race" || r.Killed == "stopped" || parent.Err() != nil {
			break
		}
	}
	r.Secs = time.Since(r.started).Seconds()
	return r
}

func cacheKey(s string) string { h := sha1.Sum([]byte(s)); return hex.EncodeToString(h[:10]) }

func cachedResult(key string, maxAge time.Duration, r *result) bool {
	cp := filepath.Join(stateDir(), "cache", key)
	fi, err := os.Stat(cp + ".log")
	if err != nil || time.Since(fi.ModTime()) >= maxAge {
		return false
	}
	b, err := os.ReadFile(cp + ".exit")
	if err != nil {
		return false
	}
	data, _ := os.ReadFile(cp + ".log")
	os.WriteFile(r.Log, data, 0o644)
	r.Exit, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	r.Cached, r.Tries = true, 1
	return true
}

func storeCache(key string, r result) {
	cp := filepath.Join(stateDir(), "cache", key)
	os.MkdirAll(filepath.Dir(cp), 0o755)
	data, _ := os.ReadFile(r.Log)
	os.WriteFile(cp+".log", data, 0o644)
	os.WriteFile(cp+".exit", []byte(strconv.Itoa(r.Exit)), 0o644)
}

// readLines returns the number of non-empty lines in a log and the ones matching grep.
func readLines(path string, grep *regexp.Regexp) (all int, lines []string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		t := strings.TrimRight(sc.Text(), "\r ")
		if t == "" {
			continue
		}
		all++
		if grep == nil || grep.MatchString(t) {
			lines = append(lines, t)
		}
	}
	return
}

func fileLines(p string) ([]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readerLines(f), nil
}

func readerLines(r io.Reader) (out []string) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if t := strings.TrimSpace(sc.Text()); t != "" {
			out = append(out, t)
		}
	}
	return
}
