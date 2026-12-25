// Package browser owns one lazily started Chrome profile per driver.
package browser

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const DefaultCDPLease = 15 * time.Minute

type CDPInfo struct {
	CDPURL       string
	WSURL        string
	Headed       bool
	LeaseSeconds int
}

type Session struct {
	Root, Profile, Chrome string
	Host, sourceName      string
	ReadPages             []string
	AllowWrites           bool
	Browser               *rod.Browser
	Page                  *rod.Page
	SmartPage             *rod.Page
	smartControls         *proto.RuntimeRemoteObject
	smartSteps            []string
	smartDocument         string
	smartBlocked          chan string
	TTL                   time.Duration
	AllowLoopbackSmartURL bool
	launcher              *launcher.Launcher
	wsURL                 string
	headed                bool
	leaseUntil            time.Time
	mu                    sync.Mutex
	idle                  *time.Timer
}

func New(root, profile, chrome string) *Session {
	if chrome == "" {
		chrome = defaultChrome()
	}
	return &Session{Root: root, Profile: profile, Chrome: chrome}
}

// SetProfileSuffix isolates a secondary account profile in its own browser data directory.
func (d *Session) SetProfileSuffix(alias string) {
	if alias == "" {
		return
	}
	d.Profile = d.Profile + "-" + alias
}

func cdpHTTPURL(wsURL string) string {
	u, err := url.Parse(wsURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return "http://" + u.Host
}

func CDPResult(info CDPInfo) social.Result {
	data := map[string]any{
		"cdp_url":       info.CDPURL,
		"ws_url":        info.WSURL,
		"headed":        info.Headed,
		"lease_seconds": info.LeaseSeconds,
	}
	r := social.DataResult("", data)
	r.Advice = "已借出本机 CDP 会话（仅 127.0.0.1）。外部操控建议新建标签页；写入仍须先获授权，用完调 release 关闭释放。"
	return r
}

// Acquire spans identity, ledger reservation, action and readback. Always Release.
func (d *Session) Acquire(ttl time.Duration) {
	d.mu.Lock()
	if d.idle != nil {
		d.idle.Stop()
		d.idle = nil
	}
	d.TTL = ttl
}
func (d *Session) Stop() {
	if d.idle != nil {
		d.idle.Stop()
		d.idle = nil
	}
	d.leaseUntil = time.Time{}
	if d.Browser != nil && d.Browser.Timeout(3*time.Second).Close() != nil && d.launcher != nil {
		d.launcher.Kill()
	}
	if d.Browser != nil && d.launcher != nil {
		for i := 0; i < 60 && processAlive(d.launcher.PID()); i++ {
			time.Sleep(50 * time.Millisecond)
		}
	}
	d.Browser = nil
	d.Page = nil
	d.SmartPage = nil
	d.smartControls = nil
	d.smartSteps = nil
	d.smartDocument = ""
	d.smartBlocked = nil
	d.launcher = nil
	d.wsURL = ""
	d.headed = false
}
func (d *Session) Close() { d.mu.Lock(); defer d.mu.Unlock(); d.Stop() }
func (d *Session) Release() {
	defer d.mu.Unlock()
	if d.Browser == nil {
		return
	}
	ttl := d.TTL
	if d.SmartPage != nil && ttl < DefaultCDPLease {
		ttl = DefaultCDPLease
	}
	if !d.leaseUntil.IsZero() {
		if rem := time.Until(d.leaseUntil); rem > ttl {
			ttl = rem
		}
	}
	var t *time.Timer
	t = time.AfterFunc(ttl, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.idle == t {
			d.Stop()
		}
	})
	d.idle = t
}

func (d *Session) newPage(b *rod.Browser) (*rod.Page, error) {
	p, err := b.Page(proto.TargetCreateTarget{})
	if err != nil {
		return nil, err
	}
	if ver, err := b.Version(); err == nil && strings.Contains(ver.UserAgent, "HeadlessChrome/") {
		_ = p.SetUserAgent(&proto.NetworkSetUserAgentOverride{
			UserAgent:      strings.ReplaceAll(ver.UserAgent, "HeadlessChrome/", "Chrome/"),
			AcceptLanguage: "zh-CN,zh;q=0.9",
		})
	}
	return p, nil
}

func (d *Session) Start() error {
	return d.ensureStarted(false, false)
}

func (d *Session) OpenCDP(ctx context.Context, headed bool) social.Result {
	d.Acquire(DefaultCDPLease)
	defer d.Release()
	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	info, err := d.StartCDP(headed, DefaultCDPLease)
	if err != nil {
		return social.BrowserUnavailable("browser", err)
	}
	return CDPResult(info)
}

func (d *Session) StartCDP(headed bool, lease time.Duration) (CDPInfo, error) {
	if lease <= 0 {
		lease = DefaultCDPLease
	}
	if err := d.ensureStarted(headed, true); err != nil {
		return CDPInfo{}, err
	}
	d.leaseUntil = time.Now().Add(lease)
	if d.TTL < lease {
		d.TTL = lease
	}
	return CDPInfo{
		CDPURL:       cdpHTTPURL(d.wsURL),
		WSURL:        d.wsURL,
		Headed:       d.headed,
		LeaseSeconds: int(lease.Seconds()),
	}, nil
}

func (d *Session) ensureStarted(headed, forceMode bool) error {
	if !forceMode && d.Browser == nil && d.Page != nil {
		return nil
	}
	if d.Browser != nil {
		if _, err := d.Browser.Timeout(2 * time.Second).Version(); err != nil {
			d.Stop()
		} else if forceMode && d.headed != headed {
			d.Stop()
		} else {
			if d.Page != nil {
				if _, err := d.Page.Timeout(2 * time.Second).Info(); err == nil {
					return nil
				}
			}
			p, err := d.newPage(d.Browser)
			if err == nil {
				d.Page = p
				return nil
			}
			d.Stop()
		}
	}
	d.Stop()
	if _, err := os.Stat(d.Chrome); err != nil {
		return err
	}
	dir := filepath.Join(d.Root, d.Profile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Request 32 MiB for the HTTP disk cache per profile. Login data stays separate.
	// Chrome may start without ever reporting a debugging endpoint.
	launchCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	l := launcher.New().Context(launchCtx).Bin(d.Chrome).UserDataDir(dir).HeadlessNew(!headed).Leakless(false).
		Delete("enable-automation").
		Append("disable-blink-features", "AutomationControlled").
		Set("lang", "zh-CN").
		Set("window-size", "1440,900").
		Set("disk-cache-size", "33554432").
		Set("remote-debugging-address", "127.0.0.1").
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Append("disable-features", "BackForwardCache").
		Env(isolatedEnv(dir)...)
	wsURL, err := Launch(l)
	if err != nil {
		return err
	}
	b := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err = b.Connect(); err != nil {
		l.Kill()
		return err
	}
	d.Browser = b
	d.launcher = l
	d.wsURL = wsURL
	d.headed = headed
	p, err := d.newPage(b)
	if err != nil {
		d.Stop()
		return err
	}
	d.Page = p
	return nil
}

// CapabilityPage reuses the leased main page, never the smart browser tab.
func (d *Session) CapabilityPage() (*rod.Page, error) {
	if err := d.Start(); err != nil {
		return nil, err
	}
	return d.Page, nil
}

func NewProfile(platform, root, chrome string) *Session {
	s := New(root, platform+"-profile", chrome)

	s.sourceName = platform + "-browser"
	return s
}
func (d *Session) Source() string      { return d.sourceName }
func (d *Session) WritesEnabled() bool { return d.AllowWrites }
func (d *Session) DataRoot() string    { return d.Root }

func (d *Session) KeepEditor(ttl time.Duration) { d.TTL = ttl }

// Leave the challenge or QR tab intact and use a fresh tab for later operations.
func (d *Session) PreservePage() { d.TTL = 20 * time.Minute; d.Page = nil }
