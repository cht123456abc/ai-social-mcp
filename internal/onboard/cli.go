// Package onboard provides the single-binary ultra-fast platform onboarding CLI:
//   - capture: instant login window + warm-session single-pass DOM/ShadowDOM probe + draft spec synthesis
//   - verify:  hot-load validation + offline contract test + warm-Chrome live read-only smoke test
//   - promote: atomic promotion from local hot site into built-in sites/ + auto-docs + -race + build + git release
//   - sitegen: deterministic README / docs/<platform>.md / version sync
package onboard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Run dispatches `ai-social-mcp onboard <subcommand> ...`.
func Run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("missing onboard subcommand")
	}
	switch args[0] {
	case "capture":
		return runCapture(args[1:])
	case "verify":
		return runVerify(args[1:])
	case "promote":
		return runPromote(args[1:])
	case "sitegen":
		return runSiteGen(args[1:])
	case "_reap":
		return runReap(args[1:])
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown onboard subcommand %q", args[0])
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage:
  ai-social-mcp onboard capture  -platform <slug> -home <url> [-login-url <url>] [-list <url>] [-list-selector <css>] [-api <urls>] [-cookie <name>] [-headed] [-keep-warm 90s]
  ai-social-mcp onboard verify   -platform <slug> [-spec <path>] [-bin ./bin/ai-social-mcp] [-builtin] [-extra <slug>]
  ai-social-mcp onboard promote  -platform <slug> [-repo .] [-version auto] [-release]
  ai-social-mcp onboard sitegen  [-repo .] [-version <ver>]`)
}

// ResolveDataDir resolves the runtime data directory consistently with internal/app.
func ResolveDataDir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("AI_SOCIAL_DATA_DIR")); custom != "" {
		if custom == "~" || strings.HasPrefix(custom, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			if custom == "~" {
				return filepath.Clean(home), nil
			}
			return filepath.Join(home, custom[2:]), nil
		}
		return filepath.Abs(custom)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(filepath.Clean(exe))
		parent := filepath.Dir(exeDir)
		if filepath.Base(exeDir) == "bin" && (fileExists(filepath.Join(parent, "go.mod")) || fileExists(filepath.Join(parent, ".local"))) {
			return filepath.Join(parent, ".local", "data"), nil
		}
	}
	if wd, err := os.Getwd(); err == nil && (fileExists(filepath.Join(wd, "go.mod")) || fileExists(filepath.Join(wd, ".local"))) {
		return filepath.Join(wd, ".local", "data"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ai-social-mcp"), nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
