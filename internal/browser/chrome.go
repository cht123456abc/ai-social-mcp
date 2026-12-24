package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod/lib/launcher"
)

// Launch guards both live sessions and standalone offline fixtures. Even
// headless Chrome aborts in RegisterApplication under Codex's macOS sandbox.
func Launch(l *launcher.Launcher) (string, error) {
	if runtime.GOOS == "darwin" && os.Getenv("CODEX_SANDBOX") == "seatbelt" {
		return "", social.ErrBrowserSandbox
	}
	return l.Launch()
}

func defaultChrome() string {
	return resolveChrome(runtime.GOOS, os.Getenv, func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}, exec.LookPath)
}

func resolveChrome(goos string, getenv func(string) string, exists func(string) bool, lookPath func(string) (string, error)) string {
	var paths []string
	var bins []string

	switch goos {
	case "darwin":
		paths = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
		if home := strings.TrimSpace(getenv("HOME")); home != "" {
			paths = append(paths,
				filepath.Join(home, "Applications", "Google Chrome.app", "Contents", "MacOS", "Google Chrome"),
				filepath.Join(home, "Applications", "Chromium.app", "Contents", "MacOS", "Chromium"),
			)
		}
		bins = []string{"google-chrome", "chromium"}
	case "windows":
		for _, envKey := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
			if base := strings.TrimSpace(getenv(envKey)); base != "" {
				paths = append(paths,
					filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
					filepath.Join(base, "Chromium", "Application", "chrome.exe"),
				)
			}
		}
		bins = []string{"chrome.exe", "chrome", "chromium.exe"}
	default:
		bins = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"}
		paths = []string{
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/snap/bin/chromium",
		}
	}

	if goos == "linux" {
		for _, bin := range bins {
			if found, err := lookPath(bin); err == nil && found != "" {
				return found
			}
		}
		for _, p := range paths {
			if exists(p) {
				return p
			}
		}
	} else {
		for _, p := range paths {
			if exists(p) {
				return p
			}
		}
		for _, bin := range bins {
			if found, err := lookPath(bin); err == nil && found != "" {
				return found
			}
		}
	}

	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}
