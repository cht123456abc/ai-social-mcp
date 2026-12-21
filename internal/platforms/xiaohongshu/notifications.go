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

type notificationTab string

const (
	tabMentions    notificationTab = "mentions"
	tabLikes       notificationTab = "likes"
	tabConnections notificationTab = "connections"
)

var notificationTabLabels = map[notificationTab]string{
	tabMentions:    "评论和@",
	tabLikes:       "赞和收藏",
	tabConnections: "新增关注",
}

func parseNotificationTab(s string) (notificationTab, error) {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "", string(tabMentions):
		return tabMentions, nil
	case string(tabLikes):
		return tabLikes, nil
	case string(tabConnections):
		return tabConnections, nil
	}
	return "", fmt.Errorf("unknown notification tab %q", s)
}

type notificationCount struct {
	Mentions    int `json:"mentions"`
	Likes       int `json:"likes"`
	Connections int `json:"connections"`
	Unread      int `json:"unreadCount"`
}

type notificationUser struct {
	UserID    string `json:"user_id"`
	Nickname  string `json:"nickname"`
	XsecToken string `json:"xsec_token,omitempty"`
}

type notificationItem struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Title         string           `json:"title"`
	Time          int64            `json:"time"`
	From          notificationUser `json:"from"`
	CommentID     string           `json:"comment_id,omitempty"`
	CommentText   string           `json:"comment_text,omitempty"`
	Liked         bool             `json:"liked"`
	FeedID        string           `json:"feed_id,omitempty"`
	FeedXsecToken string           `json:"feed_xsec_token,omitempty"`
	FeedTitle     string           `json:"feed_title,omitempty"`
}

type notificationList struct {
	Tab      notificationTab    `json:"tab"`
	Filtered int                `json:"filtered"`
	Items    []notificationItem `json:"items"`
}

func getUnreadCount(ctx context.Context, page *rod.Page, onExplore bool) (*notificationCount, error) {
	p := page.Context(ctx).Timeout(60 * time.Second)
	if !onExplore {
		if err := p.Navigate(exploreURL); err != nil {
			return nil, err
		}
	}
	if err := waitFeedPageReady(p); err != nil {
		return nil, err
	}
	if !onExplore {
		browser.Delay(ctx, browser.AfterNavigate)
	}

	var raw string
	deadline := time.Now().Add(5 * time.Second)
	for {
		res, err := p.Eval(`() => {
			const c = window.__INITIAL_STATE__?.notification?.notificationCount
			return c && ["mentions","likes","connections","unreadCount"].every(k=>Number.isSafeInteger(c[k])&&c[k]>=0) ? JSON.stringify(c) : ""
		}`)
		if err == nil && res.Value.Str() != "" {
			raw = res.Value.Str()
			break
		}
		if time.Now().After(deadline) {
			break
		}
		if err := browser.Sleep(ctx, 200*time.Millisecond); err != nil {
			return nil, err
		}
	}
	if raw == "" {
		if blocked := checkPageBlocked(p); blocked != nil {
			return nil, blocked
		}
		return nil, fmt.Errorf("notification count missing")
	}
	var count notificationCount
	if err := json.Unmarshal([]byte(raw), &count); err != nil {
		return nil, err
	}
	return &count, nil
}

func listNotifications(ctx context.Context, page *rod.Page, tab notificationTab, limit int) (*notificationList, error) {
	if limit <= 0 {
		limit = 20
	}
	p := page.Context(ctx).Timeout(2 * time.Minute)
	if err := p.Navigate("https://www.xiaohongshu.com/notification"); err != nil {
		return nil, err
	}
	if err := waitFeedPageReady(p); err != nil {
		return nil, err
	}
	browser.Delay(ctx, browser.AfterNavigate)

	if err := switchNotificationTab(ctx, p, tab); err != nil {
		return nil, err
	}

	const maxRounds = 20
	var payload *notificationPayload
	for range maxRounds {
		var err error
		payload, err = readNotificationTab(p, tab)
		if err != nil {
			return nil, err
		}
		if len(payload.MessageList) >= limit || !payload.HasMore {
			break
		}
		if err := p.Mouse.Scroll(0, 800, 5); err != nil {
			return nil, err
		}
		if err := browser.Sleep(ctx, 600*time.Millisecond); err != nil {
			return nil, err
		}
	}
	if payload == nil {
		return nil, fmt.Errorf("notification tab %s empty", tab)
	}
	items, filtered := convertNotifications(payload.MessageList, limit)
	return &notificationList{Tab: tab, Filtered: filtered, Items: items}, nil
}

func switchNotificationTab(ctx context.Context, page *rod.Page, tab notificationTab) error {
	if tab == tabMentions {
		return nil
	}
	label := notificationTabLabels[tab]
	elems, err := page.Elements(".reds-tab-item")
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
		return nil
	}
	return fmt.Errorf("notification tab %q not found", label)
}

type (
	notificationPayload struct {
		HasMore     bool              `json:"hasMore"`
		MessageList []rawNotification `json:"messageList"`
	}
	rawNotification struct {
		ID       string        `json:"id"`
		Type     string        `json:"type"`
		Title    string        `json:"title"`
		Time     int64         `json:"time"`
		UserInfo rawNoticeUser `json:"userInfo"`
		User     rawNoticeUser `json:"user"`
		Comment  rawNoticeCmt  `json:"commentInfo"`
		Item     rawNoticeItem `json:"itemInfo"`
	}
	rawNoticeUser struct {
		UserID    string `json:"userid"`
		Nickname  string `json:"nickname"`
		XsecToken string `json:"xsecToken"`
	}
	rawIllegal struct {
		Status string `json:"illegalStatus"`
	}
	rawNoticeCmt struct {
		ID      string     `json:"id"`
		Content string     `json:"content"`
		Liked   bool       `json:"liked"`
		Illegal rawIllegal `json:"illegalInfo"`
	}
	rawNoticeItem struct {
		ID        string     `json:"id"`
		Type      string     `json:"type"`
		Content   string     `json:"content"`
		XsecToken string     `json:"xsecToken"`
		Illegal   rawIllegal `json:"illegalInfo"`
	}
)

func readNotificationTab(page *rod.Page, tab notificationTab) (*notificationPayload, error) {
	res, err := page.Eval(`tab => {
		const m = window.__INITIAL_STATE__?.notification?.notificationMap
		return m && m[tab] ? JSON.stringify(m[tab]) : ""
	}`, string(tab))
	if err != nil || res.Value.Str() == "" {
		return nil, fmt.Errorf("notification tab %s missing", tab)
	}
	var payload notificationPayload
	if err := json.Unmarshal([]byte(res.Value.Str()), &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func convertNotifications(raw []rawNotification, limit int) ([]notificationItem, int) {
	items := make([]notificationItem, 0, min(len(raw), limit))
	filtered := 0
	for _, r := range raw {
		if len(items) >= limit {
			break
		}
		if (r.Comment.ID != "" && r.Comment.Illegal.Status != "" && r.Comment.Illegal.Status != "NORMAL") ||
			(r.Item.ID != "" && r.Item.Illegal.Status != "" && r.Item.Illegal.Status != "NORMAL") {
			filtered++
			continue
		}
		u := r.UserInfo
		if u.UserID == "" && u.Nickname == "" {
			u = r.User
		}
		item := notificationItem{
			ID:    r.ID,
			Type:  r.Type,
			Title: r.Title,
			Time:  r.Time,
			From: notificationUser{
				UserID:    u.UserID,
				Nickname:  u.Nickname,
				XsecToken: u.XsecToken,
			},
			CommentID:   r.Comment.ID,
			CommentText: r.Comment.Content,
			Liked:       r.Comment.Liked,
			FeedTitle:   r.Item.Content,
		}
		if r.Item.Type == "note_info" {
			item.FeedID = r.Item.ID
			item.FeedXsecToken = r.Item.XsecToken
		}
		items = append(items, item)
	}
	return items, filtered
}
