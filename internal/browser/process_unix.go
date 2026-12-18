//go:build !windows

package browser

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func isolatedEnv(dir string) []string {
	env := []string{
		"HOME=" + dir,
		"TMPDIR=" + dir,
		"PATH=/usr/bin:/bin",
	}
	if runtime.GOOS == "linux" {
		env = append(env,
			"XDG_CONFIG_HOME="+filepath.Join(dir, ".config"),
			"XDG_CACHE_HOME="+filepath.Join(dir, ".cache"),
		)
		if display := os.Getenv("DISPLAY"); display != "" {
			env = append(env, "DISPLAY="+display)
		}
		if wayland := os.Getenv("WAYLAND_DISPLAY"); wayland != "" {
			env = append(env, "WAYLAND_DISPLAY="+wayland)
		}
		if xdgRuntime := os.Getenv("XDG_RUNTIME_DIR"); xdgRuntime != "" {
			env = append(env, "XDG_RUNTIME_DIR="+xdgRuntime)
		}
	}
	return env
}
