package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

//go:embed smart.js
var smartSnapshotJS string

var keyNameMap = map[string]input.Key{
	"Enter":      input.Enter,
	"Escape":     input.Escape,
	"Tab":        input.Tab,
	"Backspace":  input.Backspace,
	"Delete":     input.Delete,
	"Space":      input.Space,
	"ArrowUp":    input.ArrowUp,
	"ArrowDown":  input.ArrowDown,
	"ArrowLeft":  input.ArrowLeft,
	"ArrowRight": input.ArrowRight,
	"Home":       input.Home,
	"End":        input.End,
	"PageUp":     input.PageUp,
	"PageDown":   input.PageDown,
}

// RunBrowser executes built-in smart browser actions on a dedicated tab within
// the platform's isolated Chrome session without disturbing the deterministic page.
func (d *Session) RunBrowser(ctx context.Context, c social.Command) social.Result {
	d.Acquire(DefaultCDPLease)
	defer d.Release()

	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	platform := c.Platform
	if platform == "" {
		platform = d.PlatformName
	}

	switch c.Op {
	case "browser_close":
		closed := d.closeSmartPage()
		return social.DataResult("", map[string]any{"closed": closed})

	case "browser_open":
		if err := ValidateSmartURL(platform, c.Browser.URL, d.AllowLoopbackSmartURL); err != nil {
			return social.Fail("invalid_input", "validate", "目标网址超出允许范围："+err.Error())
		}
		if d.OnCDP != nil {
			d.OnCDP()
		}
		if err := d.ensureSmartPage(c.Browser.Headed, true); err != nil {
			return social.Fail("browser_unavailable", "browser", "检查 Chrome、本地会话或端口占用。")
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		p := d.SmartPage.Context(ctx)
		if err := p.Timeout(30 * time.Second).Navigate(strings.TrimSpace(c.Browser.URL)); err != nil {
			return social.Fail("timeout", "browser", "页面打开超时或不可达，请检查网络与链接。")
		}
		_ = p.Timeout(10 * time.Second).WaitLoad()
		_ = Sleep(ctx, 400*time.Millisecond)
		if landed, err := MainFrameURL(p); err == nil && landed != "" && landed != "about:blank" {
			if err := ValidateSmartURL(platform, landed, d.AllowLoopbackSmartURL); err != nil {
				_ = d.closeSmartPage()
				return social.Fail("permission", "browser", "页面跳转至允许范围之外，已自动关闭临时标签页："+err.Error())
			}
		}
		snap, err := captureSmartSnapshot(ctx, p, c.Browser.Limit)
		if err != nil {
			return social.Fail("page_changed", "browser", "页面已打开但读取快照失败，请稍后重试 snapshot 或 screenshot。")
		}
		snap["headed"] = d.headed
		return social.DataResult("", snap)

	case "browser_snapshot":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		snap, err := captureSmartSnapshot(ctx, p, c.Browser.Limit)
		if err != nil {
			return social.Fail("page_changed", "browser", "读取页面快照失败，请重试或重新 open。")
		}
		return social.DataResult("", snap)

	case "browser_screenshot":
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
		if c.Browser.FullPage {
			req.CaptureBeyondViewport = true
		}
		raw, err := p.Timeout(15 * time.Second).Screenshot(c.Browser.FullPage, req)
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
			"full_page": c.Browser.FullPage,
			"bytes":     len(raw),
			"image":     "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw),
		})

	case "browser_wait":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		waitDur := time.Duration(c.Browser.WaitMS) * time.Millisecond
		if c.Browser.Text == "" {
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
			ok, err := pageContainsText(p, c.Browser.Text)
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

	case "browser_act":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		d.leaseUntil = time.Now().Add(DefaultCDPLease)
		return d.execSmartAct(ctx, p, platform, c.Browser)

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
	return d.SmartPage.Context(ctx), social.Success()
}

func captureSmartSnapshot(ctx context.Context, page *rod.Page, limit int) (map[string]any, error) {
	if limit <= 0 {
		limit = 60
	}
	script := fmt.Sprintf(`(limit) => { %s; return runSmartSnapshot(limit) }`, smartSnapshotJS)
	v, err := page.Context(ctx).Timeout(15 * time.Second).Eval(script, limit)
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
	v, err := page.Timeout(3 * time.Second).Eval(`(needle) => {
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

func findSmartElement(ctx context.Context, page *rod.Page, ref, selector string) (*rod.Element, error) {
	sel := strings.TrimSpace(selector)
	if ref != "" {
		sel = fmt.Sprintf(`[data-ai-social-ref="%s"]`, ref)
	}
	if sel == "" {
		return nil, errors.New("missing target")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		p := page.Context(ctx).Timeout(2 * time.Second)
		if ok, el, err := p.Has(sel); err == nil && ok && el != nil {
			return el, nil
		}
		if frames, err := p.Elements("iframe"); err == nil {
			for _, f := range frames {
				fp, err := f.Frame()
				if err != nil || fp == nil {
					continue
				}
				if ok, el, err := fp.Context(ctx).Timeout(2 * time.Second).Has(sel); err == nil && ok && el != nil {
					return el, nil
				}
			}
		}
		if time.Now().After(deadline) {
			break
		}
		if err := Sleep(ctx, 150*time.Millisecond); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("element not found: %s", sel)
}

func (d *Session) execSmartAct(ctx context.Context, page *rod.Page, platform string, b social.Browser) social.Result {
	switch b.Kind {
	case "click":
		el, err := findSmartElement(ctx, page, b.Ref, b.Selector)
		if err != nil {
			return social.Fail("not_found", "browser", "未找到目标控件，请先重新 snapshot 获取最新 ref。")
		}
		_ = el.ScrollIntoView()
		_ = Sleep(ctx, timings[BeforeClick].sample())
		if err := el.Timeout(8*time.Second).Click(proto.InputMouseButtonLeft, 1); err != nil {
			// Fallback to DOM click for custom overlays/wrappers.
			if _, jsErr := el.Timeout(4 * time.Second).Eval(`() => this.click()`); jsErr != nil {
				return social.Fail("page_changed", "browser", "点击目标失败，控件可能已隐藏或变化，请重新 snapshot。")
			}
		}
		_ = Sleep(ctx, timings[AfterClick].sample())

	case "type":
		el, err := findSmartElement(ctx, page, b.Ref, b.Selector)
		if err != nil {
			return social.Fail("not_found", "browser", "未找到输入控件，请先重新 snapshot 获取最新 ref。")
		}
		_ = el.ScrollIntoView()
		if err := el.Timeout(5 * time.Second).Focus(); err != nil {
			_ = el.Timeout(5*time.Second).Click(proto.InputMouseButtonLeft, 1)
		}
		if b.Clear {
			_, _ = el.Timeout(3 * time.Second).Eval(`() => {
				if ('value' in this) {
					this.value = ''
					this.dispatchEvent(new Event('input', { bubbles: true }))
				} else if (this.isContentEditable) {
					this.innerText = ''
					this.dispatchEvent(new Event('input', { bubbles: true }))
				}
			}`)
		}
		if strings.ContainsAny(b.Text, "\r\n") {
			if err := TypeLines(ctx, el.Page(), b.Text); err != nil {
				return social.Fail("page_changed", "browser", "多行输入失败，请检查输入框状态。")
			}
		} else {
			if err := TypeText(ctx, el.Page(), b.Text); err != nil {
				return social.Fail("page_changed", "browser", "输入文本失败，请检查输入框状态。")
			}
		}
		_ = Sleep(ctx, timings[AfterType].sample())

	case "press":
		if b.Ref != "" || strings.TrimSpace(b.Selector) != "" {
			el, err := findSmartElement(ctx, page, b.Ref, b.Selector)
			if err != nil {
				return social.Fail("not_found", "browser", "未找到聚焦目标，请先重新 snapshot。")
			}
			_ = el.Timeout(4 * time.Second).Focus()
		}
		key, ok := keyNameMap[b.KeyName]
		if !ok {
			return social.Fail("invalid_input", "validate", "不支持的按键名。")
		}
		if err := page.Keyboard.Type(key); err != nil {
			return social.Fail("browser_unavailable", "browser", "按键发送失败。")
		}
		_ = Sleep(ctx, timings[AfterClick].sample())

	case "scroll":
		delta := b.DeltaY
		if delta == 0 {
			delta = 600
		}
		if b.Ref != "" || strings.TrimSpace(b.Selector) != "" {
			el, err := findSmartElement(ctx, page, b.Ref, b.Selector)
			if err != nil {
				return social.Fail("not_found", "browser", "未找到滚动容器，请先重新 snapshot。")
			}
			if _, err := el.Timeout(4*time.Second).Eval(`(dy) => this.scrollBy(0, dy)`, delta); err != nil {
				return social.Fail("browser_unavailable", "browser", "局部滚动失败。")
			}
		} else {
			if _, err := page.Timeout(4*time.Second).Eval(`(dy) => window.scrollBy(0, dy)`, delta); err != nil {
				return social.Fail("browser_unavailable", "browser", "页面滚动失败。")
			}
		}
		_ = Sleep(ctx, 250*time.Millisecond)

	case "select":
		el, err := findSmartElement(ctx, page, b.Ref, b.Selector)
		if err != nil {
			return social.Fail("not_found", "browser", "未找到下拉选择控件，请先重新 snapshot。")
		}
		v, err := el.Timeout(4*time.Second).Eval(`(target) => {
			if (this.tagName !== 'SELECT') return false
			const opts = [...this.options]
			const hit = opts.find(o => o.value === target || (o.textContent || '').trim() === target)
			if (!hit) return false
			this.value = hit.value
			this.dispatchEvent(new Event('input', { bubbles: true }))
			this.dispatchEvent(new Event('change', { bubbles: true }))
			return true
		}`, b.Text)
		if err != nil || !v.Value.Bool() {
			return social.Fail("not_found", "browser", "未能选中对应选项，请确认目标是 <select> 且选项文案/值正确。")
		}
		_ = Sleep(ctx, timings[AfterClick].sample())

	case "upload":
		for _, p := range b.Files {
			if !media.Valid(d.Root, p) {
				return social.Fail("invalid_asset", "preflight", "仅允许上传 .local/data/media 目录下的有效非空本地文件（不可为符号链接）。")
			}
		}
		sel := b.Selector
		if b.Ref == "" && strings.TrimSpace(sel) == "" {
			sel = `input[type="file"]`
		}
		el, err := findSmartElement(ctx, page, b.Ref, sel)
		if err != nil {
			return social.Fail("not_found", "browser", "未找到文件上传控件（input[type=file]），请先 snapshot 检查页面。")
		}
		if err := el.Timeout(10 * time.Second).SetFiles(b.Files); err != nil {
			return social.Fail("page_changed", "browser", "设置上传文件失败，请确认目标是文件输入框。")
		}
		_ = Sleep(ctx, 400*time.Millisecond)

	default:
		return social.Fail("invalid_input", "validate", "不支持的 act kind。")
	}

	// Re-check landed URL in case a click navigated outside allowed boundaries.
	if landed, err := MainFrameURL(page); err == nil && landed != "" && landed != "about:blank" {
		if err := ValidateSmartURL(platform, landed, d.AllowLoopbackSmartURL); err != nil {
			_ = d.closeSmartPage()
			return social.Fail("permission", "browser", "交互后跳转至允许范围之外，已自动关闭临时标签页："+err.Error())
		}
	}

	urlNow, _ := MainFrameURL(page)
	title := ""
	if info, err := page.Timeout(3 * time.Second).Info(); err == nil && info != nil {
		title = info.Title
	}
	return social.DataResult("", map[string]any{
		"kind":  b.Kind,
		"url":   urlNow,
		"title": title,
	})
}
