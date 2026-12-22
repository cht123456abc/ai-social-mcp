package wechat_channels

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	return Site().Registration("发布本人 MP4 视频。必须指定公开可见，设为不显示位置并立即发表。", []string{"channels.weixin.qq.com", "weixin.qq.com", "qq.com"})
}

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

func Site() creator.Site {
	return creator.Site{Platform: "wechat_channels", Origin: "https://channels.weixin.qq.com", Home: "/platform", List: "/platform/post/list", Upload: "/platform/post/create",
		ProfileSelector: `.finder-card.finder-info,.account-info,header`, HandlePattern: `视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)`,
		QRSelector: ".login-qrcode-wrap .qrcode-wrap iframe", QRSwitchSelector: "button.js_switchToNormal", UploadEntryButton: "发表视频", Frame: true,
		Button: "发表", EditPath: "/platform/post/create", Read: posts, Editor: publish}
}
