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
		social.Publication("发布本人 MP4 视频。必须指定公开可见，设为不显示位置并立即发表。", site.ValidatePost, creator.NormalizePost).EquivalentPosts(creator.EquivalentPosts),
	}}
}

func New(root, chrome string, writes bool) social.Session {
	d := creator.New(Site(), root, chrome, writes)
	d.Operations = social.Legacy{
		"check_login_status": d.LoginStatus,
		"get_login_qrcode":   d.LoginQR,
		"list_feeds":         d.ListPosts,
		"search_feeds":       d.SearchPosts,
		"get_feed_detail":    d.PostDetail,
		"get_note_stats":     d.PostStats,
		"get_unread_count":   d.Unread,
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
