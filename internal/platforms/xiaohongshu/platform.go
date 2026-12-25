package xiaohongshu

import (
	"errors"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const home = "https://www.xiaohongshu.com/"

func Platform() social.Platform {
	return social.Platform{
		Name: "xiaohongshu", Home: home,
		ReadPages: []string{managerURL}, WritePage: managerURL, PagePolicy: managerPolicy, PageRequest: managerRequest, Review: review,
		Identify: identify, QR: loginQRCode,
		Capabilities: []social.Capability{
			social.Write(publication.Action, "发布本人图文或视频，保留可见范围、原创与 AI 声明。未确认时用 social_task 传 verify={} 复核。", validatePost, prepare).
				WithSubmitOrigin("https://"+creatorHost+"/").
				WithUploadOrigins("https://ros-upload.xiaohongshu.com/", "https://ros-upload-d4.xhscdn.com/"),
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
		if !social.Valid(tag, 128) || publication.Topic(tag) == "" {
			return errors.New("invalid tag")
		}
	}
	return nil
}
