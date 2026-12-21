package douyin

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Platform() social.Platform {
	return social.Platform{Name: "douyin", Home: "https://creator.douyin.com/", Capabilities: []social.Capability{
		social.Publication("发布本人 MP4 视频。必须指定公开可见或仅自己可见。", validatePost, normalizePost).EquivalentPosts(equivalentPosts),
	}}
}

type post struct {
	Title      string `json:"title"`
	Content    string `json:"content,omitempty"`
	Video      string `json:"video"`
	Visibility string `json:"visibility" jsonschema:"公开可见或仅自己可见"`
}

func validatePost(in post) error {
	if !strings.EqualFold(filepath.Ext(in.Video), ".mp4") || strings.ContainsAny(in.Title, "\r\n") || (in.Visibility != "公开可见" && in.Visibility != "仅自己可见") {
		return errors.New("invalid video or visibility")
	}
	return nil
}
func normalizePost(in post) (social.Video, social.Options) {
	return social.Video{Title: in.Title, Content: in.Content, Video: in.Video}, social.Options{Visibility: in.Visibility}
}

func equivalentPosts(c social.Command) []social.Command {
	c.Media.Content = strings.ReplaceAll(strings.ReplaceAll(c.Media.Content, "\r\n", "\n"), "\r", "\n")
	return []social.Command{c}
}
