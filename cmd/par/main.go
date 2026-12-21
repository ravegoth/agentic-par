// Command par runs many shell commands at once and prints a short, token-cheap
// report (status, time, last lines per job). Full output of every job stays on
// disk. It is made for AI coding agents: one par call replaces several
// sequential tool calls or a subagent.
//
//	par run  [flags] CMD...              run commands in parallel
//	par map  [flags] TEMPLATE ::: IN...  run TEMPLATE once per input ({} input, {#} index)
//	par race [flags] CMD...              first command to exit 0 wins, the rest are killed
//	par seq  [flags] A B --- C D         groups in order, parallel inside a group
//	par dag  [flags] FILE                'name: cmd' lines, optional 'after: a,b' under a job
//	par watch [flags] CMD                rerun until output changes or matches --until
//	par bg   [flags] MODE ...            detached run; par status|wait|tail|kill ID
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"syscall"
	"time"
)

// version is set at release time with -ldflags "-X main.version=vX.Y.Z".
var version = ""

// baseCtx is cancelled on Ctrl+C / SIGTERM so running jobs get their process trees killed.
var baseCtx context.Context

func main() {
	var stop context.CancelFunc
	baseCtx, stop = signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(dispatch(os.Args[1:]))
}

func dispatch(argv []string) int {
	if len(argv) == 0 {
		usage()
		return 2
	}
	mode, args := argv[0], argv[1:]
	switch mode {
	case "run", "map", "race", "seq", "dag":
		return runMode(mode, args, "")
	case "_job": // internal: detached worker started by bg
		if len(args) < 2 {
			return 2
		}
		return runMode(args[1], args[2:], args[0])
	case "watch":
		return watch(args)
	case "bg":
		return bg(args)
	case "status":
		status(args)
	case "wait":
		return wait(args)
	case "tail":
		tailJob(args)
	case "kill":
		return killJob(args)
	case "clean":
		clean()
	case "version", "-v", "--version":
		fmt.Println("par", getVersion())
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintln(os.Stderr, "par: unknown mode:", mode)
		usage()
		return 2
	}
	return 0
}

func getVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func usage() {
	fmt.Print(`par - parallel command runner for AI agents (short report, full logs on disk)

  par run   [flags] "cmd1" "cmd2" ...      run in parallel
  par map   [flags] "tpl {}" ::: a b c     template per input ({} input, {#} index); or -i FILE / stdin
  par race  [flags] "cmd1" "cmd2" ...      first exit-0 wins, the others are killed
  par seq   [flags] "a" "b" --- "c"        groups in order, parallel inside a group
  par dag   [flags] jobs.txt               "name: cmd" lines + "after: a,b"; dependency waves
  par watch [--every 5s] [--until RE] [--timeout 10m] "cmd"   rerun until output changes / matches
  par bg    [flags] run|map|race|seq|dag ...                  detached; prints a job id
  par status [id] | wait id [--timeout 10m] | tail id [n] | kill id | clean | version

per-job shell prefix: "bash: ", "sh: ", "pwsh: ", "cmd: " (Windows), "powershell: " (Windows)

flags:
  -j N            parallel workers (default 8)
  --timeout D     per-job timeout, kills the whole process tree (e.g. 30s, 2m)
  --retry N       retry failed jobs with backoff 1s, 2s, 4s...
  --rate N        max job starts per minute (be polite to web APIs)
  --stop-on-fail  stop everything after the first failure
  --grep RE       keep matching lines and report their count before tail and dedupe
  --tail N        output lines shown per ok job (default 3)
  --fail-tail N   output lines shown per failed job (default 15)
  -q              show only failed jobs
  --budget N      max output lines in the whole report (default 60)
  --dedupe        lines printed by 2+ jobs are shown once at the top as "xN: line"
  --cache D       reuse the result of an identical command+cwd run within D
  --json          machine-readable report
  --shell NAME    default shell: bash, sh, pwsh, cmd, powershell (default bash)
  -i FILE         map: read inputs from FILE, one per line

exit code: 0 all ok, 1 something failed, 2 usage error, 3 watch/wait timeout
`)
}

type opts struct {
	j        int
	timeout  time.Duration
	retry    int
	rate     float64 // starts per minute, 0 = no limit
	grep     *regexp.Regexp
	tail     int
	failTail int
	quiet    bool
	asJSON   bool
	budget   int
	dedupe   bool
	shell    string
	stopFail bool
	inFile   string
	cache    time.Duration
	labels   []string // map: input value per job
	runDir   string
}

func parseFlags(fs *flag.FlagSet, args []string, o *opts) []string {
	fs.IntVar(&o.j, "j", 8, "")
	fs.DurationVar(&o.timeout, "timeout", 0, "")
	fs.IntVar(&o.retry, "retry", 0, "")
	fs.Float64Var(&o.rate, "rate", 0, "")
	g := fs.String("grep", "", "")
	fs.IntVar(&o.tail, "tail", 3, "")
	fs.IntVar(&o.failTail, "fail-tail", 15, "")
	fs.BoolVar(&o.quiet, "q", false, "")
	fs.BoolVar(&o.asJSON, "json", false, "")
	fs.IntVar(&o.budget, "budget", 60, "")
	fs.BoolVar(&o.dedupe, "dedupe", false, "")
	fs.StringVar(&o.shell, "shell", "bash", "")
	fs.BoolVar(&o.stopFail, "stop-on-fail", false, "")
	fs.StringVar(&o.inFile, "i", "", "")
	fs.DurationVar(&o.cache, "cache", 0, "")
	fs.Usage = usage
	fs.Parse(args)
	if *g != "" {
		o.grep = mustRe("--grep", *g)
	}
	if o.j < 1 {
		o.j = 1
	}
	return fs.Args()
}

// mustRe compiles a user regex or exits with a usage error (no panic dump).
func mustRe(flagName, s string) *regexp.Regexp {
	re, err := regexp.Compile(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "par: bad %s regex: %v\n", flagName, err)
		os.Exit(2)
	}
	return re
}
