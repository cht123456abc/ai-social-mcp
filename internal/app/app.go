package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/bilibili"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/x"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/youtube"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var platformOpeners = map[string]func(root, chrome string, writes bool) social.Driver{
	"xiaohongshu":     xiaohongshu.New,
	"douyin":          douyin.New,
	"wechat_channels": wechat_channels.New,
	"bilibili":        bilibili.New,
	"x":               x.New,
	"youtube":         youtube.New,
}

// modeEnabled validates *_MODE uniformly across platforms: "" and "rod" enable
// the browser driver, "off" disables it, and any other value fails startup.
func modeEnabled(envName, mode string) (bool, error) {
	switch mode {
	case "", "rod":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("unsupported %s: use rod or off", envName)
	}
}

// validExtraPlatform checks that a custom platform slug is safe for profile
// directory names and environment variable prefixes.
func validExtraPlatform(name string) bool {
	if len(name) == 0 || len(name) > 32 {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if i == 0 && !isLower {
			return false
		}
		if !isLower && !isDigit && ch != '_' {
			return false
		}
	}
	return true
}

func isBuiltinPlatform(name string) bool {
	_, ok := social.LookupPlatform(name)
	return ok
}

func parseProfiles(envName, raw string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		alias := strings.TrimSpace(part)
		if alias == "" {
			continue
		}
		if alias == "default" || !validExtraPlatform(alias) {
			return nil, fmt.Errorf("invalid %s entry %q: use lowercase letters, digits, underscore (not default)", envName, alias)
		}
		if seen[alias] {
			continue
		}
		seen[alias] = true
		out = append(out, alias)
	}
	return out, nil
}

func attachExternalCDP(d social.Driver, cdpURL string) {
	if cdpURL == "" {
		return
	}
	if attachable, ok := d.(interface{ SetExternalCDP(string) }); ok {
		attachable.SetExternalCDP(cdpURL)
	}
}

func applyProfile(d social.Driver, alias string) {
	if alias == "" {
		return
	}
	if profiled, ok := d.(interface{ SetProfile(string) }); ok {
		profiled.SetProfile(alias)
	}
}

// loadDrivers builds enabled built-in platform drivers, optional multi-account
// profiles (<platform>:<profile>), and optional extra platforms configured via
// AI_SOCIAL_EXTRA_PLATFORMS.
func loadDrivers(root, chrome string, getenv func(string) string) (map[string]social.Driver, error) {
	drivers := make(map[string]social.Driver, len(social.BuiltinPlatforms))
	for _, meta := range social.BuiltinPlatforms {
		open := platformOpeners[meta.Name]
		if open == nil {
			return nil, fmt.Errorf("built-in platform %q missing driver opener", meta.Name)
		}
		modeEnv := meta.EnvPrefix + "_MODE"
		enabled, err := modeEnabled(modeEnv, getenv(modeEnv))
		if err != nil {
			return nil, err
		}
		if enabled {
			cdpEnv := meta.EnvPrefix + "_CDP_URL"
			cdpURL := strings.TrimSpace(getenv(cdpEnv))
			if err := browser.ValidateLoopbackCDP(cdpURL); err != nil {
				return nil, fmt.Errorf("invalid %s: %w", cdpEnv, err)
			}
			d := open(root, chrome, getenv(meta.EnvPrefix+"_WRITES") == "1")
			attachExternalCDP(d, cdpURL)
			drivers[meta.Name] = d

			profilesEnv := meta.EnvPrefix + "_PROFILES"
			profiles, err := parseProfiles(profilesEnv, getenv(profilesEnv))
			if err != nil {
				return nil, err
			}
			for _, alias := range profiles {
				slot := meta.Name + ":" + alias
				profilePrefix := meta.EnvPrefix + "_" + strings.ToUpper(alias)
				pCDPEnv := profilePrefix + "_CDP_URL"
				pCDPURL := strings.TrimSpace(getenv(pCDPEnv))
				if err := browser.ValidateLoopbackCDP(pCDPURL); err != nil {
					return nil, fmt.Errorf("invalid %s: %w", pCDPEnv, err)
				}
				// Secondary profiles default to read-only unless explicitly opted in.
				pd := open(root, chrome, getenv(profilePrefix+"_WRITES") == "1")
				applyProfile(pd, alias)
				attachExternalCDP(pd, pCDPURL)
				drivers[slot] = pd
			}
		}
	}
	for _, raw := range strings.Split(getenv("AI_SOCIAL_EXTRA_PLATFORMS"), ",") {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if !validExtraPlatform(name) {
			return nil, fmt.Errorf("invalid AI_SOCIAL_EXTRA_PLATFORMS entry %q: use lowercase letters, digits, underscore", name)
		}
		if isBuiltinPlatform(name) {
			return nil, fmt.Errorf("built-in platform %q cannot be listed in AI_SOCIAL_EXTRA_PLATFORMS", name)
		}
		if drivers[name] != nil {
			continue
		}
		upper := strings.ToUpper(name)
		cdpEnv := "AI_SOCIAL_" + upper + "_CDP_URL"
		cdpURL := strings.TrimSpace(getenv(cdpEnv))
		if err := browser.ValidateLoopbackCDP(cdpURL); err != nil {
			return nil, fmt.Errorf("invalid %s: %w", cdpEnv, err)
		}
		d := browser.NewCDPDriver(name, root, chrome)
		attachExternalCDP(d, cdpURL)
		drivers[name] = d

		profilesEnv := "AI_SOCIAL_" + upper + "_PROFILES"
		profiles, err := parseProfiles(profilesEnv, getenv(profilesEnv))
		if err != nil {
			return nil, err
		}
		for _, alias := range profiles {
			slot := name + ":" + alias
			pCDPEnv := "AI_SOCIAL_" + upper + "_" + strings.ToUpper(alias) + "_CDP_URL"
			pCDPURL := strings.TrimSpace(getenv(pCDPEnv))
			if err := browser.ValidateLoopbackCDP(pCDPURL); err != nil {
				return nil, fmt.Errorf("invalid %s: %w", pCDPEnv, err)
			}
			pd := browser.NewCDPDriver(name, root, chrome)
			pd.SetProfile(alias)
			attachExternalCDP(pd, pCDPURL)
			drivers[slot] = pd
		}
	}
	return drivers, nil
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// resolveDataDir chooses the persistent runtime data directory in three tiers:
//  1. Explicit AI_SOCIAL_DATA_DIR (supports leading "~/" expansion).
//  2. Repository layout (<parent>/.local/data) when invoked from <parent>/bin/
//     and <parent> contains go.mod or .local.
//  3. Standalone fallback (~/.ai-social-mcp) for prebuilt release binaries.
func resolveDataDir(exe string, getenv func(string) string, userHome func() (string, error), exists func(string) bool) (string, error) {
	if custom := strings.TrimSpace(getenv("AI_SOCIAL_DATA_DIR")); custom != "" {
		if custom == "~" || strings.HasPrefix(custom, "~/") || strings.HasPrefix(custom, `~\`) {
			home, err := userHome()
			if err != nil || strings.TrimSpace(home) == "" {
				return "", fmt.Errorf("expand AI_SOCIAL_DATA_DIR: %w", err)
			}
			if custom == "~" {
				return filepath.Clean(home), nil
			}
			return filepath.Join(home, custom[2:]), nil
		}
		abs, err := filepath.Abs(custom)
		if err != nil {
			return "", fmt.Errorf("resolve AI_SOCIAL_DATA_DIR: %w", err)
		}
		return filepath.Clean(abs), nil
	}
	if exe != "" {
		exeDir := filepath.Dir(filepath.Clean(exe))
		parent := filepath.Dir(exeDir)
		if filepath.Base(exeDir) == "bin" && (exists(filepath.Join(parent, "go.mod")) || exists(filepath.Join(parent, ".local"))) {
			return filepath.Join(parent, ".local", "data"), nil
		}
	}
	home, err := userHome()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("resolve home directory (set AI_SOCIAL_DATA_DIR): %w", err)
	}
	return filepath.Join(home, ".ai-social-mcp"), nil
}

func Run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root, err := resolveDataDir(exe, os.Getenv, os.UserHomeDir, pathExists)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	drivers, err := loadDrivers(root, os.Getenv("AI_SOCIAL_CHROME"), os.Getenv)
	if err != nil {
		return err
	}
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), drivers)
	if err != nil {
		return err
	}
	chrome := os.Getenv("AI_SOCIAL_CHROME")
	s.SetBrowserFactory(func(name string) social.ConnectDriver {
		if !validExtraPlatform(name) || isBuiltinPlatform(name) || os.Getenv("AI_SOCIAL_"+strings.ToUpper(name)+"_MODE") == "off" {
			return nil
		}
		return browser.NewCDPDriver(name, root, chrome)
	})
	s.SetCDPEnabled(os.Getenv("AI_SOCIAL_CDP") == "1")
	s.SetRiskGuard(social.NewRiskGuard(social.DefaultRiskPolicy()))
	defer s.Close()
	compiled := platforms.Registry()
	for _, p := range compiled {
		if home, ok := browser.ConnectHome(p.Home); !ok || home != p.Home || !validExtraPlatform(p.Name) || browser.ValidateSmartURL(p.Name, home, false) != nil {
			return fmt.Errorf("invalid compiled home for %q", p.Name)
		}
	}
	if err = s.Install(compiled); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return server(s).Run(ctx, &mcp.StdioTransport{})
}
