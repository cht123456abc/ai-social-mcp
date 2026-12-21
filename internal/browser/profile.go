package browser

import (
	"context"
	"slices"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// ProfileSession provides a zero-code, isolated Chrome session for exploring or
// onboarding a new platform via the built-in smart browser (and optional opt-in CDP).
type ProfileSession struct {
	*Session
	AllowWrites bool
	platform    string
	profile     string
}

func NewProfile(platform, root, chrome string) *ProfileSession {
	s := New(root, platform+"-profile", chrome)
	s.PlatformName = platform
	return &ProfileSession{
		Session:  s,
		platform: platform,
	}
}

func (d *ProfileSession) SetProfile(alias string) {
	if alias == "" {
		return
	}
	d.profile = alias
	d.SetProfileSuffix(alias)
}

func (d *ProfileSession) Source() string { return d.platform + "-browser" }

func (d *ProfileSession) Prepare(_ context.Context, _ social.Command) social.Result {
	d.Acquire(0)
	data := map[string]any{
		"mode":           "browser_only",
		"writes_enabled": d.AllowWrites,
	}
	if d.profile != "" {
		data["profile"] = d.profile
	}
	r := social.DataResult("", data)
	caps := append([]string{"browser_cdp", "release_session"}, social.BrowserOps()...)
	slices.Sort(caps)
	r.Capabilities = caps
	r.Advice = "该平台为内置智能层探索模式，直接用 social_browser(open/snapshot/screenshot/act) 即可零依赖操作，高频稳定后可经授权固化为能力。"
	return r
}

func (d *ProfileSession) WritesEnabled() bool { return d.AllowWrites }
