package douyin

import (
	_ "embed"

	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	return Site().Registration("发布本人 MP4 视频。必须指定公开可见或仅自己可见。")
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
		QRSelector: "div", QRText: "如何扫码", Private: true, PrivateCardReceipt: true, Verification: verification,
		ReplacementUpload: `[class*="preview-button-"] > [class*="upload-btn-"] > input[type=file][class*="upload-btn-input-"]`,
		Button:            "发布", EditPath: "/creator-micro/content/post/video", EditQuery: "?enter_from=publish_page", Read: posts, Editor: publish}
}
