package xiaohongshu

import (
	"errors"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const home = "https://www.xiaohongshu.com/"

func Platform() social.Platform {
	return social.Platform{
		Name: "xiaohongshu", Home: home,
		Domains:  []string{"www.xiaohongshu.com", creatorHost},
		Identify: identify, QR: loginQRCode,
		Capabilities: []social.Capability{
			social.Write("post.publish", "发布本人图文或视频，保留可见范围、原创与 AI 声明。", validatePost, prepare).
				WithSubmitOrigin("https://" + creatorHost + "/"),
		},
	}
}

func validatePost(in publication.Post) error {
	if !social.Valid(in.Title, 300) || len(in.Content) > 8000 || len(in.Tags) > 10 || len(in.Images) > 18 {
		return errors.New("invalid title, content, tags or image count")
	}
	if (in.Video != "") == (len(in.Images) > 0) {
		return errors.New("choose images or video")
	}
	switch in.Visibility {
	case "", "公开可见", "仅自己可见", "仅互关好友可见":
	default:
		return errors.New("invalid visibility")
	}
	for _, tag := range in.Tags {
		if !social.Valid(tag, 128) || strings.TrimSpace(strings.TrimLeft(tag, "#")) == "" {
			return errors.New("invalid tag")
		}
	}
	return nil
}
