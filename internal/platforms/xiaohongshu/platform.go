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
	return social.Platform{Name: "xiaohongshu", Home: home, Open: New, Identify: identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人昵称与粉丝显示值。指定 tab 时附当前页最多五条笔记。", social.Self, validateProfile, profile).LegacyRead("get_my_profile"),
		social.Read("post.list", "当前账号的首页推荐，最多五条。", social.Self, validateList, list).LegacyRead("list_feeds"),
		social.Read("post.search", "全站笔记关键词和筛选条件，最多五条。", social.Self, validateSearch, search).LegacyRead("search_feeds"),
		social.Read("post.detail", "使用当前会话的笔记引用读取详情。", social.Self, validateDetail, readDetail).LegacyRead("get_feed_detail"),
		social.Read("post.stats", "本人单条笔记的创作数据。", social.Self, validateStats, postStats).LegacyRead("get_note_stats"),
		social.Read("account.stats", "本人创作数据，7 或 30 天。", social.Self, validateDays, accountStats).LegacyRead("get_creator_stats"),
		social.Read("notification.unread", "本人未读总数和分类计数，不进入通知页。", social.Self, func(struct{}) error { return nil }, unreadCount).LegacyRead("get_unread_count"),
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

func (d *rodSession) BindReferences(id string) (func(string, string, string), func(string, string) string) {
	if d.owner != id {
		clear(d.tokens)
		d.owner = id
	}
	return d.remember, func(kind, key string) string { return d.tokens[kind+key] }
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

// The editor removes topic prefixes and normalizes newlines. Keep the
// original v2 ID and check the corresponding editor text and audience.
func equivalentPosts(c social.Command) []social.Command {
	variants := social.EditorLineEndings(c)
	// Cover historical bare and #-prefixed tag lists independently of line
	// endings and visibility, without enumerating all mixed tag spellings.
	if len(c.Media.Tags) > 0 {
		bare := slices.Clone(c.Media.Tags)
		prefixed := slices.Clone(c.Media.Tags)
		for i, tag := range c.Media.Tags {
			bare[i] = strings.TrimSpace(strings.TrimLeft(tag, "#"))
			prefixed[i] = "#" + bare[i]
		}
		for _, v := range variants {
			for _, tags := range [][]string{bare, prefixed} {
				if !slices.Equal(tags, c.Media.Tags) {
					v.Media.Tags = tags
					variants = append(variants, v)
				}
			}
		}
	}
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
