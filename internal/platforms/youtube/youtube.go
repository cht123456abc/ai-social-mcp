package youtube

import (
	"context"
	_ "embed"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

//go:embed studio.js
var studio string

func Site() creator.Site {
	return creator.Site{
		Platform: "youtube", Origin: "https://studio.youtube.com", LoginOrigin: "https://accounts.google.com", Home: "/",
		LoginAdvice: `用 social_browser(platform="youtube",action="open",url="https://studio.youtube.com/",headed=true) 在独立窗口完成登录。`,
		Identity:    studio, ReadChannel: readChannel,
	}
}

func New(root, chrome string, _ bool) social.Driver {
	return creator.New(Site(), root, chrome, false)
}

type pageData struct {
	State   string
	Summary map[string]string
	Items   []social.Item
	Next    bool
}

// Each evaluation checks both the selected Studio channel and the current route.
// Wait for the previous page to disappear after a pagination click.
func readPage(p *rod.Page, origin, handle, tab, previous string) (pageData, social.Result) {
	page := p.Timeout(18 * time.Second)
	defer page.CancelTimeout()
	// An empty placeholder can render just before Studio opens its verification dialog.
	emptySeen := false
	for page.GetContext().Err() == nil {
		if browser.CheckRoute(page) == browser.RouteVerification {
			return pageData{}, verification()
		}
		v, err := page.Eval(studio, origin, "https://accounts.google.com", handle, tab, previous)
		var data pageData
		if err == nil && v.Value.Unmarshal(&data) == nil {
			switch data.State {
			case "ok":
				if tab == "" || len(data.Items) > 0 || emptySeen {
					return data, social.Success()
				}
				emptySeen = true
			case "verify":
				return pageData{}, verification()
			case "login":
				return pageData{}, social.Fail("login_required", "account", "请先登录 YouTube Studio。")
			case "mismatch":
				return pageData{}, social.Fail("account_mismatch", "account", "当前频道已变化，请重新核对账号。")
			case "invalid":
				return pageData{}, social.PageError()
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if p.GetContext().Err() == context.Canceled {
		return pageData{}, social.Fail("cancelled", "read", "已取消读取。")
	}
	return pageData{}, social.PageError()
}

func verification() social.Result {
	return social.Fail("verification", "account", "请在 YouTube Studio 独立窗口完成本人验证，再核对账号。")
}

func readChannel(p *rod.Page, origin, handle string, c social.Command) social.Result {
	var summary map[string]any
	if c.Op == "list_feeds" || c.Op == "get_creator_stats" {
		dashboard, r := readPage(p, origin, handle, "", "")
		if r.Code != "" {
			return r
		}
		summary = map[string]any{
			"days":            28,
			"subscribers":     dashboard.Summary["subscribers"],
			"views_28d":       dashboard.Summary["views"],
			"watch_hours_28d": dashboard.Summary["hours"],
		}
	}
	seen := map[string]bool{}
	var items []social.Item
	for _, tab := range []string{"upload", "short", "live"} {
		if p.Navigate(origin+"/channel/"+handle+"/videos/"+tab) != nil {
			return social.PageError()
		}
		previous := ""
		for {
			data, result := readPage(p, origin, handle, tab, previous)
			if result.Code != "" {
				if result.Code == "verification" && summary != nil {
					result.Data = map[string]any{"dashboard": summary, "complete": false}
				}
				return result
			}
			for _, item := range data.Items {
				if seen[item.ID] {
					return social.PageError()
				}
				seen[item.ID] = true
				if c.Feed != "" && c.Feed == item.ID {
					if c.Op == "get_note_stats" {
						if len(item.Metrics) == 0 {
							return social.PageError()
						}
						return social.DataResult(c.Account, map[string]any{"metrics": item.Metrics})
					}
					return social.DataResult(c.Account, map[string]any{"title": item.Title, "published": item.Published, "visibility": item.Visibility, "kind": item.Kind, "metrics": item.Metrics})
				}
				items = append(items, item)
			}
			if !data.Next {
				break
			}
			if len(data.Items) == 0 {
				return social.PageError()
			}
			previous = data.Items[0].ID
		}
	}
	if c.Feed != "" {
		return social.Fail("not_found", "read", "此频道没有该视频。")
	}
	return summarize(c, summary, items)
}

func summarize(c social.Command, summary map[string]any, items []social.Item) social.Result {
	if c.Op == "search_feeds" {
		r := social.DataResult(c.Account, map[string]any{"scope": "own_page"})
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.Title), strings.ToLower(c.Keyword)) {
				r.Items = append(r.Items, it)
				if len(r.Items) == 5 {
					break
				}
			}
		}
		r.Data["count"] = len(r.Items)
		return r
	}
	// Studio's dashboard window and the sum over existing uploads have different scopes.
	summary["video_count"] = len(items)
	var total uint64
	complete := true
	for _, it := range items {
		n, err := strconv.ParseUint(it.Metrics["views"], 10, 64)
		if err != nil || total+n < total {
			complete = false
			break
		}
		total += n
	}
	if complete {
		summary["total_views"] = strconv.FormatUint(total, 10)
	}
	summary["observed_at"] = time.Now().UTC().Format(time.RFC3339)
	if c.Op == "get_creator_stats" {
		return social.DataResult(c.Account, summary)
	}
	r := social.DataResult(c.Account, map[string]any{"channel": summary})
	r.Items = items
	if c.Limit > 0 && len(items) > c.Limit {
		r.Data["truncated"] = true
		r.Items = items[:c.Limit]
	}
	r.Data["count"] = len(r.Items)
	return r
}
