package xiaohongshu

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/go-rod/rod/lib/proto"
)

type filterGroup struct {
	label        string
	defaultValue string
	pick         func(social.Filters) string
	allowed      []string
}

var searchFilterGroups = []filterGroup{
	{"排序依据", "综合", func(f social.Filters) string { return f.SortBy },
		[]string{"综合", "最新", "最多点赞", "最多评论", "最多收藏"}},
	{"笔记类型", "不限", func(f social.Filters) string { return f.NoteType },
		[]string{"不限", "视频", "图文"}},
	{"发布时间", "不限", func(f social.Filters) string { return f.PublishTime },
		[]string{"不限", "一天内", "一周内", "半年内"}},
	{"搜索范围", "不限", func(f social.Filters) string { return f.SearchScope },
		[]string{"不限", "已看过", "未看过", "已关注"}},
	{"位置距离", "不限", func(f social.Filters) string { return f.Location },
		[]string{"不限", "同城", "附近"}},
}

type pendingFilter struct {
	group, option string
}

func collectSearchFilters(f social.Filters) ([]pendingFilter, error) {
	var pending []pendingFilter
	for _, g := range searchFilterGroups {
		val := g.pick(f)
		if val == "" {
			continue
		}
		if !slices.Contains(g.allowed, val) {
			return nil, fmt.Errorf("invalid filter %s=%q", g.label, val)
		}
		if val != g.defaultValue {
			pending = append(pending, pendingFilter{group: g.label, option: val})
		}
	}
	return pending, nil
}

func searchFeeds(ctx context.Context, page *rod.Page, keyword string, filters social.Filters) ([]feed, error) {
	pending, err := collectSearchFilters(filters)
	if err != nil {
		return nil, err
	}
	p := page.Context(ctx).Timeout(60 * time.Second)

	responses, stop := watchSearchResponses(p, keyword)
	defer stop()

	values := url.Values{}
	values.Set("keyword", keyword)
	values.Set("source", "web_explore_feed")
	if err := p.Navigate("https://www.xiaohongshu.com/search_result?" + values.Encode()); err != nil {
		return nil, err
	}
	if err := waitSearchReady(p, keyword, responses); err != nil {
		return nil, err
	}
	stop()
	browser.Delay(ctx, browser.AfterNavigate)

	if blocked := checkPageBlocked(p); blocked != nil {
		return nil, blocked
	}

	if len(pending) > 0 {
		if err := applySearchFilters(ctx, p, pending); err != nil {
			return nil, err
		}
	}

	res, err := p.Eval(`() => {
		const f = window.__INITIAL_STATE__?.search?.feeds
		const v = f?.value !== undefined ? f.value : f?._value
		return v ? JSON.stringify(v) : ""
	}`)
	if err != nil || res.Value.Str() == "" {
		if blocked := checkPageBlocked(p); blocked != nil {
			return nil, blocked
		}
		return nil, errNoFeeds
	}
	var feeds []feed
	if err := json.Unmarshal([]byte(res.Value.Str()), &feeds); err != nil {
		return nil, err
	}
	return onlyNotes(feeds), nil
}

func applySearchFilters(ctx context.Context, page *rod.Page, pending []pendingFilter) error {
	btn, err := page.Element("div.filter")
	if err != nil {
		return err
	}
	if err := browser.Hover(btn); err != nil {
		return err
	}
	browser.Delay(ctx, browser.BeforeClick)
	if err := page.Wait(rod.Eval(`() => document.querySelector('div.filter-panel') !== null`)); err != nil {
		return err
	}

	before := readSearchFeedIDs(page)
	bounds, err := filterPanelBounds(page)
	if err != nil {
		return err
	}
	center := proto.Point{X: (bounds.Left + bounds.Right) / 2, Y: (bounds.Top + bounds.Bottom) / 2}
	if err := browser.MoveTo(page, center); err != nil {
		return err
	}

	for _, pf := range pending {
		opt, err := findFilterOption(page, pf)
		if err != nil {
			return err
		}
		if b, err := filterPanelBounds(page); err == nil {
			bounds = b
		}
		shape, err := opt.Shape()
		if err != nil || shape.Box() == nil {
			return fmt.Errorf("filter option %q has no box", pf.option)
		}
		b := shape.Box()
		box := browser.Box{X: b.X + b.Width/2, Y: b.Y + b.Height/2, W: b.Width, H: b.Height}
		browser.Delay(ctx, browser.BeforeClick)
		if err := browser.ClickBox(page, box, &bounds); err != nil {
			return err
		}
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if now := readSearchFeedIDs(page); now != "" && now != before {
			return nil
		}
		if err := browser.Sleep(ctx, 250*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

func readSearchFeedIDs(page *rod.Page) string {
	res, err := page.Eval(`() => {
		const f = window.__INITIAL_STATE__?.search?.feeds
		const v = f ? (f.value !== undefined ? f.value : f._value) : null
		return v ? v.map(x => x.id).join(",") : ""
	}`)
	if err != nil {
		return ""
	}
	return res.Value.Str()
}

func filterPanelBounds(page *rod.Page) (browser.Rect, error) {
	panel, err := page.Element("div.filter-panel")
	if err != nil {
		return browser.Rect{}, err
	}
	shape, err := panel.Shape()
	if err != nil || len(shape.Quads) == 0 {
		return browser.Rect{}, errors.New("filter panel bounds unavailable")
	}
	q := shape.Quads[0]
	return browser.Rect{Left: q[0], Top: q[1], Right: q[4], Bottom: q[5]}, nil
}

func findFilterOption(page *rod.Page, pf pendingFilter) (*rod.Element, error) {
	groups, err := page.Elements("div.filter-panel div.filters")
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		label, err := group.Element(":scope > span")
		if err != nil {
			continue
		}
		text, err := label.Text()
		if err != nil || strings.TrimSpace(text) != pf.group {
			continue
		}
		opts, err := group.Elements("div.tags")
		if err != nil {
			return nil, err
		}
		for _, opt := range opts {
			t, err := opt.Text()
			if err != nil || strings.TrimSpace(t) != pf.option {
				continue
			}
			if visible, err := opt.Visible(); err == nil && visible {
				return opt, nil
			}
		}
		return nil, fmt.Errorf("filter option %q not found in %q", pf.option, pf.group)
	}
	return nil, fmt.Errorf("filter group %q not found", pf.group)
}

type searchResponse struct {
	empty bool
	err   error
}

func watchSearchResponses(page *rod.Page, keyword string) (<-chan searchResponse, func()) {
	p, cancel := page.WithCancel()
	responses := make(chan searchResponse, 1)
	requests := make(map[proto.NetworkRequestID]int)
	update := func(r searchResponse) {
		select {
		case <-responses:
		default:
		}
		responses <- r
	}
	wait := p.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		if !isSearchNotesURL(e.Request.URL) || e.Request.Method != "POST" {
			return
		}
		body := e.Request.PostData
		if body == "" && e.Request.HasPostData {
			data, err := (proto.NetworkGetRequestPostData{RequestID: e.RequestID}).Call(p)
			if err != nil {
				return
			}
			body = data.PostData
		}
		var req struct {
			Keyword string `json:"keyword"`
			Page    int    `json:"page"`
		}
		if json.Unmarshal([]byte(body), &req) == nil && req.Keyword == keyword && req.Page == 1 {
			clear(requests)
			requests[e.RequestID] = 0
			update(searchResponse{})
		}
	}, func(e *proto.NetworkResponseReceived) {
		if _, ok := requests[e.RequestID]; ok {
			requests[e.RequestID] = e.Response.Status
		}
	}, func(e *proto.NetworkLoadingFinished) {
		status, ok := requests[e.RequestID]
		if !ok {
			return
		}
		delete(requests, e.RequestID)
		if status < 200 || status >= 300 {
			update(searchResponse{err: fmt.Errorf("search HTTP %d", status)})
			return
		}
		resp, err := (proto.NetworkGetResponseBody{RequestID: e.RequestID}).Call(p)
		if err != nil {
			update(searchResponse{err: err})
			return
		}
		body := []byte(resp.Body)
		if resp.Base64Encoded {
			body, err = base64.StdEncoding.DecodeString(resp.Body)
			if err != nil {
				update(searchResponse{err: err})
				return
			}
		}
		update(parseSearchResponse(body))
	}, func(e *proto.NetworkLoadingFailed) {
		if _, ok := requests[e.RequestID]; ok {
			delete(requests, e.RequestID)
			update(searchResponse{err: fmt.Errorf("search request failed: %s", e.ErrorText)})
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait()
	}()
	return responses, func() { cancel(); <-done }
}

func isSearchNotesURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !strings.HasSuffix(u.Hostname(), ".xiaohongshu.com") {
		return false
	}
	return u.Path == "/api/sns/web/v1/search/notes" || u.Path == "/api/sns/web/v2/search/notes"
}

func parseSearchResponse(body []byte) searchResponse {
	var resp struct {
		Code    *int `json:"code"`
		Success bool `json:"success"`
		Data    *struct {
			Items   []json.RawMessage `json:"items"`
			HasMore *bool             `json:"has_more"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return searchResponse{err: err}
	}
	if resp.Code == nil || !resp.Success || *resp.Code != 0 || resp.Data == nil {
		return searchResponse{err: errors.New("search api failed")}
	}
	if len(resp.Data.Items) > 0 {
		return searchResponse{}
	}
	if resp.Data.HasMore == nil || *resp.Data.HasMore {
		return searchResponse{err: errors.New("search response incomplete")}
	}
	return searchResponse{empty: true}
}

const searchReadinessJS = `(keyword) => {
	const path = location.pathname
	const unwrap = v => v?.value !== undefined ? v.value : (v?._value !== undefined ? v._value : v)
	const search = window.__INITIAL_STATE__?.search
	const cur = unwrap(search?.searchContext)?.keyword
	const urlKw = new URL(location.href).searchParams.get('keyword')
	if (cur !== undefined ? cur !== keyword : urlKw !== keyword) return {path}
	const feeds = unwrap(search?.feeds)
	const state = unwrap(search?.state)
	return {
		path,
		ready: Array.isArray(feeds) && feeds.length > 0 && state !== 'loading' && state !== 'error',
		empty: Array.isArray(feeds) && feeds.length === 0 && state !== 'loading',
		failed: state === 'error'
	}
}`

func waitSearchReady(page *rod.Page, keyword string, responses <-chan searchResponse) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var resp searchResponse
	for {
		state, err := page.Eval(searchReadinessJS, keyword)
		if err != nil {
			if blocked := checkPageBlocked(page); blocked != nil {
				return blocked
			}
			if errors.Is(err, cdp.ErrCtxNotFound) || errors.Is(err, cdp.ErrCtxDestroyed) || errors.Is(err, cdp.ErrObjNotFound) {
				select {
				case <-page.GetContext().Done():
					return page.GetContext().Err()
				case <-ticker.C:
				}
				continue
			}
			return err
		}
		if blocked := routeError(browser.ClassifyPath(state.Value.Get("path").Str())); blocked != nil {
			return blocked
		}
		select {
		case resp = <-responses:
			continue
		default:
		}
		if state.Value.Get("ready").Bool() || (state.Value.Get("empty").Bool() && resp.empty) {
			return nil
		}
		if state.Value.Get("failed").Bool() && resp.err != nil {
			return resp.err
		}
		select {
		case <-page.GetContext().Done():
			return page.GetContext().Err()
		case resp = <-responses:
		case <-ticker.C:
		}
	}
}
