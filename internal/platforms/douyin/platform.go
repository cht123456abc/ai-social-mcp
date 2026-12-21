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
		social.Read("post.own.list", "本人当前作品页，默认最多五条。", social.Self, creator.ValidateList, site.ListPosts).LegacyRead("list_feeds"),
		social.Read("post.own.search", "在本人当前作品页按标题搜索，最多五条。", social.Self, creator.ValidateSearch, site.SearchPosts).LegacyRead("search_feeds"),
		social.Read("post.detail", "核对本人作品页指定作品的详情。", social.Self, creator.ValidateDetail, site.PostDetail).LegacyRead("get_feed_detail"),
		social.Read("post.stats", "本人当前作品页可读取的单条作品指标。", social.Self, creator.ValidateStats, site.PostStats).LegacyRead("get_note_stats"),
		social.Read("notification.unread", "本人未读提示是否可见，不提供未读数。", social.Self, creator.NoArgs, site.Unread).LegacyRead("get_unread_count"),
		social.Publication("发布本人 MP4 视频。必须指定公开可见或仅自己可见。", site.ValidatePost, creator.NormalizePost).EquivalentPosts(social.EditorLineEndings),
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
