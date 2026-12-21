// Package legacyconfig preserves v2 environment prefixes, browser allowlists
// and probe URLs. New connected platforms do not need a row in this table.
package legacyconfig

// PlatformMeta describes a built-in platform's static metadata shared across
// profile registration, smart-browser domain allowlists, verification, and tests.
type PlatformMeta struct {
	Name           string
	EnvPrefix      string
	Source         string
	VerifyHome     string
	AllowedDomains []string
	HasWrites      bool
}

// BuiltinPlatforms is the single source of truth for built-in platforms.
var BuiltinPlatforms = []PlatformMeta{
	{
		Name:           "xiaohongshu",
		EnvPrefix:      "AI_SOCIAL_XHS",
		Source:         "xhs-rod",
		VerifyHome:     "https://www.xiaohongshu.com/explore",
		AllowedDomains: []string{"xiaohongshu.com", "xhscdn.com"},
		HasWrites:      true,
	},
	{
		Name:           "douyin",
		EnvPrefix:      "AI_SOCIAL_DOUYIN",
		Source:         "douyin-rod",
		VerifyHome:     "https://creator.douyin.com/",
		AllowedDomains: []string{"douyin.com", "iesdouyin.com", "bytedance.com", "oceanengine.com"},
		HasWrites:      true,
	},
	{
		Name:           "wechat_channels",
		EnvPrefix:      "AI_SOCIAL_CHANNELS",
		Source:         "wechat_channels-rod",
		VerifyHome:     "https://channels.weixin.qq.com/platform",
		AllowedDomains: []string{"channels.weixin.qq.com", "weixin.qq.com", "qq.com"},
		HasWrites:      true,
	},
	{
		Name:           "bilibili",
		EnvPrefix:      "AI_SOCIAL_BILIBILI",
		Source:         "bilibili-rod",
		VerifyHome:     "https://member.bilibili.com/platform/home",
		AllowedDomains: []string{"bilibili.com", "biligame.com", "hdslb.com"},
		HasWrites:      false,
	},
	{
		Name:           "x",
		EnvPrefix:      "AI_SOCIAL_X",
		Source:         "x-rod",
		VerifyHome:     "https://x.com/home",
		AllowedDomains: []string{"x.com", "twitter.com", "twimg.com", "t.co"},
		HasWrites:      false,
	},
	{
		Name:           "youtube",
		EnvPrefix:      "AI_SOCIAL_YOUTUBE",
		Source:         "youtube-rod",
		VerifyHome:     "https://studio.youtube.com/",
		AllowedDomains: []string{"youtube.com", "accounts.google.com"},
	},
}

// Platforms lists the built-in platform identifiers derived from BuiltinPlatforms.
var Platforms = func() []string {
	out := make([]string, len(BuiltinPlatforms))
	for i, p := range BuiltinPlatforms {
		out[i] = p.Name
	}
	return out
}()

// LookupPlatform returns static metadata for a built-in platform.
func LookupPlatform(name string) (PlatformMeta, bool) {
	for _, p := range BuiltinPlatforms {
		if p.Name == name {
			return p, true
		}
	}
	return PlatformMeta{}, false
}

// The original directory exists even when its platform is switched off.
const XHSProfile = "xhs-profile"

func ReservedProfile(name string) bool {
	return name+"-profile" == XHSProfile
}
