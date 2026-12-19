package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// runCapture runs one command and returns its trimmed output; the process tree is killed
// if it outlives max (or on Ctrl+C), so a hung command cannot block watch forever.
func runCapture(shell, c string, max time.Duration) string {
	if max < time.Second {
		max = time.Second
	}
	cmd := shellCmd(shell, c)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		return "start error: " + err.Error()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(max):
		killTree(cmd.Process)
		<-done
	case <-baseCtx.Done():
		killTree(cmd.Process)
		<-done
	}
	return strings.TrimSpace(buf.String())
}

// watch reruns a command until its output changes (or matches --until), replacing sleep loops.
func watch(args []string) int {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	every := fs.Duration("every", 5*time.Second, "")
	until := fs.String("until", "", "")
	to := fs.Duration("timeout", 10*time.Minute, "")
	shell := fs.String("shell", "bash", "")
	tail := fs.Int("tail", 15, "")
	fs.Parse(args)
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "par watch: need a command")
		return 2
	}
	c := strings.Join(fs.Args(), " ")
	var re *regexp.Regexp
	if *until != "" {
		re = mustRe("--until", *until)
	}
	t0, first, runs := time.Now(), "", 0
	for {
		runs++
		s := runCapture(*shell, c, *to-time.Since(t0))
		why := ""
		switch {
		case re != nil && re.MatchString(s):
			why = "matched --until"
		case re == nil && runs > 1 && s != first:
			why = "output changed"
		case time.Since(t0) > *to:
			why = "TIMEOUT"
		case baseCtx.Err() != nil:
			why = "interrupted"
		}
		if runs == 1 {
			first = s
		}
		if why != "" {
			lines := strings.Split(s, "\n")
			if len(lines) > *tail {
				lines = lines[len(lines)-*tail:]
			}
			fmt.Printf("par watch: %s after %d runs, %.0fs\n", why, runs, time.Since(t0).Seconds())
			for _, l := range lines {
				fmt.Println("  " + short(strings.TrimRight(l, "\r"), 200))
			}
			if why == "TIMEOUT" || why == "interrupted" {
				return 3
			}
			return 0
		}
		select {
		case <-time.After(*every):
		case <-baseCtx.Done():
		}
	}
}
