// Package browser owns one lazily started Chrome profile per driver.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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
	External     bool
	LeaseSeconds int
}

type Session struct {
	Root, Profile, Chrome, ExternalCDP string
	Host, SourceName                   string
	AllowWrites                        bool
	Browser                            *rod.Browser
	Page                               *rod.Page
	SmartPage                          *rod.Page
	TTL                                time.Duration
	AllowLoopbackSmartURL              bool
	launcher                           *launcher.Launcher
	disconnect                         context.CancelFunc
	wsURL                              string
	headed                             bool
	external                           bool
	leaseUntil                         time.Time
	mu                                 sync.Mutex
	idle                               *time.Timer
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

func (d *Session) SetExternalCDP(raw string) { d.ExternalCDP = strings.TrimSpace(raw) }

// ValidateLoopbackCDP ensures external CDP URLs only target local loopback http/ws endpoints.
func ValidateLoopbackCDP(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid CDP URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "ws" {
		return errors.New("CDP URL scheme must be http or ws")
	}
	if u.User != nil {
		return errors.New("CDP URL must not contain credentials")
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return errors.New("CDP URL host must be loopback (127.0.0.1, localhost, or ::1)")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return errors.New("CDP URL must specify a valid TCP port")
	}
	return nil
}

func cdpHTTPURL(wsURL string) string {
	u, err := url.Parse(wsURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return "http://" + u.Host
}

func resolveExternalCDP(raw string) (string, error) {
	if err := ValidateLoopbackCDP(raw); err != nil {
		return "", err
	}
	u, _ := url.Parse(strings.TrimSpace(raw))
	if u.Scheme == "ws" {
		return u.String(), nil
	}
	endpoint := "http://" + u.Host + "/json/version"
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("CDP version endpoint returned %d", resp.StatusCode)
	}
	var payload struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if err := ValidateLoopbackCDP(payload.WS); err != nil {
		return "", err
	}
	return payload.WS, nil
}

func CDPResult(info CDPInfo) social.Result {
	data := map[string]any{
		"cdp_url":       info.CDPURL,
		"ws_url":        info.WSURL,
		"headed":        info.Headed,
		"external":      info.External,
		"lease_seconds": info.LeaseSeconds,
	}
	r := social.DataResult("", data)
	if info.External {
		r.Advice = "已连接外部本地 Chrome。外部操控建议新建标签页；写入仍须先获授权，用完可调 release 断开连接。"
	} else {
		r.Advice = "已借出本机 CDP 会话（仅 127.0.0.1）。外部操控建议新建标签页；写入仍须先获授权，用完调 release 关闭释放。"
	}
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
	if d.external {
		if d.SmartPage != nil {
			_ = d.SmartPage.Timeout(2 * time.Second).Close()
		}
		if d.Page != nil {
			_ = d.Page.Timeout(2 * time.Second).Close()
		}
		if d.disconnect != nil {
			d.disconnect()
		}
	} else {
		if d.Browser != nil && d.Browser.Timeout(3*time.Second).Close() != nil && d.launcher != nil {
			d.launcher.Kill()
		}
		if d.Browser != nil && d.launcher != nil {
			for i := 0; i < 60 && processAlive(d.launcher.PID()); i++ {
				time.Sleep(50 * time.Millisecond)
			}
		}
	}
	d.Browser = nil
	d.Page = nil
	d.SmartPage = nil
	d.launcher = nil
	d.disconnect = nil
	d.wsURL = ""
	d.headed = false
	d.external = false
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
		return social.Fail("browser_unavailable", "browser", "检查 Chrome、本地 CDP 地址或独立会话占用。")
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
		External:     d.external,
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
		} else if !d.external && forceMode && d.headed != headed {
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
	if d.ExternalCDP != "" {
		wsURL, err := resolveExternalCDP(d.ExternalCDP)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(context.Background())
		b := rod.New().Context(ctx).ControlURL(wsURL).NoDefaultDevice()
		if err = b.Connect(); err != nil {
			cancel()
			return err
		}
		p, err := d.newPage(b)
		if err != nil {
			cancel()
			return err
		}
		d.Browser = b
		d.Page = p
		d.disconnect = cancel
		d.wsURL = wsURL
		d.external = true
		d.headed = false
		return nil
	}
	if _, err := os.Stat(d.Chrome); err != nil {
		return err
	}
	dir := filepath.Join(d.Root, d.Profile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Request 32 MiB for the HTTP disk cache per profile. Login data stays separate.
	l := launcher.New().Bin(d.Chrome).UserDataDir(dir).HeadlessNew(!headed).Leakless(false).
		Delete("enable-automation").
		Append("disable-blink-features", "AutomationControlled").
		Set("lang", "zh-CN").
		Set("window-size", "1440,900").
		Set("disk-cache-size", "33554432").
		Set("remote-debugging-address", "127.0.0.1").
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Append("disable-features", "BackForwardCache").
		Env(isolatedEnv(dir)...)
	wsURL, err := l.Launch()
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
	d.external = false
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

	s.SourceName = platform + "-browser"
	return s
}
func (d *Session) Source() string      { return d.SourceName }
func (d *Session) WritesEnabled() bool { return d.AllowWrites }
func (d *Session) DataRoot() string    { return d.Root }

// Leave the challenge or QR tab intact and use a fresh tab for later operations.
func (d *Session) PreservePage() { d.TTL = 20 * time.Minute; d.Page = nil }
