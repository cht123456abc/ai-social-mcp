package xiaohongshu

import (
	"errors"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const home = "https://www.xiaohongshu.com/"

func Platform() social.Platform {
	return social.Platform{
		Name: "xiaohongshu", DisplayName: "小红书", Home: home,
		ReadPages: []string{managerURL}, Review: review,
		Identify: identify, QR: loginQRCode,
		BrowserActions: []social.BrowserAction{{
			Business: "video.delete", URL: managerURL, PagePolicy: managerPolicy, PageRequest: managerRequest, AllowResume: true,
			Summary: "仅删除指定本人视频。每条独立 key，authorize 传本人 account、确认和有序 values，不传文件。完整标题，发布时间 YYYY-MM-DD HH:mm，两个 ID 从本人主页笔记链接核对。确认框标题唯一才提交。",
			Values:  []string{"video_id", "title", "published", "owner_id"},
			Verify:  "同一 grant，不传 text 或 url。本人主页和管理页仅目标消失，其他笔记不变。",
			Resume:  "先查原任务。仅未尝试提交且目标仍在、授权有效、摘要与两页均匹配时，沿用原 key、账号和参数，authorize.resume_task 传原任务号。",
		}},
		Capabilities: []social.Capability{
			social.WithReview[struct{}](social.Write(publication.Action, "发布本人图文或视频。默认公开，标题非空且 ≤300 字节，正文 ≤8000 字节，最多 10 个话题，每个 ≤128 字节。", validatePost, prepare), "传空对象 {}，须有提交关联作品证据。").
				WithSubmitOrigin("https://"+creatorHost+"/").
				WithUploadOrigins("https://ros-upload.xiaohongshu.com/", "https://ros-upload-d4.xhscdn.com/"),
		},
	}
}

func validatePost(in Post) error {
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
		if !social.Valid(tag, 128) || topic(tag) == "" {
			return errors.New("invalid tag")
		}
	}
	return nil
}
