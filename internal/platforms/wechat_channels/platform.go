package wechat_channels

import (
	_ "embed"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	return Site().Registration("发布本人 MP4 视频。仅支持立即公开发表，不显示位置。用户未指定范围时填「公开可见」，指定私密时停止。")
}

const shadowHost = "wujie-app[data-wujie-id]"

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

func Site() creator.Site {
	return creator.Site{Platform: "wechat_channels", Origin: "https://channels.weixin.qq.com", Home: "/platform", List: "/platform/post/list", Upload: "/platform/post/create",
		ProfileSelector: `.finder-card.finder-info,.account-info,header`, HandlePattern: `视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)`,
		QRSelector: ".login-qrcode-wrap .qrcode-wrap iframe", QRSwitchSelector: "button.js_switchToNormal", UploadEntryButton: "发表视频", Frame: true, ShadowHost: shadowHost,
		WatchReceipt:      watchReceipt,
		ReplacementUpload: ".ant-upload-drag .ant-upload-btn > input[type=file][multiple]",
		LoginGrace:        1500 * time.Millisecond,
		Button:            "发表", EditPath: "/platform/post/create", Read: posts, Editor: publish}
}
