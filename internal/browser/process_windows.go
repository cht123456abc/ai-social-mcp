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
