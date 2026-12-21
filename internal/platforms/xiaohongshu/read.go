package xiaohongshu

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"

	"github.com/go-rod/rod"
)

type profileTab string

const (
	tabNotes     profileTab = "note"
	tabFavorites profileTab = "fav"
	tabLiked     profileTab = "liked"
)

var profileTabLabels = map[profileTab]string{
	tabNotes:     "笔记",
	tabFavorites: "收藏",
	tabLiked:     "点赞",
}

func parseProfileTab(s string) (profileTab, error) {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "", "note", "notes", "笔记":
		return tabNotes, nil
	case "fav", "favorites", "favorite", "收藏":
		return tabFavorites, nil
	case "liked", "like", "点赞":
		return tabLiked, nil
	}
	return "", fmt.Errorf("unknown profile tab %q", s)
}

func selectProfileTab(ctx context.Context, page *rod.Page, tab profileTab) error {
	if tab == "" || tab == tabNotes {
		return nil
	}
	label := profileTabLabels[tab]
	elems, err := page.Elements(".reds-tab-item.sub-tab-list")
	if err != nil {
		return err
	}
	for _, elem := range elems {
		text, err := elem.Text()
		if err != nil || strings.TrimSpace(text) != label {
			continue
		}
		browser.Delay(ctx, browser.BeforeClick)
		if err := browser.Click(elem); err != nil {
			return err
		}
		browser.Delay(ctx, browser.AfterClick)
		_ = page.Timeout(3*time.Second).WaitDOMStable(300*time.Millisecond, 0.1)
		return nil
	}
	return fmt.Errorf("profile tab %q not found", label)
}

func makeFeedDetailURL(feedID, token string) string {
	return fmt.Sprintf("https://www.xiaohongshu.com/explore/%s?xsec_token=%s&xsec_source=pc_feed", feedID, token)
}

func openFeedDetailPage(ctx context.Context, page *rod.Page, feedID, token string) (*rod.Page, error) {
	p := page.Context(ctx).Timeout(60 * time.Second)
	if err := p.Navigate(makeFeedDetailURL(feedID, token)); err != nil {
		return nil, err
	}
	if err := waitFeedPageReady(p); err != nil {
		return nil, err
	}
	if blocked := checkPageBlocked(p); blocked != nil {
		return nil, blocked
	}
	return p, nil
}

func checkFeedAccessible(page *rod.Page) error {
	wrapper, err := page.Timeout(500 * time.Millisecond).Element(".access-wrapper, .error-wrapper, .not-found-wrapper, .blocked-wrapper")
	if err != nil {
		return nil
	}
	text, err := wrapper.Text()
	if err != nil {
		return nil
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	for _, kw := range []string{
		"当前笔记暂时无法浏览", "该内容因违规已被删除", "该笔记已被删除",
		"内容不存在", "笔记不存在", "已失效", "私密笔记", "仅作者可见",
		"因用户设置，你无法查看", "因违规无法查看",
	} {
		if strings.Contains(trimmed, kw) {
			return fmt.Errorf("note inaccessible: %s", kw)
		}
	}
	return fmt.Errorf("note inaccessible: %s", trimmed)
}

func extractFeedDetail(ctx context.Context, page *rod.Page, feedID string) (*feedDetailResponse, error) {
	var raw string
	for attempt := range 3 {
		res, err := page.Eval(`() => {
			const m = window.__INITIAL_STATE__?.note?.noteDetailMap
			return m ? JSON.stringify(m) : ""
		}`)
		if err == nil && res.Value.Str() != "" {
			raw = res.Value.Str()
			break
		}
		if attempt < 2 {
			if err := browser.Sleep(ctx, 250*time.Millisecond); err != nil {
				return nil, err
			}
		}
	}
	if raw == "" {
		if blocked := checkPageBlocked(page); blocked != nil {
			return nil, blocked
		}
		return nil, errNoFeedDetail
	}
	var detailMap map[string]feedDetailResponse
	if err := json.Unmarshal([]byte(raw), &detailMap); err != nil {
		return nil, err
	}
	detail, ok := detailMap[feedID]
	if !ok {
		return nil, fmt.Errorf("feed %s missing from noteDetailMap", feedID)
	}
	return &detail, nil
}

func getFeedDetail(ctx context.Context, page *rod.Page, feedID, token string) (*feedDetailResponse, error) {
	p, err := openFeedDetailPage(ctx, page, feedID, token)
	if err != nil {
		return nil, err
	}
	if err := checkFeedAccessible(p); err != nil {
		return nil, err
	}
	return extractFeedDetail(ctx, p, feedID)
}
