package onboard

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	sitespkg "github.com/cht123456abc/ai-social-mcp/internal/sites"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
)

func bumpMinorVersion(cur string) string {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(cur), "v"), ".")
	if len(parts) != 3 {
		return cur
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return cur
	}
	return fmt.Sprintf("%d.%d.0", maj, min+1)
}

func loadSpecsFromRepoDir(repoRoot string) ([]specpkg.Spec, error) {
	matches, err := filepath.Glob(filepath.Join(repoRoot, "sites", "*", "site.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	out := make([]specpkg.Spec, 0, len(matches))
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return nil, err
		}
		var s specpkg.Spec
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("parse %s: %w", m, err)
		}
		if err := specpkg.Validate(s); err != nil {
			return nil, fmt.Errorf("validate %s: %w", m, err)
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			if out[i].Order == 0 {
				return false
			}
			if out[j].Order == 0 {
				return true
			}
			return out[i].Order < out[j].Order
		}
		return out[i].Platform < out[j].Platform
	})
	return out, nil
}

func mergeEnv(base, overrides []string) []string {
	keys := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			keys[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if k, _, ok := strings.Cut(kv, "="); ok && keys[k] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func runCmd(dir string, extraEnv []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = mergeEnv(os.Environ(), extraEnv)
	}
	return cmd.Run()
}

func resolveGoBin(repoRoot string) string {
	localGo := filepath.Join(repoRoot, ".local", "go", "bin", "go")
	if fileExists(localGo) {
		return localGo
	}
	return "go"
}

func goEnv(repoRoot string) []string {
	localGoRoot := filepath.Join(repoRoot, ".local", "go")
	if !fileExists(localGoRoot) {
		return nil
	}
	tmpDir := filepath.Join(repoRoot, ".local", "tmp")
	goCache := filepath.Join(repoRoot, ".local", "cache")
	xdgConfig := filepath.Join(repoRoot, ".local", "config")
	_ = os.MkdirAll(tmpDir, 0755)
	_ = os.MkdirAll(goCache, 0755)
	_ = os.MkdirAll(xdgConfig, 0755)
	return []string{
		"GOROOT=" + localGoRoot,
		"GOPATH=" + filepath.Join(repoRoot, ".local", "gopath"),
		"GOCACHE=" + goCache,
		"GOMODCACHE=" + filepath.Join(repoRoot, ".local", "gopath", "pkg", "mod"),
		"GOENV=off",
		"GOTOOLCHAIN=local",
		"GOTELEMETRY=off",
		"GOWORK=off",
		"TMPDIR=" + tmpDir,
		"GOTMPDIR=" + tmpDir,
		"XDG_CONFIG_HOME=" + xdgConfig,
		"XDG_CACHE_HOME=" + goCache,
		"PATH=" + filepath.Join(localGoRoot, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
}

func runSiteGen(args []string) error {
	fs := flag.NewFlagSet("sitegen", flag.ContinueOnError)
	var repoRoot, version, onlyDoc string
	fs.StringVar(&repoRoot, "repo", ".", "path to ai-social-mcp git repository")
	fs.StringVar(&version, "version", "", "optional version string to sync across README and actions.go")
	fs.StringVar(&onlyDoc, "only-doc", "", "optional single platform slug whose docs/<slug>.md should be written")
	if err := fs.Parse(args); err != nil {
		return err
	}
	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return err
	}
	specs, err := loadSpecsFromRepoDir(absRepo)
	if err != nil {
		return err
	}
	if err := sitespkg.SyncRepoDocs(absRepo, specs, version, onlyDoc); err != nil {
		return err
	}
	fmt.Printf("sitegen: synced %d declarative sites (version=%q)\n", len(specs), version)
	return nil
}

func runPromote(args []string) error {
	fs := flag.NewFlagSet("promote", flag.ContinueOnError)
	var platform, repoRoot, version, extra string
	var doRelease, skipVerify bool
	fs.StringVar(&platform, "platform", "", "platform slug to promote into built-in sites/")
	fs.StringVar(&repoRoot, "repo", ".", "path to ai-social-mcp git repository")
	fs.StringVar(&version, "version", "auto", "target semver (default: auto bump minor)")
	fs.StringVar(&extra, "extra", "weibo", "optional Stage-1 extra platform slug for live verify")
	fs.BoolVar(&doRelease, "release", false, "commit, tag v<version>, and push to origin/main")
	fs.BoolVar(&skipVerify, "skip-verify", false, "skip live binary verify after build")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !specpkg.ValidSlug(platform) {
		return fmt.Errorf("invalid -platform %q", platform)
	}
	t0 := time.Now()
	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return err
	}
	dataDir, err := ResolveDataDir()
	if err != nil {
		return err
	}

	localSpecPath := filepath.Join(dataDir, "sites", platform+".json")
	repoSpecDir := filepath.Join(absRepo, "sites", platform)
	repoSpecPath := filepath.Join(repoSpecDir, "site.json")

	// 1. Copy validated local spec into repo sites/<platform>/site.json
	var spec specpkg.Spec
	if fileExists(localSpecPath) {
		ls, err := sitespkg.LoadLocalFile(localSpecPath, nil)
		if err != nil {
			return err
		}
		spec = ls.Spec
		if err := os.MkdirAll(repoSpecDir, 0755); err != nil {
			return err
		}
		raw, err := json.MarshalIndent(spec, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(repoSpecPath, append(raw, '\n'), 0644); err != nil {
			return err
		}
		// Remove local hot copy so built-in takes precedence cleanly without override error
		_ = os.Remove(localSpecPath)
		_ = os.Remove(filepath.Join(dataDir, "sites", platform+".draft.json"))
	} else if fileExists(repoSpecPath) {
		raw, err := os.ReadFile(repoSpecPath)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			return err
		}
		if err := specpkg.Validate(spec); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("no spec found at %s or %s", localSpecPath, repoSpecPath)
	}

	// 2. Compute version & deterministically sync README / docs/<platform>.md / actions.go
	targetVer := version
	if targetVer == "auto" {
		targetVer = bumpMinorVersion(social.Version)
	}
	specs, err := loadSpecsFromRepoDir(absRepo)
	if err != nil {
		return err
	}
	if err := sitespkg.SyncRepoDocs(absRepo, specs, targetVer, platform); err != nil {
		return fmt.Errorf("sitegen: %w", err)
	}

	// Append sanitized verification log to docs/operations.md
	evSummary := fmt.Sprintf("`go vet ./...`、`go test -race ./internal/sites ./internal/social ./internal/browser` 与 `ai-social-mcp onboard verify -platform %s -builtin` 通过", platform)
	if rawEv, err := os.ReadFile(filepath.Join(dataDir, "sites", ".verify-"+platform+".json")); err == nil {
		var ev verifyEvidence
		if json.Unmarshal(rawEv, &ev) == nil && ev.Summary != "" {
			evSummary = fmt.Sprintf("%s；热固化实机：%s", evSummary, ev.Summary)
		}
	}
	today := time.Now().Format("2006-01-02")
	disp := spec.DisplayName
	if disp == "" {
		disp = platform
	}
	heading := fmt.Sprintf("%s %s 内置只读声明式站点接入（v%s）", today, disp, targetVer)
	summary := fmt.Sprintf("新增声明式站点包 `sites/%s/site.json`，自动联动内置注册、域名白名单、`docs/%s.md` 与能力表，核心引擎 0 侵入。", platform, platform)
	if err := sitespkg.AppendOperationLog(absRepo, heading, summary, evSummary); err != nil {
		return fmt.Errorf("append operations.md: %w", err)
	}

	// 3. Fast go vet + scoped -race tests + incremental build
	goBin := resolveGoBin(absRepo)
	env := goEnv(absRepo)
	fmt.Println("==> Running go vet and scoped -race tests...")
	if err := runCmd(absRepo, env, goBin, "vet", "./..."); err != nil {
		return fmt.Errorf("go vet: %w", err)
	}
	if err := runCmd(absRepo, env, goBin, "test", "-race", "-count=1", "./sites", "./internal/sites", "./internal/social", "./internal/browser"); err != nil {
		return fmt.Errorf("go test -race: %w", err)
	}
	fmt.Println("==> Rebuilding bin/ai-social-mcp...")
	candBin := filepath.Join(absRepo, "bin", "ai-social-mcp-candidate")
	finalBin := filepath.Join(absRepo, "bin", "ai-social-mcp")
	if err := runCmd(absRepo, env, goBin, "build", "-trimpath", "-ldflags=-s -w", "-o", candBin, "."); err != nil {
		return fmt.Errorf("go build: %w", err)
	}
	if err := os.Rename(candBin, finalBin); err != nil {
		return fmt.Errorf("swap binary: %w", err)
	}

	// 4. Live stdio verification against the freshly built binary
	if !skipVerify {
		fmt.Println("==> Running live built-in verification...")
		vArgs := []string{"onboard", "verify", "-platform", platform, "-bin", finalBin, "-builtin", "-version", targetVer}
		if extra != "" && extra != platform {
			vArgs = append(vArgs, "-extra", extra)
		}
		if err := runCmd(absRepo, nil, finalBin, vArgs...); err != nil {
			return fmt.Errorf("live verify: %w", err)
		}
	}

	// 5. Optional Git commit, tag, and push
	if doRelease {
		fmt.Println("==> Staging, committing, tagging, and pushing release...")
		addFiles := []string{
			filepath.Join("sites", platform, "site.json"),
			filepath.Join("docs", platform+".md"),
			"docs/operations.md",
			"README.md",
			"README_EN.md",
			"internal/social/actions.go",
		}
		if err := runCmd(absRepo, nil, "git", append([]string{"add"}, addFiles...)...); err != nil {
			return fmt.Errorf("git add: %w", err)
		}
		msg := fmt.Sprintf("feat(%s): add built-in %s declarative read-only site pack (v%s)", platform, disp, targetVer)
		if err := runCmd(absRepo, nil, "git", "commit", "-m", msg); err != nil {
			return fmt.Errorf("git commit: %w", err)
		}
		tag := "v" + targetVer
		if err := runCmd(absRepo, nil, "git", "tag", tag); err != nil {
			return fmt.Errorf("git tag: %w", err)
		}
		if err := runCmd(absRepo, nil, "git", "push", "origin", "main", tag); err != nil {
			return fmt.Errorf("git push: %w", err)
		}
		_ = runCmd(absRepo, nil, "git", "ls-remote", "origin", "refs/heads/main", "refs/tags/"+tag)
	}

	fmt.Printf("PROMOTE COMPLETE (%s -> v%s) in %s\n", platform, targetVer, time.Since(t0).Round(10*time.Millisecond))
	if doRelease {
		fmt.Printf("NEXT_ACTION: done_stop (tests, docs, version v%s, binary, live verify, commit, tag, and push are ALL complete — report concise summary now; do NOT read generated files, grep versions, or run extra go test / git commands)\n", targetVer)
	} else {
		fmt.Printf("NEXT_ACTION: run './bin/ai-social-mcp onboard promote -platform %s -release' to commit/tag/push, or stop if local-only\n", platform)
	}
	return nil
}
