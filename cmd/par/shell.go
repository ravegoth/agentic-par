package main

import (
	"os"
	"os/exec"
	"strings"
)

// splitShell reads an optional per-job shell prefix such as "pwsh: Get-Date".
func splitShell(defShell, c string) (string, string) {
	for _, p := range []string{"pwsh", "powershell", "cmd", "bash", "sh"} {
		if strings.HasPrefix(c, p+": ") {
			return p, strings.TrimSpace(c[len(p)+2:])
		}
	}
	return defShell, c
}

// shellCmd builds the command for one job, with UTF-8 forced for common tools.
func shellCmd(defShell, c string) *exec.Cmd {
	shell, c := splitShell(defShell, c)
	cmd := platformCmd(shell, c)
	env := append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	if os.Getenv("LANG") == "" {
		env = append(env, "LANG=C.UTF-8")
	}
	cmd.Env = append(env, platformEnv(shell)...)
	newProcessGroup(cmd)
	return cmd
}

func pwshArgs(c string) []string {
	return []string{"-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8; $OutputEncoding=[Text.Encoding]::UTF8; " + c}
}
