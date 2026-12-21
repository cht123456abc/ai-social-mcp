package youtube

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

type pageData struct {
	State   string
	Summary map[string]string
	Items   []social.Item
	Next    bool
}

// Each evaluation checks both the selected Studio channel and the current route.
// Wait for the previous page to disappear after a pagination click.
func readPage(p *rod.Page, handle, tab, previous string) (pageData, social.Result) {
	site := Site()
	page := p.Timeout(18 * time.Second)
	defer page.CancelTimeout()
	// An empty placeholder can render just before Studio opens its verification dialog.
	emptySeen := false
	for page.GetContext().Err() == nil {
		if browser.CheckRoute(page) == browser.RouteVerification {
			return pageData{}, verification()
		}
		v, err := page.Eval(studio, site.Origin, site.LoginOrigin, handle, tab, previous)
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

// Read every tab unless a single requested video has already been found.
// A failed page invalidates all of the partial rows collected so far.
func videos(ctx context.Context, v social.View, feed string) ([]social.Item, social.Result) {
	handle, _ := v.Identity.Data["handle"].(string)
	if handle == "" {
		return nil, social.Fail("identity_unknown", "account", "未读取到频道 ID。")
	}
	p := v.Page.Context(ctx)
	seen := map[string]bool{}
	var items []social.Item
	for _, tab := range []string{"upload", "short", "live"} {
		if p.Navigate(Site().Origin+"/channel/"+handle+"/videos/"+tab) != nil {
			return nil, social.PageError()
		}
		previous := ""
		for {
			data, result := readPage(p, handle, tab, previous)
			if result.Code != "" {
				return nil, result
			}
			for _, item := range data.Items {
				if seen[item.ID] {
					return nil, social.PageError()
				}
				seen[item.ID] = true
				if feed == "" {
					items = append(items, item)
				} else if item.ID == feed {
					return []social.Item{item}, social.Success()
				}
			}
			if !data.Next {
				break
			}
			if len(data.Items) == 0 {
				return nil, social.PageError()
			}
			previous = data.Items[0].ID
		}
	}
	if feed != "" {
		return nil, social.Fail("not_found", "read", "此频道没有该视频。")
	}
	return items, social.Success()
}

func detail(ctx context.Context, v social.View, in creator.DetailInput) social.Result {
	items, r := videos(ctx, v, in.Feed)
	if r.Code != "" {
		return r
	}
	item := items[0]
	if in.Brief && !v.Legacy {
		return social.DataResult(v.Account, map[string]any{"title": item.Title})
	}
	return social.DataResult(v.Account, map[string]any{"title": item.Title, "published": item.Published, "visibility": item.Visibility, "kind": item.Kind, "metrics": item.Metrics})
}

func videoStats(ctx context.Context, v social.View, in creator.StatsInput) social.Result {
	items, r := videos(ctx, v, in.Note)
	if r.Code != "" {
		return r
	}
	if len(items[0].Metrics) == 0 {
		return social.PageError()
	}
	return social.DataResult(v.Account, map[string]any{"metrics": items[0].Metrics})
}

func search(ctx context.Context, v social.View, in creator.SearchInput) social.Result {
	items, r := videos(ctx, v, "")
	if r.Code != "" {
		return r
	}
	r = social.DataResult(v.Account, map[string]any{"scope": "own_page"})
	keyword := strings.ToLower(in.Keyword)
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Title), keyword) {
			r.Items = append(r.Items, it)
			if len(r.Items) == 5 {
				break
			}
		}
	}
	r.Data["count"] = len(r.Items)
	return r
}

func channel(ctx context.Context, v social.View) (map[string]any, []social.Item, social.Result) {
	handle, _ := v.Identity.Data["handle"].(string)
	if handle == "" {
		return nil, nil, social.Fail("identity_unknown", "account", "未读取到频道 ID。")
	}
	dashboard, r := readPage(v.Page.Context(ctx), handle, "", "")
	if r.Code != "" {
		return nil, nil, r
	}
	summary := map[string]any{
		"days":            dashboardDays,
		"subscribers":     dashboard.Summary["subscribers"],
		"views_28d":       dashboard.Summary["views"],
		"watch_hours_28d": dashboard.Summary["hours"],
	}
	items, r := videos(ctx, v, "")
	if r.Code != "" {
		if r.Code == "verification" {
			r.Data = map[string]any{"dashboard": summary, "complete": false}
		}
		return nil, nil, r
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
	return summary, items, social.Success()
}

func channelStats(ctx context.Context, v social.View, _ channelInput) social.Result {
	summary, _, r := channel(ctx, v)
	if r.Code != "" {
		return r
	}
	return social.DataResult(v.Account, summary)
}

func list(ctx context.Context, v social.View, in creator.ListInput) social.Result {
	summary, items, r := channel(ctx, v)
	if r.Code != "" {
		return r
	}
	r = social.DataResult(v.Account, map[string]any{"channel": summary})
	r.Items = items
	if in.Limit > 0 && len(items) > in.Limit {
		r.Data["truncated"] = true
		r.Items = items[:in.Limit]
	}
	r.Data["count"] = len(r.Items)
	return r
}
