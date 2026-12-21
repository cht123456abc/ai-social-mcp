package app

import (
	"context"

	"slices"
	"strings"
	"sync"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Fixture sessions are isolated, in-memory test data. No credential or file is used.
const sampleVideo = "fixture://sample.mp4"
const fixtureAccount = "test-xhs"

type exampleComment struct {
	ID      string   `json:"id"`
	User    string   `json:"user_id"`
	Text    string   `json:"content"`
	Liked   bool     `json:"liked"`
	Replies []string `json:"replies,omitempty"`
}
type exampleNote struct {
	id, author, title, body, video string
	tags                           []string
	options                        social.Options
	liked, fav                     bool
	comments                       []*exampleComment
}
type fixtureDriver struct {
	sync.Mutex

	logged   bool
	notes    []*exampleNote
	mentions *exampleComment
	counts   map[string]int
}

func newFixture() *fixtureDriver {
	comment := &exampleComment{ID: "c1", User: "u2", Text: "样例评论"}
	return &fixtureDriver{logged: true, mentions: comment, counts: map[string]int{"mentions": 1, "likes": 1, "connections": 1},
		notes: []*exampleNote{
			{id: "n1", author: fixtureAccount, title: "样例视频", body: "视频正文", video: sampleVideo, comments: []*exampleComment{comment}},
			{id: "n2", author: "u2", title: "样例图文", body: "图片正文", options: social.Options{Images: []string{"fixture://cover.png"}}},
		}}
}
func (f *fixtureDriver) Source() string { return "xhs-fixture" }
func (f *fixtureDriver) Legacy() social.Legacy {
	m := social.Legacy{}
	for _, op := range social.Capabilities() {
		m[op] = f.Perform
	}
	return m
}
func (f *fixtureDriver) Release() { f.Unlock() }
func (f *fixtureDriver) Close()   {}
func (f *fixtureDriver) find(id string) *exampleNote {
	for _, n := range f.notes {
		if id == n.id {
			return n
		}
	}
	return nil
}
func (f *fixtureDriver) comment(c social.Command) *exampleComment {
	if n := f.find(c.Feed); n != nil {
		for _, m := range n.comments {
			if (c.Comment != "" && c.Comment == m.ID) || (c.Comment == "" && m.User == c.User) {
				return m
			}
		}
	}
	return nil
}
func (f *fixtureDriver) Prepare(_ context.Context, c social.Command) social.Result {
	f.Lock()
	r := social.Success()
	if f.logged {
		r.Account = fixtureAccount
	}
	if c.Op == social.Inspect {
		r.Capabilities = social.Capabilities()
		return r
	}
	if !c.Anonymous() && r.Account != c.Account {
		return r
	}
	if c.Media.Video != "" && c.Media.Video != sampleVideo {
		return social.Fail("invalid_video", "validate", "只能使用样例视频。")
	}
	for _, img := range c.Images {
		if img != "fixture://cover.png" && img != "fixture://sample.jpg" {
			return social.Fail("invalid_image", "validate", "只能使用样例图片。")
		}
	}
	missing := social.Fail("not_found", "preflight", "样例中不存在该目标。")
	if c.Feed != "" && f.find(c.Feed) == nil {
		return missing
	}
	if (c.Op == "get_note_stats" || c.Op == "delete_post") && f.find(c.Feed).author != fixtureAccount {
		return social.Fail("permission", "preflight", "只能操作本人笔记。")
	}
	if c.Op == "reply_comment_in_feed" && f.comment(c) == nil {
		return missing
	}
	return r
}
func (f *fixtureDriver) RunBrowser(_ context.Context, c social.Command) social.Result {
	switch c.Op {
	case "browser_open":
		return social.DataResult("", map[string]any{"url": c.Browser.URL, "title": "fixture", "headed": c.Browser.Headed, "elements": []any{}})
	case "browser_snapshot":
		return social.DataResult("", map[string]any{"url": "https://www.xiaohongshu.com/explore", "title": "fixture", "elements": []any{}})
	case "browser_screenshot":
		return social.DataResult("", map[string]any{"url": "https://www.xiaohongshu.com/explore", "image": "data:image/jpeg;base64,AA=="})
	case "browser_act":
		return social.DataResult("", map[string]any{"kind": c.Browser.Kind, "url": "https://www.xiaohongshu.com/explore"})
	case "browser_wait":
		return social.DataResult("", map[string]any{"url": "https://www.xiaohongshu.com/explore", "matched": true})
	case "browser_close":
		return social.DataResult("", map[string]any{"closed": true})
	default:
		return social.Unsupported()
	}
}
func (f *fixtureDriver) Perform(_ context.Context, c social.Command) social.Result {
	id := fixtureAccount
	if !f.logged {
		id = ""
	}
	record := func(d map[string]any) social.Result { return social.DataResult(id, d) }
	ref := "sim-" + social.Digest(c)[:16]
	done := func() social.Result { return social.Receipt(c, ref, "verified") }
	n := f.find(c.Feed)
	switch c.Op {
	case "browser_cdp":
		return social.DataResult("", map[string]any{
			"cdp_url":       "http://127.0.0.1:9222",
			"ws_url":        "ws://127.0.0.1:9222/devtools/browser/fixture",
			"headed":        c.Headed,
			"external":      false,
			"lease_seconds": 900,
		})
	case "check_login_status":
		return record(map[string]any{"logged_in": f.logged})
	case "get_login_qrcode":
		if f.logged {
			return record(map[string]any{"logged_in": true})
		}
		return record(map[string]any{"image": "data:image/png;base64,AA==", "expires_in": 120, "simulated": true})
	case "get_my_profile", "list_feeds", "search_feeds":
		r := record(nil)
		who := ""
		if c.Op == "get_my_profile" {
			who = id
		}
		if who != "" {
			r.Data = map[string]any{"user_id": who, "followers": 42, "following": 3, "likes": 18}
		}
		for i, post := range f.notes {
			if who != "" {
				match := post.author == who
				if c.Tab == "fav" {
					match = post.fav && who == id
				}
				if c.Tab == "liked" {
					match = post.liked && who == id
				}
				if !match {
					continue
				}
			}
			if c.Op == "search_feeds" {
				if !strings.Contains(post.title+post.body, c.Keyword) {
					continue
				}
				a := c.Filters
				if a.NoteType == "视频" && post.video == "" || a.NoteType == "图文" && post.video != "" {
					continue
				}
				if a.PublishTime == "一天内" && i > 0 || a.SearchScope == "已看过" && i > 0 || a.SearchScope == "未看过" && i == 0 || a.SearchScope == "已关注" && post.author != "u2" || a.Location == "附近" && i > 0 {
					continue
				}
			}
			r.Items = append(r.Items, social.Item{ID: post.id, Title: post.title})
		}
		if c.Op == "search_feeds" {
			score := func(it social.Item) int {
				p := f.find(it.ID)
				switch c.Filters.SortBy {
				case "最多评论":
					return len(p.comments)
				case "最多点赞":
					if p.liked {
						return 1
					}
				case "最多收藏":
					if p.fav {
						return 1
					}
				}
				return 0
			}
			slices.SortStableFunc(r.Items, func(a, b social.Item) int { return score(b) - score(a) })
		}
		r.Items = r.Items[:min(len(r.Items), 5)]
		return r
	case "delete_post":
		if n.title != c.Patch.Title {
			return social.Fail("target_mismatch", "delete_preflight", "核对标题")
		}
		f.notes = slices.DeleteFunc(f.notes, func(p *exampleNote) bool { return p == n })
		return social.Receipt(c, n.id, "verified")
	case "get_feed_detail":
		if c.Brief {
			return record(map[string]any{"id": n.id, "title": n.title, "content": n.body, "user_id": n.author, "tags": n.tags})
		}
		limit := c.Limit
		if limit == 0 {
			limit = 10
		}
		var comments []exampleComment
		for _, m := range n.comments[:min(limit, len(n.comments))] {
			v := *m
			v.Replies = slices.Clone(v.Replies)
			comments = append(comments, v)
		}
		d := map[string]any{"id": n.id, "title": n.title, "content": n.body, "tags": n.tags, "user_id": n.author, "liked": n.liked, "collected": n.fav, "images": n.options.Images, "comments": comments}
		if n.video != "" {
			d["video"] = map[string]any{"url": n.video, "subtitle": "fixture://sample.vtt"}
		}
		return record(d)
	case "publish_content", "publish_with_video":
		f.notes = append([]*exampleNote{{id: ref, author: id, title: c.Media.Title, body: c.Media.Content, tags: c.Media.Tags, options: c.Options, video: c.Media.Video}}, f.notes...)
		return done()
	case "like_feed":
		n.liked = !c.Undo
		return done()
	case "favorite_feed":
		n.fav = !c.Undo
		return done()
	case "post_comment_to_feed":
		n.comments = append(n.comments, &exampleComment{ID: ref, User: id, Text: c.Text})
		return done()
	case "reply_comment_in_feed":
		m := f.comment(c)
		m.Replies = append(m.Replies, c.Text)
		return done()
	case "get_unread_count":
		return record(map[string]any{"mentions": f.counts["mentions"], "likes": f.counts["likes"], "connections": f.counts["connections"]})
	case "list_notifications":
		f.counts[c.Tab] = 0
		r := done()
		item := map[string]any{"user_id": "u2", "type": c.Tab}
		if c.Tab == "mentions" {
			item["comment_id"] = f.mentions.ID
			item["content"] = f.mentions.Text
			item["feed_id"] = "n1"
			item["liked"] = f.mentions.Liked
		}
		r.Data = map[string]any{"items": []any{item}, "filtered": 0, "tab": c.Tab}
		return r
	case "get_creator_stats":
		var notes []string
		for _, post := range f.notes {
			if post.author == id {
				notes = append(notes, post.id)
			}
		}
		return record(map[string]any{"days": c.Days, "views": 100 * c.Days, "notes": notes[:min(10, len(notes))], "followers": 42})
	case "get_note_stats":
		return record(map[string]any{"note_id": n.id, "views": 100, "comments": len(n.comments), "completion_rate": 0.57})
	}
	return social.Unsupported()
}
