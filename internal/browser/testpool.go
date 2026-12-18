package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

// TestPool manages a single shared headless Chrome process for fast parallel
// offline contract tests. Each test attaches via ExternalCDP + Incognito so
// cookies, localStorage, and tabs remain strictly isolated per test.
type TestPool struct {
	mu       sync.Mutex
	wsURL    string
	chrome   string
	dir      string
	launcher *launcher.Launcher
	browser  *rod.Browser
}

// StartTestPool launches one headless Chrome process ready for incognito contexts.
func StartTestPool(chrome string) (*TestPool, error) {
	if chrome == "" {
		chrome = defaultChrome()
	}
	if _, err := os.Stat(chrome); err != nil {
		return nil, fmt.Errorf("chrome not found at %q: %w", chrome, err)
	}
	dir, err := os.MkdirTemp("", "aisocial-testpool-*")
	if err != nil {
		return nil, err
	}
	profileDir := filepath.Join(dir, "profile")
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	l := launcher.New().Bin(chrome).UserDataDir(profileDir).HeadlessNew(true).Leakless(false).
		Delete("enable-automation").
		Append("disable-blink-features", "AutomationControlled").
		Set("lang", "zh-CN").
		Set("window-size", "1440,900").
		Set("disk-cache-size", "33554432").
		Set("remote-debugging-address", "127.0.0.1").
		Set("remote-debugging-port", "0").
		Set("disable-extensions").
		Set("disable-component-update").
		Append("disable-features", "BackForwardCache").
		Env(isolatedEnv(profileDir)...)
	wsURL, err := l.Launch()
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	b := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		l.Kill()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return &TestPool{
		wsURL:    wsURL,
		chrome:   chrome,
		dir:      dir,
		launcher: l,
		browser:  b,
	}, nil
}

// WSURL returns the loopback WebSocket CDP URL of the shared Chrome instance.
func (p *TestPool) WSURL() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.wsURL
}

// Attach configures s to reuse the shared Chrome instance inside an isolated incognito context.
func (p *TestPool) Attach(s *Session) {
	if p == nil || s == nil {
		return
	}
	if ws := p.WSURL(); ws != "" {
		s.SetExternalCDP(ws)
		s.Incognito = true
	}
}

// Close shuts down the shared headless Chrome process and removes its temp directory.
func (p *TestPool) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	b := p.browser
	l := p.launcher
	dir := p.dir
	p.browser = nil
	p.launcher = nil
	p.wsURL = ""
	p.mu.Unlock()

	if b != nil && b.Timeout(3*time.Second).Close() != nil && l != nil {
		l.Kill()
	}
	if l != nil {
		for i := 0; i < 40 && processAlive(l.PID()); i++ {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
