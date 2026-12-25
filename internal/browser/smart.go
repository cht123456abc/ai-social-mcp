package browser

import (
	"context"
	"crypto/rand"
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
	d.Acquire(30 * time.Second)
	defer d.Release()

	if ctx.Err() != nil {
		return social.Fail("cancelled", "preflight", "本次操作已取消。")
	}
	switch c.Action {
	case "close":
		steps := d.smartSteps
		d.smartSteps = nil
		closed := d.closeSmartPage()
		r := social.DataResult("", map[string]any{"closed": closed})
		if closed && c.Business != "" {
			r.Data["steps"] = steps
		}
		return r

	case "open":
		doc := ""
		if c.Backend != nil {
			if !c.Backend.Empty() || !d.backendURL(c.URL) {
				return social.Fail("permission", "origin", "后台只读入口须为已登记官网的同站 HTTPS 页面。")
			}
			doc = c.URL
		} else if err := validateSmartURL(d.Host, c.URL, d.AllowLoopbackSmartURL, d.ReadPages...); err != nil {
			return social.Fail("invalid_input", "validate", "目标网址超出允许范围："+err.Error())
		}
		if err := d.ensureSmartPage(doc); err != nil {
			return social.BrowserUnavailable("browser", err)
		}
		p := d.SmartPage.Context(ctx)
		if err := p.Timeout(30 * time.Second).Navigate(strings.TrimSpace(c.URL)); err != nil {
			d.closeSmartPage()
			return social.Fail("timeout", "browser", "页面打开超时或不可达，请检查网络与链接。")
		}
		_ = p.Timeout(10 * time.Second).WaitLoad()
		_ = Sleep(ctx, 400*time.Millisecond)
		if landed, err := MainFrameURL(p); err != nil {
			d.closeSmartPage()
			return social.PageError()
		} else {
			if err := d.validateRead(landed); err != nil {
				_ = d.closeSmartPage()
				return social.Fail("permission", "browser", "页面跳转至允许范围之外，已自动关闭临时标签页："+err.Error())
			}
		}
		snap, err := d.captureSmartSnapshot(ctx, p, c.Limit)
		if err != nil {
			d.closeSmartPage()
			return social.Fail("page_changed", "browser", "读取页面失败，已关闭探索页。")
		}
		snap["headed"] = d.headed
		d.smartSteps = []string{"open"}
		return smartResult(snap)

	case "act":
		if c.Op == "" {
			return social.Unsupported()
		}
		p, failure := d.requireSmartPage(ctx)
		if failure.Code != "" {
			return failure
		}
		controls := d.smartControls
		if controls == nil || CheckRoute(p) != RouteOK {
			return social.Fail("invalid_input", "browser", "先在正常页面获取控件快照。")
		}
		if !readOperation(p, controls, c, d.smartDocument != "") {
			return social.Fail("invalid_input", "browser", "控件已变化或不支持此操作，请核对快照中的 ref 和 ops。")
		}
		if len(d.smartSteps) < 32 {
			d.smartSteps = append(d.smartSteps, c.Op)
		}
		fallthrough
	case "snapshot":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
		snap, err := d.captureSmartSnapshot(ctx, p, c.Limit)
		if err != nil {
			return social.Fail("page_changed", "browser", "读取页面快照失败，请重试或重新 open。")
		}
		return smartResult(snap)

	case "screenshot":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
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
		r := smartPageState(p, false, false)
		r.Data["full_page"], r.Data["bytes"] = c.FullPage, len(raw)
		r.Data["image"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw)
		return r

	case "wait":
		p, failRes := d.requireSmartPage(ctx)
		if failRes.Code != "" {
			return failRes
		}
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
	err := d.SmartPage.Timeout(2 * time.Second).Close()
	d.SmartPage = nil
	d.smartControls = nil
	d.smartDocument = ""
	d.smartBlocked = nil
	return err == nil
}

func (d *Session) validateRead(raw string) error {
	if d.smartDocument != "" {
		if raw == d.smartDocument {
			return nil
		}
		return fmt.Errorf("outside scoped document")
	}
	return validateSmartURL(d.Host, raw, d.AllowLoopbackSmartURL, d.ReadPages...)
}

func (d *Session) ensureSmartPage(doc string) error {
	if d.smartDocument != doc {
		d.closeSmartPage()
	}
	if err := d.ensureStarted(false, false); err != nil {
		return err
	}
	if d.SmartPage != nil {
		if _, err := d.SmartPage.Timeout(2 * time.Second).Info(); err == nil {
			return nil
		}
		d.SmartPage = nil
		d.smartControls = nil
	}
	p, err := d.newPage(d.Browser)
	if err != nil {
		return err
	}
	// Restrict only this target. Never intercept the editor or sign-in tab.
	if err = (proto.NetworkSetBypassServiceWorker{Bypass: true}).Call(p); err == nil {
		err = (proto.NetworkSetBlockedURLs{Urls: []string{"ws://*", "wss://*"}}).Call(p)
	}
	if err == nil {
		err = (proto.FetchEnable{}).Call(p)
	}
	if err != nil {
		_ = p.Close()
		return err
	}
	host, local, pages := d.Host, d.AllowLoopbackSmartURL, d.ReadPages
	var blocked chan string
	if doc != "" {
		blocked = make(chan string, 16)
	}
	d.smartBlocked = blocked
	go p.EachEvent(func(e *proto.FetchRequestPaused) {
		req := e.Request
		outside := false
		if e.ResourceType == proto.NetworkResourceTypeDocument {
			if doc != "" {
				outside = req.URL != doc
			} else {
				outside = validateSmartURL(host, req.URL, local, pages...) != nil
			}
		}
		if (req.Method != "GET" && req.Method != "HEAD") || outside {
			hintBlocked(blocked, req)
			_ = (proto.FetchFailRequest{RequestID: e.RequestID, ErrorReason: proto.NetworkErrorReasonBlockedByClient}).Call(p)
			return
		}
		_ = (proto.FetchContinueRequest{RequestID: e.RequestID}).Call(p)
	})()
	d.SmartPage = p
	d.smartDocument = doc
	return nil
}

func (d *Session) requireSmartPage(ctx context.Context) (*rod.Page, social.Result) {
	if d.Browser == nil || d.SmartPage == nil {
		return nil, social.Fail("invalid_input", "preflight", "当前平台尚未打开智能层标签页，请先调用 social_browser(action=open, url=...)。")
	}
	if _, err := d.SmartPage.Timeout(2 * time.Second).Info(); err != nil {
		d.SmartPage = nil
		d.smartControls = nil
		return nil, social.Fail("browser_unavailable", "browser", "智能层标签页已关闭，请重新调用 social_browser(action=open, url=...)。")
	}
	p := d.SmartPage.Context(ctx)
	if landed, err := MainFrameURL(p); err != nil || d.validateRead(landed) != nil {
		d.closeSmartPage()
		return nil, social.Fail("permission", "browser", "页面已离开允许来源。")
	}
	return p, social.Success()
}

func (d *Session) captureSmartSnapshot(ctx context.Context, page *rod.Page, limit int) (map[string]any, error) {
	snap, err := captureControls(ctx, page, limit, &d.smartControls, false, d.smartDocument != "", "")
	if err == nil && d.smartDocument != "" {
		backendRecords(page, snap)
		d.reportBlocked(d.smartBlocked, snap)
	}
	return snap, err
}

func captureControls(ctx context.Context, page *rod.Page, limit int, slot **proto.RuntimeRemoteObject, edit, inspect bool, record string) (map[string]any, error) {
	if limit <= 0 {
		limit = 60
	}
	if *slot != nil {
		_ = page.Release(*slot)
		*slot = nil
	}
	p := page.Context(ctx).Timeout(15 * time.Second)
	defer p.CancelTimeout()
	helper := "null"
	if record != "" {
		helper = "(" + recordDOM + ")()"
	}
	script := fmt.Sprintf(`(limit,prefix,edit,inspect,record) => { %s; return runSmartSnapshot(limit,prefix,edit,inspect,record,%s) }`, smartSnapshotJS, helper)
	controls, err := p.Evaluate(rod.Eval(script, limit, "e"+rand.Text()[:8]+"_", edit, inspect, record).ByObject())
	if err != nil {
		return nil, err
	}
	*slot = controls
	v, err := p.Evaluate(rod.Eval(`function(){return this.out}`).This(controls))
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
	if at := strings.IndexAny(urlNow, "?#"); at >= 0 {
		urlNow = urlNow[:at]
	}
	title := ""
	if info, err := page.Timeout(3 * time.Second).Info(); err == nil && info != nil {
		title = info.Title
	}
	data := map[string]any{"url": urlNow, "title": title}
	if hasMatcher {
		data["matched"] = matched
	}
	return smartResult(data)
}

func smartResult(data map[string]any) social.Result {
	r := social.DataResult("", data)
	if url, _ := data["url"].(string); ClassifyRoute(url) == RouteLogin {
		r.Advice = "只读页限制请求，跳转登录页不能证明掉线。支持账号核验的平台先用 social_inspect(live=true) 核对，勿直接重登。"
	}
	return r
}

func readOperation(p *rod.Page, controls *proto.RuntimeRemoteObject, c social.BrowserArgs, backend bool) bool {
	if c.Op == "hover" && backend && c.Text == "" {
		obj, err := p.Evaluate(rod.Eval(`function(ref){return this.resolve(ref,"hover")}`, c.Ref).This(controls).ByObject())
		if err != nil || obj.ObjectID == "" {
			return false
		}
		defer p.Release(obj)
		el, err := p.ElementFromObject(obj)
		return err == nil && el.Timeout(3*time.Second).Hover() == nil && Sleep(p.GetContext(), 150*time.Millisecond) == nil
	}
	res, err := p.Evaluate(rod.Eval(`function(ref,op,text){ return this.act(ref,op,text) }`, c.Ref, c.Op, c.Text).This(controls))
	return err == nil && res.Value.Bool()
}
