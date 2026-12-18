package creator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func validVideo(c social.Command, private bool) bool {
	opts := c.Options
	if opts.Visibility != "公开可见" && !(private && opts.Visibility == "仅自己可见") {
		return false
	}
	opts.Visibility = ""
	return opts.Empty() && len(c.Media.Tags) == 0 && !strings.ContainsAny(c.Media.Title, "\r\n") && strings.EqualFold(filepath.Ext(c.Media.Video), ".mp4")
}

// Upload exactly the bytes bound to the task, even if the caller replaces the file.
func (d *Driver) Fingerprint(ctx context.Context, c *social.Command) error {
	if c.Op != "publish_with_video" {
		return nil
	}
	tmp, err := os.CreateTemp(d.Root, "upload-*.mp4")
	if err != nil {
		return err
	}
	d.asset = tmp.Name()
	defer tmp.Close()
	hash, err := media.Hash(ctx, d.Root, c.Media.Video, tmp)
	if err != nil {
		return err
	}
	c.Media.Video = hash
	return nil
}

const uploadInput = `originURL=>{
 if(location.origin!==originURL)return null
 const inputs=Array.from(document.querySelectorAll('input[type=file]')).filter(e=>/video|mp4/i.test(e.accept)&&!e.files.length)
 return inputs.length===1?inputs[0]:null
}`

func (d *Driver) targetFrames(p *rod.Page) []*rod.Page {
	if !d.Frame {
		return []*rod.Page{p}
	}
	frames, err := p.Elements("iframe")
	if err != nil {
		return nil
	}
	var out []*rod.Page
	for _, f := range frames {
		if fp, err := f.Frame(); err == nil && fp != nil {
			out = append(out, fp)
		}
	}
	return out
}

func (d *Driver) openUpload(p *rod.Page) bool {
	if p.Navigate(d.Origin+d.Upload) != nil {
		return false
	}
	browser.Delay(p.GetContext(), browser.AfterNavigate)
	if d.UploadEntryButton == "" {
		return true
	}
	// Some SPA creator consoles redirect direct upload loads back to home; click the configured entry button.
	deadline := time.Now().Add(12 * time.Second)
	clicked := false
	for p.GetContext().Err() == nil && time.Now().Before(deadline) {
		v, err := p.Eval(`(originURL, uploadPath, homePath, entryButton) => {
			if (location.origin !== originURL) return {state: 'wait'}
			if (location.pathname === uploadPath) return {state: 'ready'}
			if (location.pathname !== homePath) return {state: 'wait'}
			const docs = [document, ...Array.from(document.querySelectorAll('iframe'), f => f.contentDocument).filter(Boolean)]
			for (const doc of docs) {
				const btn = [...doc.querySelectorAll('button,[role=button]')].find(e => e.getClientRects().length && (e.innerText || '').trim() === entryButton)
				if (btn) {
					btn.scrollIntoView({block:'center',behavior:'instant'})
					const r = btn.getBoundingClientRect()
					if (r.width <= 0 || r.height <= 0) continue
					let x = r.left + r.width/2, y = r.top + r.height/2
					const f = btn.ownerDocument.defaultView.frameElement
					if (f) {
						const b = f.getBoundingClientRect()
						if (b.width > 0 || b.height > 0) { x += b.left + f.clientLeft; y += b.top + f.clientTop }
					}
					return {state: 'click', box: {x, y, w: r.width, h: r.height}}
				}
			}
			return {state: 'wait'}
		}`, d.Origin, d.Upload, d.Home, d.UploadEntryButton)
		if err == nil {
			var res struct {
				State string       `json:"state"`
				Box   *browser.Box `json:"box,omitempty"`
			}
			if v.Value.Unmarshal(&res) == nil {
				if res.State == "ready" {
					return true
				}
				if res.State == "click" && !clicked && res.Box != nil {
					browser.Delay(p.GetContext(), browser.BeforeClick)
					if browser.ClickBox(p, *res.Box, nil) != nil {
						return false
					}
					clicked = true
					browser.Delay(p.GetContext(), browser.AfterClick)
					continue
				}
			}
		}
		time.Sleep(350 * time.Millisecond)
	}
	return false
}

func (d *Driver) input(p *rod.Page) *rod.Element {
	for p.GetContext().Err() == nil {
		for _, target := range d.targetFrames(p) {
			el, err := target.Timeout(1500 * time.Millisecond).ElementByJS(rod.Eval(uploadInput, d.Origin))
			if err == nil && el != nil {
				return el
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil
}

// The final check and click share a capture-phase guard. Only the configure
// stage may change controls. Never retry the submit stage, even on a transport error.
const form = `(originURL,path,frame,title,body,visibility,button,stage)=>{
 if(location.origin!==originURL||location.pathname!==path)return {ok:false,reason:'route_mismatch'}
 const docs=frame
   ? Array.from(document.querySelectorAll("iframe"),f=>f.contentDocument).filter(d=>d&&d.location.origin===originURL)
   : [document]
 const vis=(d,s)=>Array.from(d.querySelectorAll(s)).filter(e=>e.getClientRects().length)
 const doc=docs.find(d=>vis(d,'input[placeholder*="标题"]').length===1&&vis(d,'[contenteditable]:not([contenteditable=false])').length===1)
 if(!doc)return {ok:false,reason:'editor_missing'}
 const visible=s=>vis(doc,s)
 const fields=visible('input[placeholder*="标题"]'),editors=visible('[contenteditable]:not([contenteditable=false])')
 if(fields.length!==1||editors.length!==1)return {ok:false,reason:'editor_missing'}
 const field=fields[0],editor=editors[0]
 const norm=s=>String(s||'').replace(/\u200b/g,'').replace(/\r\n?/g,'\n').replace(/[\t \u00a0]+/g,' ').replace(/ *\n */g,'\n').replace(/\n+/g,'\n').trim()
 const content=()=>norm(editor.innerText)
 const wantBody=norm(body)
 const boxOf=el=>{
   el.scrollIntoView({block:'center',behavior:'instant'})
   const rect=el.getBoundingClientRect()
   if(rect.width<=0||rect.height<=0)return null
   let x=rect.left+rect.width/2, y=rect.top+rect.height/2
   if(frame){
     const f=el.ownerDocument.defaultView.frameElement
     if(f){
       const bounds=f.getBoundingClientRect()
       if(bounds.width>0||bounds.height>0){x+=bounds.left+f.clientLeft;y+=bounds.top+f.clientTop}
     }
   }
   return {x,y,w:rect.width,h:rect.height}
 }
 if(stage==='fill'){
   return (!field.value&&!content())?{ok:true}:{ok:false,reason:'fields_not_empty'}
 }
 const check=mode=>{
   if(location.origin!==originURL||location.pathname!==path)return 'route_mismatch'
   if(field.value!==title)return 'title_mismatch'
   if(content()!==wantBody)return 'content_mismatch'
   const res=(SITE_EDITOR)(doc,mode,visibility,boxOf)
   if(res&&typeof res==='object'&&typeof res.x==='number')return res
   if(typeof res==='string')return res
   if(res!==true)return mode==='configure'?'editor_controls_not_ready':'configure_control_unavailable'
   const btns=visible('button,[role=button]').filter(e=>e.innerText.trim()===button)
   if(btns.length!==1)return 'submit_button_missing'
   if(btns[0].disabled||btns[0].getAttribute("aria-disabled")==="true")return 'submit_button_disabled'
   return true
 }
 if(stage==='configure'){
   const res=check('configure')
   if(res===true)return {ok:true}
   if(typeof res==='object')return {ok:false,click:res,reason:'configure_control'}
   return {ok:false,reason:res}
 }
 if(stage==='submit'){
   const res=check('check')
   if(res!==true)return {ok:false,reason:typeof res==='string'?res:'submit_not_ready'}
   const btn=visible('button,[role=button]').filter(e=>e.innerText.trim()===button)[0]
   const box=boxOf(btn)
   if(!box)return {ok:false,reason:'submit_button_missing'}
   doc.defaultView.addEventListener('click',e=>{
     if(!e.composedPath().includes(btn)||!btn.isConnected||check('check')!==true){
       e.preventDefault()
       e.stopImmediatePropagation()
     }
   },{capture:true,once:true})
   return {ok:true,click:box}
 }
 return {ok:false,reason:'invalid_stage'}
}`

type formState struct {
	OK     bool         `json:"ok"`
	Click  *browser.Box `json:"click,omitempty"`
	Reason string       `json:"reason,omitempty"`
}

var publishReasonText = map[string]string{
	"route_mismatch":                "发布页路由变化或未停留在预期编辑页",
	"editor_missing":                "未找到唯一的标题输入框或正文编辑器",
	"fields_not_empty":              "发布表单初始字段非空",
	"title_mismatch":                "标题输入框内容与目标不一致",
	"content_mismatch":              "正文编辑器内容与目标不一致",
	"visibility_not_ready":          "可见范围选项未匹配或未就绪",
	"visibility_unsupported":        "当前可见范围不受该平台支持",
	"schedule_not_ready":            "发布时间选项未就绪",
	"location_missing":              "未找到位置选项控件",
	"location_not_ready":            "位置选项尚未切至不显示位置",
	"cover_not_ready":               "视频封面预览尚未生成",
	"upload_failed":                 "平台提示视频上传失败",
	"uploading":                     "视频仍在上传或处理中",
	"editor_controls_not_ready":     "发布页控件尚未就绪",
	"configure_control":             "发布选项仍在等待切换生效",
	"configure_control_unavailable": "发布选项控件当前不可点击",
	"submit_button_missing":         "未找到唯一的发布按钮",
	"submit_button_disabled":        "发布按钮处于禁用状态",
	"eval_failed":                   "读取发布表单状态失败",
	"click_control_failed":          "点击发布选项失败",
}

func describePublishFailure(phase, reason string) string {
	detail := publishReasonText[reason]
	if detail == "" {
		detail = "发布表单未能在预期时间内就绪"
	}
	return "发布前在 " + phase + " 阶段未就绪（" + detail + "），尚未点击发布。"
}

func publishFail(code, phase, reason, advice string) social.Result {
	if advice == "" {
		advice = describePublishFailure(phase, reason)
	}
	r := social.Fail(code, "publish_preflight", advice)
	data := map[string]any{"phase": phase}
	if reason != "" {
		data["reason"] = reason
	}
	r.Data = data
	return r
}

func (d *Driver) fillFields(p *rod.Page, title, body string) bool {
	var target *rod.Page
	var field *rod.Element
	for _, cand := range d.targetFrames(p) {
		el, err := cand.Timeout(2 * time.Second).Element(`input[placeholder*="标题"]`)
		if err == nil && el != nil {
			target, field = cand, el
			break
		}
	}
	if target == nil || field == nil {
		return false
	}
	browser.Delay(p.GetContext(), browser.BeforeClick)
	if browser.Type(p.GetContext(), field, title) != nil {
		return false
	}
	browser.Delay(p.GetContext(), browser.AfterType)
	if body != "" {
		editor, err := target.Timeout(3 * time.Second).Element(`[contenteditable]:not([contenteditable=false])`)
		if err != nil {
			return false
		}
		browser.Delay(p.GetContext(), browser.BeforeClick)
		if browser.TypeContent(p.GetContext(), editor, body) != nil {
			return false
		}
		browser.Delay(p.GetContext(), browser.AfterType)
	}
	return true
}

func (d *Driver) waitFormStage(ctx context.Context, p *rod.Page, run func(string) (formState, error), stage string, timeout time.Duration) social.Result {
	deadline := time.Now().Add(timeout)
	lastReason := ""
	for p.GetContext().Err() == nil && time.Now().Before(deadline) {
		switch browser.CheckRoute(p) {
		case browser.RouteVerification:
			return publishFail("verification", stage, "verification_route", "平台跳转至安全验证页，尚未点击发布。")
		case browser.RouteLogin:
			return publishFail("login_required", stage, "login_route", "登录已失效，尚未点击发布。")
		}
		st, err := run(stage)
		if err != nil {
			return publishFail("page_changed", stage, "eval_failed", "")
		}
		if st.Reason != "" {
			lastReason = st.Reason
		}
		if st.OK {
			return social.Success()
		}
		if stage == "configure" && st.Click != nil {
			browser.Delay(p.GetContext(), browser.BeforeClick)
			if browser.ClickBox(p, *st.Click, nil) != nil {
				return publishFail("page_changed", stage, "click_control_failed", "")
			}
			browser.Delay(p.GetContext(), browser.AfterClick)
			continue
		}
		t := time.NewTimer(d.pollStep())
		select {
		case <-t.C:
		case <-p.GetContext().Done():
			t.Stop()
		}
	}
	if ctx.Err() != nil {
		return publishFail("cancelled", stage, lastReason, "发布准备阶段被取消，尚未点击发布。")
	}
	return publishFail("timeout", stage, lastReason, "")
}

func (d *Driver) publish(ctx context.Context, c social.Command) social.Result {
	before, r := d.list(ctx, c.Account)
	if r.Code != "" {
		if r.Submission == "not_sent" {
			r.Stage = "publish_preflight"
		}
		return r
	}
	p := d.Page.Context(ctx).Timeout(3 * time.Minute)
	defer p.CancelTimeout()
	if !d.openUpload(p) {
		return publishFail("page_changed", "open_upload", "route_or_button_missing", "打开发布上传页超时或路由异常，尚未点击发布。")
	}
	file := d.input(p.Timeout(25 * time.Second))
	if file == nil {
		return publishFail("page_changed", "upload_input", "upload_input_missing", "未找到视频上传控件，尚未点击发布。")
	}
	if file.Context(p.GetContext()).SetFiles([]string{d.asset}) != nil {
		return publishFail("page_changed", "set_files", "set_files_failed", "选择上传视频文件失败，尚未点击发布。")
	}
	script := strings.ReplaceAll(form, "SITE_EDITOR", d.Editor)
	run := func(stage string) (formState, error) {
		var st formState
		v, e := p.Eval(script, d.Origin, d.EditPath, d.Frame, c.Media.Title, c.Media.Content, c.Visibility, d.Button, stage)
		if e != nil {
			return st, e
		}
		if err := v.Value.Unmarshal(&st); err != nil {
			return st, err
		}
		return st, nil
	}
	if r := d.waitFormStage(ctx, p, run, "fill", d.fillWindow()); r.Code != "" {
		return r
	}
	if !d.fillFields(p, c.Media.Title, c.Media.Content) {
		return publishFail("page_changed", "fill_fields", "type_failed", "填写标题或正文失败，尚未点击发布。")
	}
	if r := d.waitFormStage(ctx, p, run, "configure", d.configureWindow()); r.Code != "" {
		return r
	}
	check, err := d.Browser.Context(p.GetContext()).Page(proto.TargetCreateTarget{})
	if err != nil {
		return publishFail("page_changed", "owner_check", "new_tab_failed", "发布前创建账号核验页失败，尚未点击发布。")
	}
	owner := d.readIdentity(p.GetContext(), check)
	check.Close()
	if owner.Account != c.Account {
		if owner.Code == "verification" || owner.Code == "login_required" {
			return publishFail(owner.Code, "owner_check", owner.Code, owner.Advice)
		}
		return publishFail("account_mismatch", "owner_check", "account_mismatch", "发布前核对账号不一致，尚未点击发布。")
	}
	browser.Delay(p.GetContext(), browser.BeforeSubmit)
	started := time.Now()
	st, err := run("submit")
	if err != nil || !st.OK || st.Click == nil {
		reason := st.Reason
		if err != nil && reason == "" {
			reason = "eval_failed"
		}
		return publishFail("page_changed", "submit_preflight", reason, "")
	}
	if browser.ClickBox(p, *st.Click, nil) != nil {
		return social.Uncertain("")
	}
	// Keep the editor intact if verification is requested. Only navigate away
	// after the site itself has reported success or returned to management.
	for time.Since(started) < d.submitWindow() && ctx.Err() == nil {
		time.Sleep(500 * time.Millisecond)
		if browser.CheckRoute(p) == browser.RouteVerification {
			return d.challenge(p)
		}
		v, err := p.Eval(`(originURL,path,frame)=>{
 if(location.origin!==originURL)return ''
 if(location.pathname===path)return 'list'
 const docs=frame
   ? Array.from(document.querySelectorAll('iframe'),f=>f.contentDocument).filter(d=>d&&d.location.origin===originURL)
   : [document]
 const t=docs.map(d=>d.body?.innerText||'').join('\n')
 if(/接收短信验证码|使用原设备扫码|安全验证/.test(t))return 'challenge'
 return /发布成功|发表成功/.test(t)?'done':''
 }`, d.Origin, d.List, d.Frame)
		if err != nil || v.Value.Str() == "" {
			continue
		}
		if v.Value.Str() == "challenge" {
			return d.challenge(p)
		}
		deadline := time.Now().Add(d.receiptWindow())
		for {
			after, res := d.list(ctx, c.Account)
			if res.Code != "" {
				return res
			}
			if ref := match(c, before, after, started, time.Now()); ref != "" {
				return social.Receipt(c, ref, "verified")
			}
			if receiptState(c, before, after) == "terminal" || time.Now().After(deadline) || ctx.Err() != nil {
				break
			}
			t := time.NewTimer(d.receiptStep())
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return social.Uncertain("")
			}
		}
		break
	}
	return social.Uncertain("")
}

func parsePublished(raw string) (time.Time, error) {
	return social.ParsePublishedTime(raw, nil)
}

func normalizeSpace(s string) string {
	s = strings.ReplaceAll(s, "\u200b", "")
	return strings.Join(strings.Fields(s), " ")
}

func receiptState(c social.Command, before, after []post) string {
	seen := map[string]bool{}
	for _, row := range before {
		seen[row.ID] = true
	}
	for _, row := range after {
		if seen[row.ID] || !titleMatches(row.Title, c.Media.Title, c.Media.Content) {
			continue
		}
		if browser.IsPendingStatus(row.Status) || row.Published == "" {
			return "pending"
		}
		if row.Status != "" {
			return "terminal"
		}
	}
	return "missing"
}

func titleMatches(actual, title, content string) bool {
	normActual := normalizeSpace(actual)
	if normActual == "" {
		return false
	}
	if actual == title {
		return true
	}
	normTitle := normalizeSpace(title)
	if normActual == normTitle {
		return true
	}
	body := strings.TrimSpace(content)
	if body == "" {
		return false
	}
	if actual == title+" "+body || actual == title+"\n"+body || actual == body {
		return true
	}
	normBody := normalizeSpace(body)
	return normActual == normTitle+" "+normBody || normActual == normBody
}

func match(c social.Command, before, after []post, start, end time.Time) string {
	seen := map[string]bool{}
	for _, row := range before {
		seen[row.ID] = true
	}
	var ref string
	for _, row := range after {
		if seen[row.ID] || !titleMatches(row.Title, c.Media.Title, c.Media.Content) {
			continue
		}
		if ref != "" || row.Status != "" || row.ID == "" {
			return ""
		}
		if row.Visibility != c.Visibility && (row.Visibility != "" || c.Visibility == "仅自己可见") {
			return ""
		}
		at, e := parsePublished(row.Published)
		if e != nil || at.Before(start.Truncate(time.Minute)) || at.After(end) {
			return ""
		}
		ref = row.ID
	}
	return ref
}
