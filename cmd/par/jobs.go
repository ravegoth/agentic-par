package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// stateDir holds run logs, background jobs and the cache:
// %LOCALAPPDATA%\par on Windows, ~/.cache/par on Linux, ~/Library/Caches/par on macOS.
func stateDir() string {
	if d := os.Getenv("PAR_HOME"); d != "" {
		return d
	}
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "par")
}

func newRunDir(id string) string {
	if id == "" {
		id = "r" + time.Now().Format("0102-150405") + fmt.Sprintf("-%d", os.Getpid()%1000)
	}
	d := filepath.Join(stateDir(), id)
	os.MkdirAll(d, 0o755)
	return d
}

func bg(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "par bg: need a mode (run|map|race|seq|dag)")
		return 2
	}
	base := "j" + time.Now().Format("0102-150405")
	id, d := base, ""
	os.MkdirAll(stateDir(), 0o755)
	for k := 2; ; k++ { // Mkdir fails if the dir exists, so two bg calls in one second get different ids
		d = filepath.Join(stateDir(), id)
		if os.Mkdir(d, 0o755) == nil {
			break
		}
		id = fmt.Sprintf("%s-%d", base, k)
	}
	self, _ := os.Executable()
	out, err := os.Create(filepath.Join(d, "report.txt"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "par bg:", err)
		return 1
	}
	defer out.Close()
	cmd := exec.Command(self, append([]string{"_job", id}, args...)...)
	cmd.Stdout, cmd.Stderr = out, out
	detach(cmd)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "par bg:", err)
		return 1
	}
	os.WriteFile(filepath.Join(d, "pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	os.WriteFile(filepath.Join(d, "args"), []byte(strings.Join(args, " ")), 0o644)
	cmd.Process.Release()
	fmt.Printf("%s started (pid %d). par wait %s | par status %s | par tail %s\n", id, cmd.Process.Pid, id, id, id)
	return 0
}

func jobState(d string) string {
	if _, err := os.Stat(filepath.Join(d, "killed")); err == nil {
		return "killed"
	}
	if b, err := os.ReadFile(filepath.Join(d, "done")); err == nil {
		if string(b) == "0" {
			return "done ok"
		}
		return "done FAILED"
	}
	if _, err := os.Stat(filepath.Join(d, "pid")); err == nil {
		return "running"
	}
	return "-"
}

func status(args []string) {
	ents, _ := os.ReadDir(stateDir())
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), "j") || (len(args) > 0 && e.Name() != args[0]) {
			continue
		}
		d := filepath.Join(stateDir(), e.Name())
		a, _ := os.ReadFile(filepath.Join(d, "args"))
		logs, _ := filepath.Glob(filepath.Join(d, "*.log"))
		fmt.Printf("%s  %-11s  %d logs  %s\n", e.Name(), jobState(d), len(logs), short(string(a), 80))
		if len(args) > 0 {
			if b, err := os.ReadFile(filepath.Join(d, "report.txt")); err == nil && len(b) > 0 {
				fmt.Print(string(b))
			}
		}
	}
}

func wait(args []string) int {
	fs := flag.NewFlagSet("wait", flag.ExitOnError)
	to := fs.Duration("timeout", 10*time.Minute, "")
	fs.Parse(args)
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "par wait: need a job id")
		return 2
	}
	id := fs.Arg(0)
	d := filepath.Join(stateDir(), id)
	if _, err := os.Stat(d); err != nil {
		fmt.Fprintln(os.Stderr, "par wait: no such job", id)
		return 2
	}
	end := time.Now().Add(*to)
	for time.Now().Before(end) {
		if st := jobState(d); strings.HasPrefix(st, "done") || st == "killed" {
			b, _ := os.ReadFile(filepath.Join(d, "report.txt"))
			fmt.Print(string(b))
			if st == "done ok" {
				return 0
			}
			return 1
		}
		time.Sleep(500 * time.Millisecond)
	}
	fmt.Printf("%s still running after %s (par status %s)\n", id, *to, id)
	return 3
}

func tailJob(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "par tail: need a job id")
		return
	}
	n := 5
	if len(args) > 1 {
		n, _ = strconv.Atoi(args[1])
	}
	logs, _ := filepath.Glob(filepath.Join(stateDir(), args[0], "*.log"))
	for _, l := range logs {
		_, lines := readLines(l, nil)
		if len(lines) > n {
			lines = lines[len(lines)-n:]
		}
		fmt.Printf("== %s\n", filepath.Base(l))
		for _, x := range lines {
			fmt.Println("  " + short(x, 200))
		}
	}
}

func killJob(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "par kill: need a job id")
		return 2
	}
	d := filepath.Join(stateDir(), args[0])
	b, err := os.ReadFile(filepath.Join(d, "pid"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "par kill: no such job", args[0])
		return 1
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	killPid(pid)
	os.WriteFile(filepath.Join(d, "killed"), nil, 0o644)
	fmt.Println(args[0], "killed")
	return 0
}

func clean() { fmt.Printf("removed %d old run dirs from %s\n", cleanOld(time.Hour), stateDir()) }

// cleanOld removes finished run dirs older than age (the cache dir is kept).
func cleanOld(age time.Duration) int {
	ents, _ := os.ReadDir(stateDir())
	n := 0
	for _, e := range ents {
		if e.Name() == "cache" || !e.IsDir() {
			continue
		}
		d := filepath.Join(stateDir(), e.Name())
		if jobState(d) == "running" {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > age {
			os.RemoveAll(d)
			n++
		}
	}
	return n
}
