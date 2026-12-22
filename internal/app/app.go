package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// modeEnabled validates *_MODE uniformly across platforms: "" and "rod" enable
// the browser session, "off" disables it, and any other value fails startup.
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

func validSlot(slot string) bool {
	name, alias, has := strings.Cut(slot, ":")
	return social.ValidName(name) && (!has || alias != "default" && social.ValidName(alias))
}

// Exact slots avoid aliasing platform "demo_work" with profile "demo:work"
// or inheriting a historical platform's write switch.
func connectedWrites(getenv func(string) string, slot string) bool {
	for _, allowed := range strings.Split(getenv("AI_SOCIAL_CONNECTED_WRITES"), ",") {
		if strings.TrimSpace(allowed) == slot {
			return true
		}
	}
	return false
}

func parseProfiles(envName, raw string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		alias := strings.TrimSpace(part)
		if alias == "" {
			continue
		}
		if alias == "default" || !social.ValidName(alias) {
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

// All compiled and newly connected sites use the same profile constructor.
func profile(root, chrome string, p social.Platform, alias string, getenv func(string) string) (*browser.ProfileSession, error) {
	home, ok := browser.ConnectHome(p.Home)
	if !ok || home == "" || home != p.Home || !social.ValidName(p.Name) {
		return nil, fmt.Errorf("invalid platform %q", p.Name)
	}
	d := browser.NewProfile(p.Name, root, chrome)
	prefix := "AI_SOCIAL_" + strings.ToUpper(p.Name)
	legacy, mapped := platforms.V2Profiles[p.Name]
	if mapped {
		if home != legacy.Home {
			return nil, fmt.Errorf("existing profile origin conflict for %q", p.Name)
		}
		d.Profile, d.SourceName, prefix = legacy.Directory, legacy.Source, legacy.Prefix
	} else {
		for _, old := range platforms.V2Profiles {
			if d.Profile == old.Directory || prefix == old.Prefix {
				return nil, fmt.Errorf("reserved profile %q", p.Name)
			}
		}
	}
	enabled, err := modeEnabled(prefix+"_MODE", getenv(prefix+"_MODE"))
	if err != nil || !enabled {
		return nil, err
	}
	slot := p.Name
	if alias != "" {
		slot += ":" + alias
		prefix += "_" + strings.ToUpper(alias)
		d.SetProfile(alias)
	}
	d.AllowWrites = connectedWrites(getenv, slot)
	if mapped && legacy.Writes {
		aliases, err := parseProfiles(legacy.Prefix+"_PROFILES", getenv(legacy.Prefix+"_PROFILES"))
		if err != nil {
			return nil, err
		}
		d.AllowWrites = (alias == "" || slices.Contains(aliases, alias)) && getenv(prefix+"_WRITES") == "1"
	}
	if mapped {
		endpoint := strings.TrimSpace(getenv(prefix + "_CDP_URL"))
		if err := browser.ValidateLoopbackCDP(endpoint); err != nil {
			return nil, fmt.Errorf("invalid %s_CDP_URL: %w", prefix, err)
		}
		d.SetExternalCDP(endpoint)
	}
	u, _ := url.Parse(home)
	d.Domains = append([]string{u.Hostname()}, p.Domains...)
	return d, nil
}

func openSessions(compiled []social.Platform, root, chrome string, getenv func(string) string) (map[string]social.Session, error) {
	sessions := map[string]social.Session{}
	for _, p := range compiled {
		d, err := profile(root, chrome, p, "", getenv)
		if err != nil {
			return nil, err
		}
		if d == nil {
			continue
		}
		sessions[p.Name] = d
		prefix := "AI_SOCIAL_" + strings.ToUpper(p.Name)
		if old, ok := platforms.V2Profiles[p.Name]; ok {
			prefix = old.Prefix
		}
		key := prefix + "_PROFILES"
		aliases, err := parseProfiles(key, getenv(key))
		if err != nil {
			return nil, err
		}
		for _, alias := range aliases {
			next, err := profile(root, chrome, p, alias, getenv)
			if err != nil {
				return nil, err
			}
			sessions[p.Name+":"+alias] = next
		}
	}
	return sessions, nil
}

func newService(root, chrome string, compiled []social.Platform, getenv func(string) string) (*social.Service, error) {
	// Only pre-v3 profiles could use a capability without a saved connection.
	// New capability packages must leave the connected account as the owner of
	// its origin and browser directory across installation and removal.
	byName := make(map[string]social.Platform, len(compiled))
	var legacy []social.Platform
	for _, p := range compiled {
		byName[p.Name] = p
		if _, ok := platforms.V2Profiles[p.Name]; ok {
			legacy = append(legacy, p)
		}
	}
	sessions, err := openSessions(legacy, root, chrome, getenv)
	if err != nil {
		return nil, err
	}
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), sessions)
	if err != nil {
		return nil, err
	}
	s.SetBrowserFactory(func(slot, home string) social.Connector {
		if !validSlot(slot) {
			return nil
		}
		name, alias, _ := strings.Cut(slot, ":")
		p, registered := byName[name]
		if !registered {
			p = social.Platform{Name: name, Home: home}
		}
		if p.Home != home {
			return nil
		}
		d, err := profile(root, chrome, p, alias, getenv)
		if err != nil || d == nil {
			return nil
		}
		if _, historical := platforms.V2Profiles[name]; !historical {
			// A v2 configured extra may have a browser directory but no
			// recorded origin. Do not attach it to an arbitrary new site.
			_, statErr := os.Lstat(filepath.Join(root, d.Profile))
			if !os.IsNotExist(statErr) && !s.HasProfileOrigin(slot, home) {
				return nil
			}
		}
		return d
	})
	s.SetCDPEnabled(getenv("AI_SOCIAL_CDP") == "1")
	s.SetRiskGuard(social.NewRiskGuard(social.DefaultRiskPolicy()))
	if err = s.Install(compiled); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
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
	s, err := newService(root, os.Getenv("AI_SOCIAL_CHROME"), platforms.Registry(), os.Getenv)
	if err != nil {
		return err
	}
	defer s.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return server(s).Run(ctx, &mcp.StdioTransport{})
}
