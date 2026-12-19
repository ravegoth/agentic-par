//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
)

func platformCmd(shell, c string) *exec.Cmd {
	switch shell {
	case "pwsh":
		return exec.Command("pwsh", pwshArgs(c)...)
	case "powershell":
		return exec.Command("powershell", pwshArgs(c)...)
	case "cmd":
		return exec.Command("cmd", "/d", "/s", "/c", "chcp 65001>nul & "+c)
	case "sh":
		return exec.Command(gitBin("sh.exe", "sh"), "-c", c)
	default:
		// never plain "bash" when Git for Windows exists: System32\bash.exe is the WSL launcher
		return exec.Command(gitBin("bash.exe", "bash"), "-c", c)
	}
}

// platformEnv puts Git's /usr/bin on PATH: git bash started from a Windows process has no sed/grep/cat.
func platformEnv(shell string) []string {
	r := gitRoot()
	if r == "" || (shell != "bash" && shell != "sh") {
		return nil
	}
	return []string{"PATH=" + filepath.Join(r, "usr", "bin") + ";" + filepath.Join(r, "mingw64", "bin") + ";" + os.Getenv("PATH")}
}

func gitBin(name, fallback string) string {
	if r := gitRoot(); r != "" {
		return filepath.Join(r, "bin", name)
	}
	return fallback
}

// gitRoot finds the Git for Windows install dir ("" if missing). Override with PAR_GIT_ROOT.
var gitRoot = sync.OnceValue(func() string {
	cands := []string{os.Getenv("PAR_GIT_ROOT")}
	if g, err := exec.LookPath("git"); err == nil { // ...\Git\cmd\git.exe or ...\Git\mingw64\bin\git.exe
		d := filepath.Dir(filepath.Dir(g))
		cands = append(cands, d, filepath.Dir(d))
	}
	cands = append(cands, filepath.Join(os.Getenv("ProgramFiles"), "Git"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Git"))
	for _, c := range cands {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, "bin", "bash.exe")); err == nil {
			return c
		}
	}
	return ""
})

func newProcessGroup(cmd *exec.Cmd) {}

// killTree kills a process and all its children.
func killTree(p *os.Process) {
	if p != nil {
		killPid(p.Pid)
	}
}

func killPid(pid int) {
	exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}

// detach starts the bg worker without a console, outside our process group.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
}
