package youtube

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人当前 YouTube Studio 频道 ID 与频道名称。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
	}}
}

const dashboardDays = 28

type session struct{ *creator.Session }

func New(root, chrome string, _ bool) social.Session {
	d := &session{creator.New(Site(), root, chrome, false)}
	d.Operations = social.Legacy{
		"check_login_status": d.LoginStatus,
		"list_feeds":         d.list,
		"search_feeds":       d.search,
		"get_feed_detail":    d.detail,
		"get_note_stats":     d.videoStats,
		"get_creator_stats":  d.channelStats,
	}
	return d
}

func (d *session) ValidateLegacy(c *social.Command) social.Result {
	if c.Op == "get_creator_stats" {
		if c.Days != 0 && c.Days != dashboardDays {
			return social.Fail("invalid_input", "validate", "YouTube Studio 仅支持过去 28 天的频道概览。")
		}
		c.Days = dashboardDays
	}
	return social.Success()
}

//go:embed studio.js
var studio string

func Site() creator.Site {
	return creator.Site{
		Platform: "youtube", Origin: "https://studio.youtube.com", LoginOrigin: "https://accounts.google.com", Home: "/",
		LoginAdvice: `用 social_browser(platform="youtube",action="open",url="https://studio.youtube.com/",headed=true) 在独立窗口完成登录。`,
		Identity:    studio,
	}
}
