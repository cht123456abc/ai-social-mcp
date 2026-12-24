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
	// Keep TMPDIR short (e.g. /tmp) instead of pointing at the deep profile
	// directory: on Linux, Chromium creates $TMPDIR/.org.chromium.Chromium.XXXXXX/SingletonSocket,
	// which exceeds Unix sockaddr_un.sun_path (108 bytes) when TMPDIR is too long.
	tmp := os.TempDir()
	if len(tmp) > 40 {
		tmp = "/tmp"
	}
	env := []string{
		"HOME=" + dir,
		"TMPDIR=" + tmp,
		"PATH=/usr/bin:/bin",
	}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy"} {
		if val := os.Getenv(key); val != "" {
			env = append(env, key+"="+val)
		}
	}
	if runtime.GOOS == "linux" {
		// Chromium converts native file names using the process locale, even with --lang.
		env = append(env,
			"LANG=C.UTF-8",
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
