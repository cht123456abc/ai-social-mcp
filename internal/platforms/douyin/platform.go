package douyin

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type reviewInput struct {
	creator.VideoEvidence
	Published string `json:"published"`
}

func Platform() social.Platform {
	p := Site().Registration("发布本人 MP4 视频。必须指定公开可见或仅自己可见。")
	p.DisplayName = "抖音"
	p.Capabilities[0] = social.WithReview[reviewInput](p.Capabilities[0], "原参数与作品显示的发布时间。card_ 是私密视频本地凭据，不能用作作品 ID。")
	return p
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
		QRSelector: "div", QRText: "如何扫码", PublicVisibility: "公开可见", PrivateVisibility: "仅自己可见", SupportsPreflight: true, PrivateCardReceipt: true, Verification: verification,
		ReplacementUpload: `[class*="preview-button-"] > [class*="upload-btn-"] > input[type=file][class*="upload-btn-input-"]`,
		Button:            "发布", EditPath: "/creator-micro/content/post/video", EditQuery: "?enter_from=publish_page", Read: posts, Editor: publish}
}
