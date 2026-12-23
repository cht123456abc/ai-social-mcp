package xiaohongshu

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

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
func browserFailure(e error) social.Result {
	switch {
	case errors.Is(e, errVerificationRequired):
		return social.Fail("verification", "account", "需用户完成平台验证。")
	case errors.Is(e, errLoginRequired):
		return social.Fail("login_required", "account", "需用户重新登录。")
	case errors.Is(e, context.Canceled), errors.Is(e, context.DeadlineExceeded):
		return social.Fail("timeout", "read", "核对页面状态。")
	default:
		return social.PageError()
	}
}

func identify(ctx context.Context, page *rod.Page) social.Result {
	logged, err := checkLogin(ctx, page)
	if err != nil {
		return browserFailure(err)
	}
	if !logged {
		return browserFailure(errLoginRequired)
	}
	return checkedUser(ctx, page)
}

func checkedUser(ctx context.Context, page *rod.Page) social.Result {
	p := page.Context(ctx).Timeout(10 * time.Second)
	defer p.CancelTimeout()
	res, err := p.Eval(`() => {
		if (window !== top || location.origin !== 'https://www.xiaohongshu.com' || location.pathname !== '/explore') return ""
		const u=window.__INITIAL_STATE__?.user
		const info=u?.userInfo?.value ?? u?.userInfo
		if (!info || info.guest || (info.userId && info.user_id && info.userId!==info.user_id) || (info.redId && info.red_id && info.redId!==info.red_id)) return ""
		const id=info.userId || info.user_id
		return typeof id==="string" ? {id,red:info.redId||info.red_id||""} : null
	}`)
	if err != nil || !social.Valid(res.Value.Get("id").Str(), 128) {
		return social.Fail("identity_unknown", "account", "未取得稳定登录 ID。")
	}
	return social.DataResult(res.Value.Get("id").Str(), map[string]any{"red_id": res.Value.Get("red").Str()})
}

func loginQRCode(ctx context.Context, page *rod.Page) social.Result {
	logged, err := checkLogin(ctx, page)
	if err != nil {
		return browserFailure(err)
	}
	if logged {
		r := checkedUser(ctx, page)
		r.Data = nil
		return r
	}
	img, logged, err := fetchQRCode(ctx, page)
	if err != nil {
		return browserFailure(err)
	}
	if logged {
		r := checkedUser(ctx, page)
		r.Data = nil
		return r
	}
	if !strings.HasPrefix(img, "data:image/") || len(img) > 512*1024 {
		return social.PageError()
	}
	return social.DataResult("", map[string]any{"image": img, "expires_in": 120})
}
