package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

//go:embed smart.js
var smartSnapshotJS string

// RunBrowser executes built-in smart browser actions on a dedicated tab within
// the platform's isolated Chrome session without disturbing the deterministic page.
func (d *Session) RunBrowser(ctx context.Context, c social.BrowserArgs) social.Result {
	d.Acquire(DefaultCDPLease)
	defer d.Release()

	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	switch c.Action {
	case "close":
		closed := d.closeSmartPage()
		return social.DataResult("", map[string]any{"closed": closed})

	case "open":
		if err := validateSmartURL(d.Domains, c.URL, d.AllowLoopbackSmartURL); err != nil {
			return social.Fail("invalid_input", "validate", "目标网址超出允许范围："+err.Error())
		}
		if err := d.ensureSmartPage(false, true); err != nil {
			return social.Fail("browser_unavailable", "browser", "检查 Chrome、本地会话或端口占用。")
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		p := d.SmartPage.Context(ctx)
		if err := p.Timeout(30 * time.Second).Navigate(strings.TrimSpace(c.URL)); err != nil {
			return social.Fail("timeout", "browser", "页面打开超时或不可达，请检查网络与链接。")
		}
		_ = p.Timeout(10 * time.Second).WaitLoad()
		_ = Sleep(ctx, 400*time.Millisecond)
		if landed, err := MainFrameURL(p); err != nil {
			d.closeSmartPage()
			return social.PageError()
		} else {
			if err := validateSmartURL(d.Domains, landed, d.AllowLoopbackSmartURL); err != nil {
				_ = d.closeSmartPage()
				return social.Fail("permission", "browser", "页面跳转至允许范围之外，已自动关闭临时标签页："+err.Error())
			}
		}
		snap, err := captureSmartSnapshot(ctx, p, c.Limit)
		if err != nil {
			return social.Fail("page_changed", "browser", "页面已打开但读取快照失败，请稍后重试 snapshot 或 screenshot。")
		}
		snap["headed"] = d.headed
		return social.DataResult("", snap)

	case "snapshot":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		snap, err := captureSmartSnapshot(ctx, p, c.Limit)
		if err != nil {
			return social.Fail("page_changed", "browser", "读取页面快照失败，请重试或重新 open。")
		}
		return social.DataResult("", snap)

	case "screenshot":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		req := &proto.PageCaptureScreenshot{
			Format:      proto.PageCaptureScreenshotFormatJpeg,
			Quality:     gson.Int(75),
			FromSurface: true,
		}
		if c.FullPage {
			req.CaptureBeyondViewport = true
		}
		raw, err := p.Timeout(15*time.Second).Screenshot(c.FullPage, req)
		if err != nil || len(raw) == 0 {
			return social.Fail("browser_unavailable", "browser", "页面截图失败，请重试或重新 open。")
		}
		urlNow, _ := MainFrameURL(p)
		title := ""
		if info, err := p.Timeout(3 * time.Second).Info(); err == nil && info != nil {
			title = info.Title
		}
		return social.DataResult("", map[string]any{
			"url":       urlNow,
			"title":     title,
			"full_page": c.FullPage,
			"bytes":     len(raw),
			"image":     "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw),
		})

	case "wait":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		waitDur := time.Duration(c.WaitMS) * time.Millisecond
		if c.Text == "" {
			if waitDur <= 0 {
				waitDur = time.Second
			}
			if err := Sleep(ctx, waitDur); err != nil {
				return social.Fail("cancelled", "browser", "等待已取消。")
			}
			return smartPageState(p, false, false)
		}
		if waitDur <= 0 {
			waitDur = 5 * time.Second
		}
		deadline := time.Now().Add(waitDur)
		matched := false
		for {
			if ctx.Err() != nil {
				return social.Fail("cancelled", "browser", "等待已取消。")
			}
			ok, err := pageContainsText(p, c.Text)
			if err == nil && ok {
				matched = true
				break
			}
			if time.Now().After(deadline) {
				break
			}
			if err := Sleep(ctx, 250*time.Millisecond); err != nil {
				return social.Fail("cancelled", "browser", "等待已取消。")
			}
		}
		return smartPageState(p, true, matched)

	default:
		return social.Unsupported()
	}
}

func (d *Session) closeSmartPage() bool {
	if d.SmartPage == nil {
		return false
	}
	_ = d.SmartPage.Timeout(2 * time.Second).Close()
	d.SmartPage = nil
	return true
}

func (d *Session) ensureSmartPage(headed, forceMode bool) error {
	if err := d.ensureStarted(headed, forceMode); err != nil {
		return err
	}
	if d.SmartPage != nil {
		if _, err := d.SmartPage.Timeout(2 * time.Second).Info(); err == nil {
			return nil
		}
		d.SmartPage = nil
	}
	p, err := d.newPage(d.Browser)
	if err != nil {
		return err
	}
	d.SmartPage = p
	return nil
}

func (d *Session) requireSmartPage(ctx context.Context) (*rod.Page, social.Result) {
	if d.Browser == nil || d.SmartPage == nil {
		return nil, social.Fail("invalid_input", "preflight", "当前平台尚未打开智能层标签页，请先调用 social_browser(action=open, url=...)。")
	}
	if _, err := d.SmartPage.Timeout(2 * time.Second).Info(); err != nil {
		d.SmartPage = nil
		return nil, social.Fail("browser_unavailable", "browser", "智能层标签页已关闭，请重新调用 social_browser(action=open, url=...)。")
	}
	p := d.SmartPage.Context(ctx)
	if landed, err := MainFrameURL(p); err != nil || validateSmartURL(d.Domains, landed, d.AllowLoopbackSmartURL) != nil {
		d.closeSmartPage()
		return nil, social.Fail("permission", "browser", "页面已离开允许来源。")
	}
	return p, social.Success()
}

func captureSmartSnapshot(ctx context.Context, page *rod.Page, limit int) (map[string]any, error) {
	if limit <= 0 {
		limit = 60
	}
	script := fmt.Sprintf(`(limit) => { %s; return runSmartSnapshot(limit) }`, smartSnapshotJS)
	v, err := page.Context(ctx).Timeout(15*time.Second).Eval(script, limit)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := v.Value.Unmarshal(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func pageContainsText(page *rod.Page, target string) (bool, error) {
	v, err := page.Timeout(3*time.Second).Eval(`(needle) => {
		const docs = [document, ...Array.from(document.querySelectorAll('iframe'), f => {
			try { return f.contentDocument } catch { return null }
		}).filter(Boolean)]
		return docs.some(d => (d.body?.innerText || '').includes(needle))
	}`, target)
	if err != nil {
		return false, err
	}
	return v.Value.Bool(), nil
}

func smartPageState(page *rod.Page, hasMatcher, matched bool) social.Result {
	urlNow, _ := MainFrameURL(page)
	title := ""
	if info, err := page.Timeout(3 * time.Second).Info(); err == nil && info != nil {
		title = info.Title
	}
	data := map[string]any{"url": urlNow, "title": title}
	if hasMatcher {
		data["matched"] = matched
	}
	return social.DataResult("", data)
}
