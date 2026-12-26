package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func validSlot(slot string) bool {
	name, alias, has := strings.Cut(slot, ":")
	return social.ValidName(name) && (!has || alias != "default" && social.ValidName(alias))
}

// Only an explicit, standalone wildcard includes future accounts.
func connectedWrites(getenv func(string) string, slot string) bool {
	slots := strings.TrimSpace(getenv("AI_SOCIAL_CONNECTED_WRITES"))
	if slots == "*" {
		return validSlot(slot)
	}
	for _, allowed := range strings.Split(slots, ",") {
		if strings.TrimSpace(allowed) == slot {
			return true
		}
	}
	return false
}

func profile(root, chrome, slot, home string, getenv func(string) string) *browser.Session {
	if !validSlot(slot) {
		return nil
	}
	if canonical, ok := browser.ConnectHome(home); !ok || canonical == "" || canonical != home {
		return nil
	}
	name, alias, _ := strings.Cut(slot, ":")
	d := browser.NewProfile(name, root, chrome)
	d.SetProfileSuffix(alias)
	d.AllowWrites = connectedWrites(getenv, slot)
	u, _ := url.Parse(home)
	d.Host = u.Hostname()
	return d
}

func newService(root, chrome string, compiled []social.Platform, getenv func(string) string) (*social.Service, error) {
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), nil)
	if err != nil {
		return nil, err
	}
	s.SetBrowserFactory(func(slot, home string) social.Connector {
		d := profile(root, chrome, slot, home, getenv)
		if d == nil {
			return nil
		}
		name, _, _ := strings.Cut(slot, ":")
		for _, p := range compiled {
			if p.Name == name && p.Home == home {
				d.ReadPages = append([]string(nil), p.ReadPages...)
				break
			}
		}
		// Existing Chrome data requires a matching origin record, even when
		// an earlier connection was interrupted before it could complete.
		_, statErr := os.Lstat(filepath.Join(root, d.Profile))
		if !os.IsNotExist(statErr) && !s.HasProfileOrigin(slot, home) {
			return nil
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

// resolveDataDir returns the v3 subdirectory of the configured or default data base.
// Repository binaries use .local/data and standalone binaries use ~/.ai-social-mcp.
func resolveDataDir(exe string, getenv func(string) string, userHome func() (string, error), exists func(string) bool) (string, error) {
	if custom := strings.TrimSpace(getenv("AI_SOCIAL_DATA_DIR")); custom != "" {
		if custom == "~" || strings.HasPrefix(custom, "~/") || strings.HasPrefix(custom, `~\`) {
			home, err := userHome()
			if err != nil || strings.TrimSpace(home) == "" {
				return "", fmt.Errorf("expand AI_SOCIAL_DATA_DIR: %w", err)
			}
			if custom == "~" {
				return filepath.Join(home, "v3"), nil
			}
			return filepath.Join(home, custom[2:], "v3"), nil
		}
		abs, err := filepath.Abs(custom)
		if err != nil {
			return "", fmt.Errorf("resolve AI_SOCIAL_DATA_DIR: %w", err)
		}
		return filepath.Join(abs, "v3"), nil
	}
	if exe != "" {
		exeDir := filepath.Dir(filepath.Clean(exe))
		parent := filepath.Dir(exeDir)
		if filepath.Base(exeDir) == "bin" && (exists(filepath.Join(parent, "go.mod")) || exists(filepath.Join(parent, ".local"))) {
			return filepath.Join(parent, ".local", "data", "v3"), nil
		}
	}
	home, err := userHome()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("resolve home directory (set AI_SOCIAL_DATA_DIR): %w", err)
	}
	return filepath.Join(home, ".ai-social-mcp", "v3"), nil
}

// Tool listing is independent of profiles and SQLite. Serialize first use and
// shutdown, and never initialize the service just to close an unused server.
type lazyService struct {
	mu     sync.Mutex
	open   func() (*social.Service, error)
	active *social.Service
}

func (l *lazyService) get() (*social.Service, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil {
		return nil, context.Canceled
	}
	if l.active == nil {
		s, err := l.open()
		if err != nil {
			return nil, err
		}
		l.active = s
	}
	return l.active, nil
}

func (l *lazyService) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open = nil
	if l.active != nil {
		l.active.Close()
		l.active = nil
	}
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
	service := lazyService{open: func() (*social.Service, error) {
		return newService(root, os.Getenv("AI_SOCIAL_CHROME"), platforms.Registry(), os.Getenv)
	}}
	defer service.close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return buildServer(service.get, os.Getenv("AI_SOCIAL_AUTO_CONFIRM") == "1").Run(ctx, &mcp.StdioTransport{})
}
