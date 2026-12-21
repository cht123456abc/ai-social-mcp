// Package creator manages the common creator-center workflow. Sites own their DOM contracts.
package creator

import (
	"context"
	"os"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type Site struct {
	Platform, Origin, LoginOrigin, Home, List, Upload                string
	ProfileSelector, HandlePattern, NameSelector, QRSelector, QRText string
	QRSwitchSelector, UploadEntryButton, LoginAdvice                 string
	Identity, Read, Editor, Button, EditPath, Verification           string
	Notice                                                           string
	Private                                                          bool
	Frame                                                            bool
}

// Session holds the account-scoped browser and the callbacks chosen by its platform.
type Session struct {
	*browser.Session
	Site
	Operations       social.Legacy
	profilePage      *rod.Page
	profile          string
	slot             string
	writes           bool
	status           social.Result
	asset            string
	waiting          bool
	fillTimeout      time.Duration
	configureTimeout time.Duration
	submitTimeout    time.Duration
	receiptTimeout   time.Duration
	receiptInterval  time.Duration
	pollInterval     time.Duration
}

func durationOr(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

func (d *Session) fillWindow() time.Duration { return durationOr(d.fillTimeout, 20*time.Second) }
func (d *Session) configureWindow() time.Duration {
	return durationOr(d.configureTimeout, 75*time.Second)
}
func (d *Session) submitWindow() time.Duration  { return durationOr(d.submitTimeout, 25*time.Second) }
func (d *Session) receiptWindow() time.Duration { return durationOr(d.receiptTimeout, 60*time.Second) }
func (d *Session) receiptStep() time.Duration   { return durationOr(d.receiptInterval, 2*time.Second) }
func (d *Session) pollStep() time.Duration      { return durationOr(d.pollInterval, 500*time.Millisecond) }

func New(site Site, root, chrome string, writes bool) *Session {
	s := browser.New(root, site.Platform+"-profile", chrome)
	s.PlatformName = site.Platform
	d := &Session{Site: site, Session: s, slot: site.Platform, writes: writes}
	d.OnStop = func() { d.waiting = false }
	d.OnCDP = func() { d.waiting = false }
	return d
}

// SetProfile isolates a secondary account profile in its own browser data directory
// and platform slot while preserving the base platform identity prefix.
func (d *Session) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.slot = d.Platform + ":" + alias
	d.SetProfileSuffix(alias)
}

// Inspect a pending login on a separate page so a profile read cannot
// navigate away from an active QR or verification prompt.
func (d *Session) CapabilityPage() (*rod.Page, error) {
	p, err := d.Session.CapabilityPage()
	if err != nil || !d.waiting {
		return p, err
	}
	d.profilePage, err = d.Browser.Page(proto.TargetCreateTarget{})
	return d.profilePage, err
}

func (d *Session) Release() {
	if d.profilePage != nil {
		_ = d.profilePage.Timeout(2 * time.Second).Close()
		d.profilePage = nil
	}
	if d.asset != "" {
		os.Remove(d.asset)
		d.asset = ""
	}
	if d.waiting || d.status.Data["logged_in"] == false {
		d.TTL = 20 * time.Minute
	}
	d.Session.Release()
}

func (d *Session) Source() string { return d.Platform + "-rod" }

func (d *Session) WritesEnabled() bool { return d.writes }

func (d *Session) Legacy() social.Legacy { return d.Operations }

// ProfileInfo adds session-only metadata to the identity observed on this page.
func (d *Session) ProfileInfo(r social.Result) social.Result {
	actions := append(social.BrowserOps(), "release_session", "browser_cdp", "get_my_profile")
	for op := range d.Operations {
		actions = append(actions, op)
	}
	publish := d.Upload != "" && d.Editor != ""
	if publish {
		actions = append(actions, "publish_with_video")
	}
	writesEnabled := d.writes && (publish || d.Operations["delete_post"] != nil)
	r.Data["writes_enabled"] = writesEnabled
	if d.profile != "" {
		r.Data["profile"] = d.profile
	}
	r.Capabilities = social.FilterCapabilities(actions, r.Account != "", writesEnabled)
	return r
}

func (d *Session) identity(ctx context.Context) social.Result {
	return d.readIdentity(ctx, d.Page)
}

func (d *Session) readIdentity(ctx context.Context, page *rod.Page) social.Result {
	r := d.Site.readIdentity(ctx, page, page != d.Page || !d.waiting)
	if r.Code != "" {
		return r
	}
	return d.ProfileInfo(r)
}

func (d *Session) LoginStatus(context.Context, social.Command) social.Result {
	return d.status
}

func (d *Session) Handle() string {
	handle, _ := d.status.Data["handle"].(string)
	return handle
}

func unsupportedArgs(c social.Command) bool {
	if c.User != "" || c.Tab != "" || (c.Days != 0 && c.Op != "get_creator_stats") || c.Filters != (social.Filters{}) {
		return true
	}
	if c.Feed != "" && c.Op != "get_feed_detail" && c.Op != "get_note_stats" && c.Op != "delete_post" {
		return true
	}
	return c.Op == "get_feed_detail" && c.Limit != 0
}

func (d *Session) Prepare(ctx context.Context, c social.Command) social.Result {
	d.Acquire(5 * time.Minute)
	if c.Mutation() {
		if !d.writes {
			return social.Fail("permission", "preflight", "未开启本平台写入。")
		}
		if c.Op != "delete_post" && !validVideo(c, d.Private) {
			return social.Unsupported()
		}
	}
	if unsupportedArgs(c) {
		return social.Unsupported()
	}
	if d.Start() != nil {
		return social.Fail("browser_unavailable", "browser", "检查 Chrome 和独立会话占用。")
	}
	if c.Op == "get_login_qrcode" && d.waiting {
		// Never replace a live verification prompt with a fresh login QR.
		if res := d.evalIdentity(d.Page.Context(ctx).Timeout(2 * time.Second)); res.State == "verify" {
			return social.Fail("verification", "account", "请先完成当前验证。")
		}
		d.waiting = false
	}
	d.status = d.identity(ctx)
	if d.status.Account != "" || d.status.Stage == "connect" {
		d.waiting = false
	}
	if d.status.Stage == "connect" {
		d.Stop()
	}
	return d.status
}

func (d *Session) Unread(ctx context.Context, c social.Command) social.Result {
	page := d.Page.Context(ctx).Timeout(6 * time.Second)
	defer page.CancelTimeout()
	for page.GetContext().Err() == nil {
		v, e := page.Eval(d.Notice, d.Origin)
		if e == nil && !v.Value.Nil() {
			return social.DataResult(c.Account, map[string]any{"has_indicator": v.Value.Bool()})
		}
		time.Sleep(250 * time.Millisecond)
	}
	return social.PageError()
}
