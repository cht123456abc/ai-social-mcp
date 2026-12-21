package wechat_channels

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人视频号 ID 与可读取的昵称。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
		social.Read("post.own.list", "本人当前作品页，默认最多五条。", social.Self, creator.ValidateList, site.ListPosts).LegacyRead("list_feeds"),
		social.Read("post.own.search", "在本人当前作品页按标题搜索，最多五条。", social.Self, creator.ValidateSearch, site.SearchPosts).LegacyRead("search_feeds"),
		social.Read("post.detail", "核对本人作品页指定作品的详情。", social.Self, creator.ValidateDetail, site.PostDetail).LegacyRead("get_feed_detail"),
		social.Read("post.stats", "本人当前作品页可读取的单条作品指标。", social.Self, creator.ValidateStats, site.PostStats).LegacyRead("get_note_stats"),
		social.Read("notification.unread", "本人未读提示是否可见，不提供未读数。", social.Self, creator.NoArgs, site.Unread).LegacyRead("get_unread_count"),
		social.Publication("发布本人 MP4 视频。必须指定公开可见，设为不显示位置并立即发表。", site.ValidatePost, creator.NormalizePost).EquivalentPosts(social.EditorLineEndings),
	}}
}

func New(root, chrome string, writes bool) social.Session {
	d := creator.New(Site(), root, chrome, writes)
	d.Operations = social.Legacy{
		"check_login_status": d.LoginStatus,
		"get_login_qrcode":   d.LoginQR,
		"delete_post":        d.DeletePost,
	}
	return &creator.VideoSession{Session: d}
}

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

func Site() creator.Site {
	return creator.Site{Platform: "wechat_channels", Origin: "https://channels.weixin.qq.com", Home: "/platform", List: "/platform/post/list", Upload: "/platform/post/create",
		ProfileSelector: `.finder-card.finder-info,.account-info,header`, HandlePattern: `视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)`,
		NameSelector: `.finder-card.finder-info .finder-nickname`,
		QRSelector:   ".login-qrcode-wrap .qrcode-wrap iframe", QRSwitchSelector: "button.js_switchToNormal", UploadEntryButton: "发表视频", Frame: true,
		Notice: `origin=>{if(location.origin!==origin)return null
 const docs=[document,...Array.from(document.querySelectorAll('iframe'),f=>f.contentDocument).filter(Boolean)]
 const box=docs.map(d=>d.querySelector('.notifications-card')).find(Boolean)
 return box?Array.from(box.querySelectorAll('.unread-dot')).some(e=>e.offsetWidth):null}`,
		Button: "发表", EditPath: "/platform/post/create", Read: posts, Editor: publish}
}
