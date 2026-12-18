package wechat_channels

import (
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	_ "embed"
)

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

func Site() creator.Site {
	return creator.Site{Platform: "wechat_channels", Origin: "https://channels.weixin.qq.com", Home: "/platform", List: "/platform/post/list", Upload: "/platform/post/create",
		ProfileSelector: `.finder-card.finder-info,.account-info,header`, HandlePattern: `视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)`,
		NameSelector: `.finder-card.finder-info .finder-nickname`,
		QRSelector: ".login-qrcode-wrap .qrcode-wrap iframe", QRSwitchSelector: "button.js_switchToNormal", UploadEntryButton: "发表视频", Frame: true, Delete: true,
		Notice: `origin=>{if(location.origin!==origin)return null
 const docs=[document,...Array.from(document.querySelectorAll('iframe'),f=>f.contentDocument).filter(Boolean)]
 const box=docs.map(d=>d.querySelector('.notifications-card')).find(Boolean)
 return box?Array.from(box.querySelectorAll('.unread-dot')).some(e=>e.offsetWidth):null}`,
		Button: "发表", EditPath: "/platform/post/create", Read: posts, Editor: publish}
}

func New(root, chrome string, writes bool) social.Driver {
	return creator.New(Site(), root, chrome, writes)
}
