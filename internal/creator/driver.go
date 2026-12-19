// Package creator manages the common creator-center workflow. Sites own their DOM contracts.
package creator

import (
	"context"
	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"os"
	"slices"
	"strings"
	"time"
)

type Site struct {
	// ReadChannel handles creator dashboards with multiple paginated content tabs.
	ReadChannel                                                      func(page *rod.Page, origin, handle string, c social.Command) social.Result
	Platform, Origin, LoginOrigin, Home, List, Upload                string
	ProfileSelector, HandlePattern, NameSelector, QRSelector, QRText string
	QRSwitchSelector, UploadEntryButton, LoginAdvice                 string
	Identity, Read, Editor, Button, EditPath, Verification           string
	Notice                                                           string
	Private                                                          bool
	Frame                                                            bool
	Delete                                                           bool
}
type Driver struct {
	*browser.Session
	Site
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

func (d *Driver) fillWindow() time.Duration { return durationOr(d.fillTimeout, 20*time.Second) }
func (d *Driver) configureWindow() time.Duration {
	return durationOr(d.configureTimeout, 75*time.Second)
}
func (d *Driver) submitWindow() time.Duration  { return durationOr(d.submitTimeout, 25*time.Second) }
func (d *Driver) receiptWindow() time.Duration { return durationOr(d.receiptTimeout, 60*time.Second) }
func (d *Driver) receiptStep() time.Duration   { return durationOr(d.receiptInterval, 2*time.Second) }
func (d *Driver) pollStep() time.Duration      { return durationOr(d.pollInterval, 500*time.Millisecond) }

func New(site Site, root, chrome string, writes bool) *Driver {
	s := browser.New(root, site.Platform+"-profile", chrome)
	s.PlatformName = site.Platform
	d := &Driver{Site: site, Session: s, slot: site.Platform, writes: writes}
	d.OnStop = func() { d.waiting = false }
	d.OnCDP = func() { d.waiting = false }
	return d
}

// SetProfile isolates a secondary account profile in its own browser data directory
// and platform slot while preserving the base platform identity prefix.
func (d *Driver) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.slot = d.Platform + ":" + alias
	d.SetProfileSuffix(alias)
}
func (d *Driver) Release() {
	if d.asset != "" {
		os.Remove(d.asset)
		d.asset = ""
	}
	if d.waiting || d.status.Data["logged_in"] == false {
		d.TTL = 20 * time.Minute
	}
	d.Session.Release()
}
func (d *Driver) Source() string { return d.Platform + "-rod" }

func (d *Driver) loginOrigin() string {
	if d.LoginOrigin != "" {
		return d.LoginOrigin
	}
	return d.Origin
}

func (d *Driver) hasWrites() bool {
	return (d.Upload != "" && d.Editor != "") || d.Delete
}

func (d *Driver) supportedActions() []string {
	actions := append([]string{
		"check_login_status", "release_session", "browser_cdp",
		"get_my_profile", "list_feeds", "get_feed_detail", "search_feeds", "get_note_stats",
	}, social.BrowserOps()...)
	if d.ReadChannel != nil {
		actions = append(actions, "get_creator_stats")
	}
	if d.QRSelector != "" {
		actions = append(actions, "get_login_qrcode")
	}
	if d.Notice != "" {
		actions = append(actions, "get_unread_count")
	}
	if d.Upload != "" && d.Editor != "" {
		actions = append(actions, "publish_with_video")
	}
	if d.Delete {
		actions = append(actions, "delete_post")
	}
	return actions
}

func (d *Driver) Supports(op string) bool {
	return op == social.Inspect || slices.Contains(d.supportedActions(), op)
}

// Inspect only the creator's own profile. Never infer identity from a nickname.
const profile = `(argumentsOrigin,loginOrigin,selector,pattern)=> {
 if(location.origin!==argumentsOrigin&&location.origin!==loginOrigin) return ''
 const text=document.body?.innerText||''
 if(/安全验证|请完成验证|接收短信验证码/.test(text))return '!verify'
 if(location.origin!==argumentsOrigin||/扫码登录|扫码登陆|扫码使用|扫描二维码|微信扫码|手机号登录|登录即代表/.test(text)||/login/.test(location.pathname))return '!login'
 const re=new RegExp(pattern,'g')
 const regions=document.querySelectorAll(selector)
 const ids=[...new Set(Array.from(regions).flatMap(e=>Array.from(e.innerText.matchAll(re),m=>m[1])))]
 return ids.length===1?ids[0]:''
}`

// Read display nickname for operator clarity only; never use it for identity.
const displayName = `sel=>{
 const names=[...new Set([...document.querySelectorAll(sel)]
   .filter(e=>e.getClientRects().length)
   .map(e=>(e.innerText||'').trim())
   .filter(Boolean))]
 return names.length===1?names[0]:''
}`

type identityProbe struct {
	State    string `json:"state"`
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
}

func (d *Driver) evalIdentity(p *rod.Page) identityProbe {
	if d.Identity != "" {
		v, err := p.Eval(d.Identity, d.Origin, d.loginOrigin())
		if err != nil {
			return identityProbe{}
		}
		// Unmarshal directly without calling v.Value.Nil() first (gson parses/consumes on Nil()).
		var out identityProbe
		if v.Value.Unmarshal(&out) == nil {
			out.ID = strings.TrimSpace(out.ID)
			out.Nickname = strings.TrimSpace(out.Nickname)
			return out
		}
		return identityProbe{}
	}
	v, err := p.Eval(profile, d.Origin, d.loginOrigin(), d.ProfileSelector, d.HandlePattern)
	if err != nil {
		return identityProbe{}
	}
	raw := v.Value.Str()
	switch raw {
	case "":
		return identityProbe{}
	case "!verify":
		return identityProbe{State: "verify"}
	case "!login":
		return identityProbe{State: "login"}
	default:
		out := identityProbe{State: "ok", ID: raw}
		if d.NameSelector != "" {
			if nv, ne := p.Eval(displayName, d.NameSelector); ne == nil {
				out.Nickname = strings.TrimSpace(nv.Value.Str())
			}
		}
		return out
	}
}

func (d *Driver) identity(ctx context.Context) social.Result {
	return d.readIdentity(ctx, d.Page)
}
func (d *Driver) readIdentity(ctx context.Context, page *rod.Page) social.Result {
	p := page.Context(ctx).Timeout(18 * time.Second)
	if !(page == d.Page && d.waiting) && p.Navigate(d.Origin+d.Home) != nil {
		return social.Fail("navigation", "connect", "检查创作者中心网络连接。")
	}
	var res identityProbe
	for p.GetContext().Err() == nil {
		if browser.CheckRoute(p) == browser.RouteVerification {
			return social.Fail("verification", "account", "平台跳转至安全验证页，暂停操作。")
		}
		res = d.evalIdentity(p)
		if res.State != "" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	switch res.State {
	case "verify":
		return social.Fail("verification", "account", "平台要求额外验证，暂停登录。")
	case "ok":
		if res.ID == "" {
			return social.Fail("identity_unknown", "account", "未读取到唯一账号标识，请检查创作者中心。")
		}
	case "login":
	default:
		return social.Fail("identity_unknown", "account", "未读取到唯一账号标识，请检查创作者中心。")
	}
	logged := res.State == "ok"
	writesEnabled := d.writes && d.hasWrites()
	data := map[string]any{"logged_in": logged, "writes_enabled": writesEnabled}
	if d.profile != "" {
		data["profile"] = d.profile
	}
	r := social.DataResult("", data)
	r.Capabilities = social.FilterCapabilities(d.supportedActions(), logged, writesEnabled)
	if logged {
		r.Account = d.Platform + "_" + social.Digest(res.ID)[:24]
		r.Data["handle"] = res.ID
		if res.Nickname != "" && len(res.Nickname) <= 128 {
			r.Data["nickname"] = res.Nickname
		}
	} else if d.LoginAdvice != "" {
		r.Advice = d.LoginAdvice
	} else {
		r.Advice = "使用 social_account 的 qr 动作在当前会话扫码。"
	}
	return r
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

func (d *Driver) Prepare(ctx context.Context, c social.Command) social.Result {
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
func (d *Driver) Perform(ctx context.Context, c social.Command) social.Result {
	switch c.Op {
	case "get_login_qrcode":
		if d.status.Account == "" {
			d.waiting = true
			return d.qr(ctx)
		}
		return d.status
	case "get_unread_count":
		page := d.Page.Context(ctx).Timeout(6 * time.Second)
		for page.GetContext().Err() == nil {
			v, e := page.Eval(d.Notice, d.Origin)
			if e == nil && !v.Value.Nil() {
				return social.DataResult(c.Account, map[string]any{"has_indicator": v.Value.Bool()})
			}
			time.Sleep(250 * time.Millisecond)
		}
		return social.PageError()
	case "list_feeds", "get_feed_detail", "search_feeds", "get_note_stats", "get_creator_stats":
		if d.ReadChannel != nil {
			handle, _ := d.status.Data["handle"].(string)
			return d.ReadChannel(d.Page.Context(ctx), d.Origin, handle, c)
		}
		return d.posts(ctx, c)
	case "delete_post":
		listPath := d.resolveListPath()
		if listPath == "" {
			return social.Fail("identity_unknown", "account", "未读取到账号句柄，无法定位作品页。")
		}
		return browser.DeletePost(d.Page.Context(ctx), c, d.Origin, listPath, d.Read)
	case "publish_with_video":
		return d.publish(ctx, c)
	default:
		return d.status
	}
}
