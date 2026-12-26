package browser

import (
	"context"
	"encoding/base64"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

func allowed(w *social.BrowserWork, raw string) bool {
	if w.ProtectedPage(raw) {
		return false
	}
	if w.Document != "" {
		return raw == w.Document || slices.Contains(w.Pages, raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" {
		return false
	}
	origin := u.Scheme + "://" + u.Host + "/"
	return origin == w.Home || origin == w.SubmitOrigin
}

// A file selection may trigger CORS preflight, multipart initiation, parts
// and completion on a dedicated storage origin. Never allow document loads.
func uploadRequest(w *social.BrowserWork, e *proto.FetchRequestPaused) bool {
	r := e.Request
	if w.ProtectedPage(r.URL) || !w.UploadActive.Load() || e.ResourceType == proto.NetworkResourceTypeDocument ||
		(r.Method != "OPTIONS" && r.Method != "PUT" && r.Method != "POST") {
		return false
	}
	u, err := url.Parse(r.URL)
	if err != nil || u.User != nil || !slices.Contains(w.UploadOrigins, u.Scheme+"://"+u.Host+"/") {
		return false
	}
	for name, value := range r.Headers {
		if strings.EqualFold(name, "Origin") {
			return value.Str()+"/" == w.SubmitOrigin
		}
	}
	return false
}

// Apply the same policy to a CORS preflight and its actual request.
func pageMutation(w *social.BrowserWork, e *proto.FetchRequestPaused) bool {
	r := e.Request
	u, err := url.Parse(r.URL)
	if err != nil || u.User != nil || (u.Scheme != "https" && !strings.HasPrefix(w.SubmitOrigin, "http://127.0.0.1:")) || w.PageRequest == nil || w.ProtectedPage(r.URL) {
		return false
	}
	method := r.Method
	var origin string
	if method == "OPTIONS" {
		method = ""
	}
	for name, value := range r.Headers {
		if strings.EqualFold(name, "Origin") {
			origin = value.Str() + "/"
		}
		if r.Method == "OPTIONS" && strings.EqualFold(name, "Access-Control-Request-Method") {
			method = value.Str()
		}
	}
	if origin != w.SubmitOrigin || method == "" {
		return false
	}
	if e.ResourceType == proto.NetworkResourceTypeDocument {
		// Native forms must POST to an explicitly bound same-origin page.
		if !w.AllowForm || method != "POST" || !allowed(w, r.URL) {
			return false
		}
	} else if w.PageRequest(u, method, false) {
		return true
	}
	if !w.FinalActive.Load() || !w.PageRequest(u, method, true) {
		return false
	}
	if r.Method == "OPTIONS" {
		return true
	}
	if !w.FinalActive.CompareAndSwap(true, false) {
		return false
	}
	w.FinalSent.Store(true)
	return true
}

// Keep write-enabled browsing separate from the GET-only exploration tab.
func guardPage(p *rod.Page, w *social.BrowserWork, readOnly bool) bool {
	if (proto.NetworkSetBypassServiceWorker{Bypass: true}).Call(p) != nil ||
		(proto.NetworkSetBlockedURLs{Urls: []string{"ws://*", "wss://*"}}).Call(p) != nil ||
		(proto.FetchEnable{}).Call(p) != nil {
		return false
	}
	go p.EachEvent(func(e *proto.FetchRequestPaused) {
		r := e.Request
		mutation := r.Method != "GET" && r.Method != "HEAD"
		external := (mutation || e.ResourceType == proto.NetworkResourceTypeDocument) && !allowed(w, r.URL)
		if w.Document != "" && mutation && !readOnly {
			external = !pageMutation(w, e)
		}
		if mutation && readOnly || external && (readOnly || !uploadRequest(w, e)) {
			hintBlocked(w.Blocked, r)
			_ = (proto.FetchFailRequest{RequestID: e.RequestID, ErrorReason: proto.NetworkErrorReasonBlockedByClient}).Call(p)
			return
		}
		_ = (proto.FetchContinueRequest{RequestID: e.RequestID}).Call(p)
	})()
	return true
}

func (d *Session) controlPage(ctx context.Context, w *social.BrowserWork, c social.BrowserArgs) (*rod.Page, social.Result) {
	denied := social.Fail("permission", "origin", "仅限本次授权来源和原标签页。")
	if w.Home == "" {
		w.Home = "https://" + d.Host + "/"
		if d.AllowLoopbackSmartURL && strings.HasPrefix(d.Host, "127.0.0.1:") {
			w.Home = "http://" + d.Host + "/"
		}
	}
	if c.Action == "open" && (!allowed(w, c.URL) || ClassifyRoute(c.URL) != RouteOK) {
		return nil, denied
	}
	if w.Page == nil {
		p, err := d.CapabilityPage()
		if err != nil {
			return nil, social.BrowserUnavailable("browser", err)
		}
		if c.Action == "open" {
			p, err = d.newPage(p.Browser())
			if err != nil {
				return nil, social.BrowserUnavailable("browser", err)
			}
		} else {
			// Lease the actual document, including unsaved edits, to this grant.
			// A subsequent capability receives a new page with no interception.
			d.Page = nil
		}
		if !guardPage(p, w, false) {
			_ = p.Close()
			return nil, denied
		}
		w.Close = func() { _ = p.Timeout(2 * time.Second).Close() }
		w.Page = p
	}
	p := w.Page.Context(ctx)
	if c.Action == "open" {
		w.UploadActive.Store(false)
		if p.Navigate(c.URL) != nil || p.WaitLoad() != nil {
			return nil, social.PageError()
		}
	}
	raw, err := MainFrameURL(p)
	if err != nil || !allowed(w, raw) {
		return nil, denied
	}
	if route := ClassifyRoute(raw); route != "" {
		return nil, social.Fail(route, "browser", "请先完成登录或验证。")
	}
	return p, social.Success()
}

// Compare exact visible non-editable evidence. Never use a substring of
// a caption, form value, or invisible DOM text as identity or receipt.
const visibleEvidence = `() => {
 const roots=[document], lines=[]
 for(const root of roots){
   for(const el of root.querySelectorAll('*')){
     if(el.shadowRoot && roots.length<48)roots.push(el.shadowRoot)
     if(el.tagName==='IFRAME' && el.contentDocument && roots.length<48 &&
       el.getClientRects().length && el.contentDocument.location.origin===location.origin)roots.push(el.contentDocument)
     if(el.closest('form,button,textarea,input,select,[contenteditable],[inert],[aria-hidden=true]')||
        !el.getClientRects().length || !el.checkVisibility({visibilityProperty:true,opacityProperty:true}))continue
     for(const n of el.childNodes)if(n.nodeType===3 && n.data.trim())lines.push(n.data.trim())
     if(lines.length>5000)return null
   }
 }
 return lines
}`

func evidence(p *rod.Page) ([]string, bool) {
	v, err := p.Eval(visibleEvidence)
	var lines []string

	if err != nil || v.Value.Unmarshal(&lines) != nil || lines == nil {
		return nil, false
	}
	return lines, true
}
func uniqueLine(lines []string, text string) bool {
	n := 0
	for _, line := range lines {
		if line == text {
			n++
		}
	}
	return n == 1
}

func owner(ctx context.Context, p *rod.Page, w *social.BrowserWork, action string) social.Result {
	bad := social.Fail("account_mismatch", "grant", "当前页面无法唯一核实已授权账号。")
	if w.CheckPage != nil {
		return w.CheckPage(ctx, p, action)
	}
	if w.CheckAccount == nil {
		if lines, ok := evidence(p); ok && uniqueLine(lines, w.Account) {
			return social.Success()
		}
		return bad
	}
	tab, err := p.Browser().Context(ctx).Page(proto.TargetCreateTarget{Background: true})
	if err != nil {
		return bad
	}
	defer tab.Close()
	id := w.CheckAccount(ctx, tab)
	if id.Code != "" {
		return id
	}
	raw, err := MainFrameURL(tab)
	if err != nil || !strings.HasPrefix(raw, w.Home) || ClassifyRoute(raw) != RouteOK || id.State != "ok" || id.Account != w.Account {
		return bad
	}
	return social.Success()
}

func independent(from, to, text string) bool {
	a, e := url.Parse(from)
	b, f := url.Parse(to)
	if e != nil || f != nil || a.Host == b.Host && a.Path == b.Path {
		return false
	}
	decoded, err := url.QueryUnescape(to)
	return err == nil && (text == "" || !strings.Contains(decoded, text))
}

func confirmEvidence(ctx context.Context, p *rod.Page, w *social.BrowserWork, c social.BrowserArgs) social.Result {
	bad := social.Fail("unconfirmed", "receipt", "需要提交后出现且在独立核实页唯一可见的新回执标识。")
	if w.CheckURL != "" && c.URL == "" {
		c.URL = w.CheckURL
	}
	authorized := allowed(w, c.URL)
	if w.CheckURL != "" {
		authorized = c.URL == w.CheckURL
	}
	if w.Before == nil || !authorized || !social.Valid(c.Text, 128) || len(c.Text) < 4 ||
		c.Text == w.Account || slices.Contains(w.Values, c.Text) || w.Before[social.Digest(c.Text)] {
		return bad
	}
	raw, err := MainFrameURL(p)
	if err != nil || !independent(raw, c.URL, c.Text) || ClassifyRoute(c.URL) != RouteOK {
		return bad
	}
	lines, ok := evidence(p)
	if !ok || !uniqueLine(lines, c.Text) {
		return bad
	}
	if w.IndependentWitness {
		if !uniqueLine(lines, w.Account) || !readWitness(ctx, p, c.URL, func(tab *rod.Page) bool {
			rows, ok := evidence(tab)
			return ok && uniqueLine(rows, w.Account) && uniqueLine(rows, c.Text)
		}) {
			return bad
		}
		return social.Verified(w.Account, "smart_"+social.Digest(c.Text)[:32])
	}
	tab, err := p.Browser().Context(ctx).Page(proto.TargetCreateTarget{Background: true})
	if err != nil {
		return bad
	}
	defer tab.Close()
	if !guardPage(tab, w, true) || tab.Navigate(c.URL) != nil || tab.WaitLoad() != nil {
		return bad
	}
	landed, err := MainFrameURL(tab)
	if err != nil || !allowed(w, landed) || ClassifyRoute(landed) != RouteOK || !independent(raw, landed, c.Text) {
		return bad
	}
	rows, ok := evidence(tab)
	if !ok || !uniqueLine(rows, c.Text) {
		return bad
	}
	if id := owner(ctx, tab, w, "verify"); id.Code != "" {
		return id
	}
	return social.Verified(w.Account, "smart_"+social.Digest(c.Text)[:32])
}

func dispatch(p *rod.Page, w *social.BrowserWork, c social.BrowserArgs, before func(string) bool) social.Result {
	bad := social.Fail("invalid_input", "control", "控件编号已变化或参数超出授权。请重新观察。")
	if w.Controls == nil || !slices.Contains([]string{"upload", "type", "select", "scroll", "hover", "press", "click"}, c.Op) {
		return bad
	}
	kind, err := p.Evaluate(rod.Eval(`function(ref,op,final,text){return this.describe(ref,op,final,text)}`, c.Ref, c.Op, c.Action == "submit", c.Text).This(w.Controls))
	if err != nil || !slices.Contains([]string{"input", "button", "label", "a", "textarea", "editable", "select", "summary", "element"}, kind.Value.Str()) {
		return bad
	}
	var file string
	switch c.Op {
	case "upload":
		i, e := strconv.Atoi(c.Text)
		if e != nil || i < 1 || i > len(w.Files) {
			return bad
		}
		file = w.Files[i-1]
	case "click", "scroll", "hover":
		if c.Text != "" {
			return bad
		}
	case "press":
		if !slices.Contains([]string{"Enter", "Tab", "ArrowUp", "ArrowDown", "ArrowRight", "ArrowLeft", "Escape", " "}, c.Text) {
			return bad
		}
	}
	if c.Action == "submit" {
		w.UploadActive.Store(false)
		lines, ok := evidence(p)
		if !ok {
			return social.PageError()
		}
		w.Before = make(map[string]bool, len(lines))
		for _, line := range lines {
			w.Before[social.Digest(line)] = true
		}
	}
	raw, e := MainFrameURL(p)
	if e != nil || !allowed(w, raw) || ClassifyRoute(raw) != "" ||
		c.Action == "submit" && w.SubmitOrigin != "" && !strings.HasPrefix(raw, w.SubmitOrigin) || !before(c.Action+"."+c.Op+"."+kind.Value.Str()) {
		return bad
	}
	if w.AllowPrepare {
		w.PrepareActive.Store(c.Action == "act")
	}
	if file != "" || c.Op == "hover" || (w.Document != "" && c.Op == "click") {
		obj, err := p.Evaluate(rod.Eval(`function(ref,op){return this.resolve(ref,op)}`, c.Ref, c.Op).This(w.Controls).ByObject())
		if err != nil || obj.ObjectID == "" {
			return bad
		}
		defer p.Release(obj)
		el, err := p.ElementFromObject(obj)
		if err != nil {
			return bad
		}
		if c.Op == "click" {
			// Hit-test the visible descendant, including SVG icons inside pointer wrappers.
			if c.Action == "submit" {
				w.FinalActive.Store(true)
				time.AfterFunc(10*time.Second, func() { w.FinalActive.Store(false) })
			}
			if el.Timeout(3*time.Second).Click(proto.InputMouseButtonLeft, 1) != nil {
				w.FinalActive.Store(false)
				return bad
			}
			return social.Success()
		}
		if c.Op == "hover" {
			if el.Timeout(3*time.Second).Hover() != nil {
				return bad
			}
			return social.Success()
		}
		w.UploadActive.Store(len(w.UploadOrigins) > 0 && strings.HasPrefix(raw, w.SubmitOrigin))
		if el.SetFiles([]string{file}) != nil {
			w.UploadActive.Store(false)
			return bad
		}
	} else {
		res, err := p.Evaluate(rod.Eval(`function(ref,op,text){return this.act(ref,op,text)}`, c.Ref, c.Op, c.Text).This(w.Controls).ByUser())
		if err != nil || !res.Value.Bool() {
			return bad
		}
	}
	return social.Success()
}

// Control runs under the profile lease. The Agent chooses the next action
// from live snapshots. The journal callback runs before any input event.
func (d *Session) Control(ctx context.Context, w *social.BrowserWork, c social.BrowserArgs, before func(string) bool) social.Result {
	if c.Backend != nil && !d.bindBackend(w, c) {
		return social.Fail("permission", "scope", "核对本次后台地址、同站来源、请求范围与复核条件。")
	}
	p, status := d.controlPage(ctx, w, c)
	if status.Code != "" {
		return status
	}
	switch c.Action {
	case "snapshot":
	case "open":
		if c.Authorize != nil || w.Document != "" || w.CheckAccount != nil {
			if r := owner(ctx, p, w, c.Action); r.Code != "" {
				return r
			}
		}
	case "wait":
		if Sleep(ctx, time.Duration(c.WaitMS)*time.Millisecond) != nil {
			return social.PageError()
		}
	case "screenshot":
		shot, err := (proto.PageCaptureScreenshot{Format: proto.PageCaptureScreenshotFormatJpeg, Quality: gson.Int(75), CaptureBeyondViewport: c.FullPage}).Call(p)
		if err != nil {
			return social.PageError()
		}
		return social.DataResult("", map[string]any{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(shot.Data)})
	case "verify":
		if w.RequireRequest && !w.FinalSent.Load() {
			return social.Fail("unconfirmed", "request", "未观察到本次提交请求，保持只读。")
		}
		if w.CheckPage != nil {
			return w.CheckPage(ctx, p, c.Action)
		}
		return confirmEvidence(ctx, p, w, c)
	case "act", "submit":
		if w.Document != "" && c.Action == "submit" && c.Op != "click" {
			return social.Fail("invalid_input", "control", "仅支持点击已核对的确认控件。")
		}
		if r := owner(ctx, p, w, c.Action); r.Code != "" {
			return r
		}
		if r := dispatch(p, w, c, before); r.Code != "" {
			return r
		}
		_ = Sleep(ctx, 150*time.Millisecond)
	default:
		return social.Unsupported()
	}
	if _, r := d.controlPage(ctx, w, social.BrowserArgs{}); r.Code != "" {
		return r
	}
	snap, err := captureControls(ctx, p, c.Limit, &w.Controls, !w.Submitted, false, w.Record)
	if err != nil {
		return social.PageError()
	}
	d.reportBlocked(w.Blocked, snap)
	return social.DataResult("", snap)
}
