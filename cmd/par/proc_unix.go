//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

func platformCmd(shell, c string) *exec.Cmd {
	switch shell {
	case "pwsh", "powershell":
		return exec.Command("pwsh", pwshArgs(c)...)
	case "sh":
		return exec.Command("sh", "-c", c)
	case "cmd":
		return exec.Command("sh", "-c", "echo 'par: cmd: shell is Windows only' >&2; exit 127")
	default:
		if _, err := exec.LookPath("bash"); err == nil {
			return exec.Command("bash", "-c", c)
		}
		return exec.Command("sh", "-c", c)
	}
}

func platformEnv(shell string) []string { return nil }

// newProcessGroup puts each job in its own process group so killTree reaches its children.
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killTree(p *os.Process) {
	if p != nil {
		syscall.Kill(-p.Pid, syscall.SIGKILL)
	}
}

// killPid stops a bg worker: SIGTERM lets it kill its jobs' process groups, then SIGKILL.
func killPid(pid int) {
	syscall.Kill(pid, syscall.SIGTERM)
	for i := 0; i < 30; i++ {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	syscall.Kill(-pid, syscall.SIGKILL)
}

// detach starts the bg worker in its own session so it outlives the caller.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
