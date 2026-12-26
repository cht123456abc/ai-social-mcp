package wechat_channels

import (
	_ "embed"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type reviewInput struct {
	creator.VideoEvidence
	Published string `json:"published,omitempty"`
}

func Platform() social.Platform {
	p := Site().Registration("发布本人 MP4 视频。仅支持立即公开发表，不显示位置。用户未指定范围时填「公开可见」，指定私密或定时时停止。")
	p.DisplayName = "视频号"
	p.Capabilities[0] = social.WithReview[reviewInput](p.Capabilities[0], "原参数和作品显示的发布时间。回执延迟且编辑器无作品 ID 时可先省略时间。旧任务 matched_receipt 仅表示匹配，仍未知。")
	return p
}

const shadowHost = "wujie-app[data-wujie-id]"

//go:embed posts.js
var posts string

//go:embed publish.js
var publish string

func Site() creator.Site {
	return creator.Site{Platform: "wechat_channels", PublicVisibility: "公开可见", SupportsPreflight: true, Origin: "https://channels.weixin.qq.com", Home: "/platform", List: "/platform/post/list", Upload: "/platform/post/create",
		ProfileSelector: `.finder-card.finder-info,.account-info,header`, HandlePattern: `视频号\s*(?:ID|id|帐号|账号)\s*[:：]\s*([\w.@-]+)`,
		QRSelector: ".login-qrcode-wrap .qrcode-wrap iframe", QRSwitchSelector: "button.js_switchToNormal", UploadEntryButton: "发表视频", Frame: true, ShadowHost: shadowHost,
		WatchReceipt:      watchReceipt,
		ReplacementUpload: ".ant-upload-drag .ant-upload-btn > input[type=file][multiple]",
		LoginGrace:        1500 * time.Millisecond,
		Button:            "发表", EditPath: "/platform/post/create", Read: posts, Editor: publish}
}
