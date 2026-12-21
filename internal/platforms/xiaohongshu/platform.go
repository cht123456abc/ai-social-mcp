package xiaohongshu

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

const home = "https://www.xiaohongshu.com/"

func Platform() social.Platform {
	return social.Platform{Name: "xiaohongshu", Home: home, Identify: identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人昵称与粉丝显示值。指定 tab 时附当前页最多五条笔记。", social.Self, validateProfile, profile).LegacyRead("get_my_profile"),
		social.Read("post.list", "当前账号的首页推荐，最多五条。", social.Self, validateList, list).LegacyRead("list_feeds"),
		social.Publication("发布本人图文或视频，保留可见范围、原创与 AI 声明。", validatePost, normalizePost).EquivalentPosts(equivalentPosts),
	}}
}

type profileInput struct {
	Tab string `json:"tab,omitempty" jsonschema:"note、fav 或 liked"`
}

func validateProfile(in profileInput) error {
	switch in.Tab {
	case "", "note", "fav", "liked":
		return nil
	}
	return errors.New("invalid tab")
}

func identify(ctx context.Context, page *rod.Page) social.Result {
	logged, err := checkLogin(ctx, page)
	if err != nil {
		return browserFailure(err)
	}
	if !logged {
		return browserFailure(errLoginRequired)
	}
	me, err := currentUser(ctx, page)
	if err != nil || !social.Valid(me.UserID, 128) {
		return social.Fail("identity_unknown", "account", "未取得稳定登录 ID。")
	}
	return social.DataResult(me.UserID, nil)
}

func (d *rodDriver) BindReferences(id string) func(string, string, string) {
	if d.owner != id {
		clear(d.tokens)
		d.owner = id
	}
	return d.remember
}

type post struct {
	Title      string   `json:"title"`
	Content    string   `json:"content,omitempty"`
	Video      string   `json:"video,omitempty" jsonschema:"与 images 二选一"`
	Images     []string `json:"images,omitempty" jsonschema:"最多 18 张，与 video 二选一"`
	Tags       []string `json:"tags,omitempty"`
	Visibility string   `json:"visibility,omitempty" jsonschema:"公开可见、仅自己可见或仅互关好友可见"`
	Original   bool     `json:"is_original,omitempty"`
	AI         bool     `json:"is_ai_generated,omitempty"`
}

func validatePost(in post) error {
	if (in.Video != "") == (len(in.Images) > 0) {
		return errors.New("choose images or video")
	}
	return nil
}
func normalizePost(in post) (social.Video, social.Options) {
	return social.Video{Title: in.Title, Content: in.Content, Video: in.Video, Tags: in.Tags}, social.Options{Images: in.Images, Visibility: in.Visibility, Original: in.Original, AI: in.AI}
}
func (d *rodDriver) Publish(ctx context.Context, c social.Command) social.Result {
	return d.publish(ctx, c)
}

// The editor removes topic prefixes and normalizes newlines. Keep the
// original v2 ID and check the corresponding editor text and audience.
func equivalentPosts(c social.Command) []social.Command {
	variants := []social.Command{c}
	c.Media.Tags = slices.Clone(c.Media.Tags)
	for i, tag := range c.Media.Tags {
		c.Media.Tags[i] = strings.TrimSpace(strings.TrimLeft(tag, "#"))
	}
	c.Media.Content = strings.ReplaceAll(strings.ReplaceAll(c.Media.Content, "\r\n", "\n"), "\r", "\n")
	variants = append(variants, c)
	if c.Visibility == "" || c.Visibility == "公开可见" {
		for _, v := range variants {
			if v.Visibility == "" {
				v.Visibility = "公开可见"
			} else {
				v.Visibility = ""
			}
			variants = append(variants, v)
		}
	}
	return variants
}
