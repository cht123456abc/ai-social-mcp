package douyin

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	site := Site()
	return social.Platform{Name: site.Platform, Home: site.Origin + "/", Open: New, Identify: site.Identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人抖音号与可读取的昵称。", social.Self, creator.NoArgs, creator.ReadProfile).LegacyRead("get_my_profile"),
		social.Publication("发布本人 MP4 视频。必须指定公开可见或仅自己可见。", site.ValidatePost, creator.NormalizePost).EquivalentPosts(creator.EquivalentPosts),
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

//go:embed verify.js
var verification string

func Site() creator.Site {
	return creator.Site{Platform: "douyin", Origin: "https://creator.douyin.com", Home: "/creator-micro/home", List: "/creator-micro/content/manage", Upload: "/creator-micro/content/upload",
		ProfileSelector: `[class*="unique_id-"],header,aside,[class*="user-info"]`, HandlePattern: `抖音号\s*[:：]\s*([\w.-]+)`,
		NameSelector: `div[class^="name-"]`,
		QRSelector:   "div", QRText: "如何扫码", Private: true, Verification: verification,
		Notice: `origin=>{if(location.origin!==origin)return null
 const bell=document.querySelector('button[aria-label="通知"]')
 return bell?!!bell.querySelector('[class*="entryDot-"]')?.offsetWidth:null}`,
		Button: "发布", EditPath: "/creator-micro/content/post/video", Read: posts, Editor: publish}
}
