package youtube

import (
	_ "embed"
	"errors"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人当前 YouTube Studio 频道 ID 与频道名称。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
		social.Read("post.own.list", "列出本人频道的视频、Shorts 和直播，附频道概览。省略 limit 或为 0 时返回全部。", social.Self, creator.ValidateList, list).LegacyRead("list_feeds"),
		social.Read("post.own.search", "按标题搜索本人频道的视频、Shorts 和直播，最多返回五条。", social.Self, creator.ValidateSearch, search).LegacyRead("search_feeds"),
		social.Read("post.detail", "本人频道视频的标题、发布日期、可见范围、类型与指标。", social.Self, creator.ValidateDetail, detail).LegacyRead("get_feed_detail"),
		social.Read("post.stats", "本人频道单个视频可读取的播放、评论和点赞数。", social.Self, creator.ValidateStats, videoStats).LegacyRead("get_note_stats"),
		social.Read("account.stats", "本人频道近 28 天概览及现有视频汇总。", social.Self, validateDays, channelStats).LegacyRead("get_creator_stats"),
	}}
}

const dashboardDays = 28

type channelInput struct {
	Days int `json:"days,omitempty" jsonschema:"仅支持 28 天，省略或 0 时为 28 天"`
}

func validateDays(in channelInput) error {
	if in.Days != 0 && in.Days != dashboardDays {
		return errors.New("invalid dashboard days")
	}
	return nil
}

func New(root, chrome string, _ bool) social.Session {
	d := creator.New(Site(), root, chrome, false)
	d.Operations = social.Legacy{"check_login_status": d.LoginStatus}
	return d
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
