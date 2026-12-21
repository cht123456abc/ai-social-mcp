package xiaohongshu

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/rod/lib/utils"
)

const exploreURL = "https://www.xiaohongshu.com/explore"

func routeError(route string) error {
	switch route {
	case browser.RouteVerification:
		return errVerificationRequired
	case browser.RouteLogin:
		return errLoginRequired
	}
	return nil
}

// checkPageBlocked inspects the main frame URL via pure CDP without injecting JS.
func checkPageBlocked(page *rod.Page) error {
	return routeError(browser.CheckRoute(page))
}

// checkLogin navigates to explore and requires a fresh committed top-level
// document so a reused tab cannot return stale identity state.
func checkLogin(ctx context.Context, page *rod.Page) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p := page.Context(ctx)
	committed := p.EachEvent(func(e *proto.PageFrameNavigated) bool {
		return e.Frame.ID == p.FrameID
	})
	if err := p.Navigate(exploreURL); err != nil {
		return false, err
	}
	committed()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	p = p.Sleeper(func() utils.Sleeper { return utils.BackoffSleeper(25*time.Millisecond, 100*time.Millisecond, nil) })
	err := p.Wait(rod.Eval(`() => {
        if (location.pathname.startsWith('/website-login')) return true
        const u = window.__INITIAL_STATE__?.user?.userInfo
        const info = u?.value ?? u
        if (info?.guest || document.querySelector('.login-container')) return true
        return !!(document.querySelector('.main-container .user .link-wrapper .channel') &&
            (info?.userId || info?.user_id))
    }`))
	if blocked := checkPageBlocked(p); blocked != nil {
		if errors.Is(blocked, errLoginRequired) {
			return false, nil
		}
		return false, blocked
	}
	if err != nil {
		return false, err
	}
	ok, _, err := p.Has(".main-container .user .link-wrapper .channel")
	return ok, err
}

func currentUser(ctx context.Context, page *rod.Page) (*currentUserInfo, error) {
	p := page.Context(ctx).Timeout(10 * time.Second)
	res, err := p.Eval(`() => {
		const u = window.__INITIAL_STATE__?.user
		const info = u?.userInfo?.value !== undefined ? u.userInfo.value : u?.userInfo
		if (!info || info.guest || (info.userId && info.user_id && info.userId!==info.user_id) || (info.redId && info.red_id && info.redId!==info.red_id)) return ""
		return JSON.stringify({redId: info.redId||info.red_id||"",nickname: info.nickname || "", userId: info.userId || info.user_id || ""})
	}`)
	if err != nil {
		return nil, err
	}
	raw := res.Value.Str()
	if raw == "" {
		return nil, errors.New("current user not found")
	}
	var user currentUserInfo
	if err := json.Unmarshal([]byte(raw), &user); err != nil {
		return nil, err
	}
	return &user, nil
}

func readQRFromPage(ctx context.Context, page *rod.Page, timeout time.Duration) (string, bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		if exists, _, _ := page.Has(".main-container .user .link-wrapper .channel"); exists {
			return "", true, nil
		}
		if el, err := page.Timeout(500 * time.Millisecond).Element(".login-container .qrcode-img"); err == nil {
			if src, err := el.Attribute("src"); err == nil && src != nil && *src != "" {
				return *src, false, nil
			}
		}
		if time.Now().After(deadline) {
			return "", false, errors.New("qrcode src unavailable")
		}
		if err := browser.Sleep(ctx, 200*time.Millisecond); err != nil {
			return "", false, err
		}
	}
}

func fetchQRCode(ctx context.Context, page *rod.Page) (string, bool, error) {
	p := page.Context(ctx).Timeout(30 * time.Second)
	// Reuse the explore page already loaded by checkLogin when QR is present.
	if img, ok, err := readQRFromPage(ctx, p, 3*time.Second); err == nil {
		return img, ok, nil
	}
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	if err := p.Navigate(exploreURL); err != nil {
		return "", false, err
	}
	if err := p.WaitLoad(); err != nil {
		return "", false, err
	}
	if err := browser.Sleep(ctx, 500*time.Millisecond); err != nil {
		return "", false, err
	}
	return readQRFromPage(ctx, p, 5*time.Second)
}

func waitFeedPageReady(page *rod.Page) error {
	if err := page.WaitLoad(); err != nil {
		return err
	}
	_ = page.Timeout(3*time.Second).WaitDOMStable(300*time.Millisecond, 0.1)
	return nil
}
