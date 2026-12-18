package browser

import (
	"context"
	"slices"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// CDPDriver provides a zero-code, isolated Chrome session for exploring or
// onboarding a new platform via the built-in smart browser (and optional opt-in CDP).
type CDPDriver struct {
	*Session
	platform string
	profile  string
}

func NewCDPDriver(platform, root, chrome string) *CDPDriver {
	s := New(root, platform+"-profile", chrome)
	s.PlatformName = platform
	return &CDPDriver{
		Session:  s,
		platform: platform,
	}
}

func (d *CDPDriver) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.SetProfileSuffix(alias)
}

func (d *CDPDriver) Source() string { return d.platform + "-browser" }

func (d *CDPDriver) Supports(op string) bool {
	return op == social.Inspect || op == "browser_cdp" || op == "release_session" || social.IsBrowserOp(op)
}

func (d *CDPDriver) Prepare(_ context.Context, _ social.Command) social.Result {
	d.Acquire(0)
	data := map[string]any{
		"mode":           "browser_only",
		"writes_enabled": false,
	}
	if d.profile != "" {
		data["profile"] = d.profile
	}
	r := social.DataResult("", data)
	caps := append([]string{"browser_cdp", "release_session"}, social.BrowserOps()...)
	slices.Sort(caps)
	r.Capabilities = caps
	r.Advice = "该平台为内置智能层探索模式，直接用 social_browser(open/snapshot/screenshot/act) 即可零依赖操作，高频稳定后可固化为确定层驱动。"
	return r
}

func (d *CDPDriver) Perform(_ context.Context, _ social.Command) social.Result {
	return social.Unsupported()
}
