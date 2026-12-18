//go:build windows

package browser

import (
	"os"
	"path/filepath"
	"syscall"
)

const (
	winProcessQueryLimitedInfo = 0x1000
	winStillActive             = 259
)

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(winProcessQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == winStillActive
}

// ProcessAlive reports whether a local OS process with the given PID exists.
func ProcessAlive(pid int) bool { return processAlive(pid) }

// TerminatePID terminates a local Chrome process launched by this tool.
func TerminatePID(pid int) {
	if pid <= 0 {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

func isolatedEnv(dir string) []string {
	tmp := filepath.Join(dir, "tmp")
	_ = os.MkdirAll(tmp, 0700)
	env := []string{
		"USERPROFILE=" + dir,
		"HOME=" + dir,
		"LOCALAPPDATA=" + filepath.Join(dir, "AppData", "Local"),
		"APPDATA=" + filepath.Join(dir, "AppData", "Roaming"),
		"TEMP=" + tmp,
		"TMP=" + tmp,
	}
	for _, key := range []string{"SystemRoot", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATH", "Path"} {
		if v := os.Getenv(key); v != "" {
			env = append(env, key+"="+v)
		}
	}
	return env
}
