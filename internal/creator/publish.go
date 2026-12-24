package creator

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// A separate creator-home check is required even on pages without an account
// badge. A conflicting badge on the upload/edit page always vetoes the action.
type publishOwner struct {
	Selector, Pattern, Handle, ShadowHost, ReplacementUpload string
	Smart                                                    string
}

//go:embed publish_guard.js
var publishGuard string

const editorDocuments = `
 const isVisible=e=>e.getClientRects().length&&e.checkVisibility({visibilityProperty:true,opacityProperty:true})
 const frames=()=>Array.from(document.querySelectorAll('iframe'))
 const sameOriginFrames=frames=>frames.map(f=>f.contentDocument).filter(d=>d?.location.origin===originURL)
 const shadowHosts=()=>shadowHost?[...document.querySelectorAll(shadowHost)].filter(isVisible):[]
 const documents=()=>{
   if(!frame)return [document]
   const hosts=shadowHosts()
   if(hosts.length>1||hosts.some(h=>!h.shadowRoot))return []
   return [...sameOriginFrames(frames().filter(isVisible)),...hosts.map(h=>h.shadowRoot)]
 }
`

const publishPage = editorDocuments + `
 const shadowHost=owner.ShadowHost
 // Adopted nodes can report the micro app's hidden iframe as their owner.
 const rootOf=el=>Node.prototype.getRootNode.call(el)
 const windowOf=root=>root.host ? window : root.defaultView
 // Query and fragment changes can select another draft without replacing the form.
 const onPage=(query='')=>location.href===originURL+path||(query!==''&&location.href===originURL+path+query)
 let badgeSeen=false
 const sameOwner=()=>{
   const pattern=new RegExp(owner.Pattern,'g')
   const docs=frame?[document,...sameOriginFrames(frames()),...shadowHosts().map(h=>h.shadowRoot).filter(Boolean)]:[document]
   const ids=docs.flatMap(d=>[...d.querySelectorAll(owner.Selector)].flatMap(el=>
     Array.from((el.innerText||'').matchAll(pattern),m=>m[1])))
   if(!ids.length)return !badgeSeen
   badgeSeen=true
   return ids.every(id=>id===owner.Handle)
 }
`

// Only a missing input is retriable. Returning undefined makes ElementByJS
// stop on a wrong route or ambiguous target. Rebind immediately before SetFiles
// and check again on file events in case the SPA switched routes in between.
const uploadInput = `(originURL,path,frame,owner,expected,name,size)=>{` + publishPage + `
 const candidates=()=>documents().flatMap(d=>[...d.querySelectorAll('input[type=file]')])
     .filter(el=>el.accept.split(',').some(t=>/^(video\/(?:\*|mp4)|\.mp4)$/i.test(t.trim())))
 const locate=()=>{
   if(!onPage()||!sameOwner())return
   const inputs=candidates()
   if(!inputs.length)return null
   const el=inputs[0]
   if(inputs.length===1&&el.isConnected&&!el.matches(':disabled')&&!el.webkitdirectory)return el
 }
 const el=locate()
 if(!el)return el
 if(el.files.length)return
 if(!expected)return el
 if(el!==expected)return false
 const root=rootOf(el)
 const original=()=>{
   const inputs=candidates()
   if(el.isConnected)return inputs.length===1&&inputs[0]===el
   if(!inputs.length)return true
   // Some editors mount an empty replace-video control after accepting the original file.
   return !!owner.ReplacementUpload&&inputs.length===1&&rootOf(inputs[0])===root&&
     inputs[0].matches(owner.ReplacementUpload)&&inputs[0].files.length===0
 }
 return windowOf(root).__creatorPublish?.bind(el,name,size,()=>rootOf(el)===root&&locate()===el,original)===true
}`

func (d Site) input(p *rod.Page, owner publishOwner, asset string) *rod.Element {
	search := p.Timeout(25 * time.Second)
	defer search.CancelTimeout()
	el, err := search.ElementByJS(rod.Eval(uploadInput, d.Origin, d.Upload, d.Frame, owner))
	if err != nil {
		return nil
	}
	info, err := os.Stat(asset)
	if err != nil {
		return nil
	}
	v, err := p.Eval(uploadInput, d.Origin, d.Upload, d.Frame, owner, el.Object, filepath.Base(asset), info.Size())
	if err != nil || !v.Value.Bool() {
		return nil
	}
	return el.Context(p.GetContext())
}

func (d Site) openUpload(p *rod.Page) bool {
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
		v, err := p.Eval(`(originURL, uploadPath, homePath, entryButton, clicked, frame, shadowHost) => {`+editorDocuments+`
			if (location.origin !== originURL) return 'wait'
			if (location.pathname === uploadPath) return 'ready'
			if (clicked || location.pathname !== homePath) return 'wait'
			const docs = frame ? [document, ...documents()] : [document]
			const buttons = docs.flatMap(d=>[...d.querySelectorAll('button,[role=button]')])
			  .filter(e => e.getClientRects().length && e.innerText.trim() === entryButton)
			if (buttons.length !== 1 || buttons[0].disabled) return 'wait'
			buttons[0].click()
			return 'clicked'
		}`, d.Origin, d.Upload, d.Home, d.UploadEntryButton, clicked, d.Frame, d.ShadowHost)
		if err == nil {
			switch v.Value.Str() {
			case "ready":
				return true
			case "clicked":
				clicked = true
				browser.Delay(p.GetContext(), browser.AfterClick)
			}
		}
		time.Sleep(350 * time.Millisecond)
	}
	return false
}

// Configure by node in a single JS turn, never by delayed screen coordinates.
// Return a document-bound function for the final submit. Re-resolve the full
// form both on entry and in the window and target capture handlers.
const form = `(originURL,path,editQuery,frame,owner,title,body,visibility,button,stage)=>{` + publishPage + `
 const visible=(d,s)=>[...d.querySelectorAll(s)].filter(isVisible)
 const siteEditor=SITE_EDITOR
 const accessibleButton=e=>!e.innerText.trim() && e.getAttribute('aria-label')===button && !e.closest('a,form')
 const buttons=doc=>visible(doc,'button,[role=button]').filter(e=>e.innerText.trim()===button ||
   (owner.Smart==='click' && accessibleButton(e)))
 const accessibleTitle=el=>el.type==='text'&&!el.readOnly&&!el.disabled&&
   [el.getAttribute('aria-label'),...[...el.labels||[]].map(l=>l.innerText.trim())].some(v=>/^(作品|视频|短)?标题$/.test(v))
 const buttonIssue=btns=>btns.length!==1?'submit_button_missing':btns[0].matches(':disabled,[aria-disabled=true]')?'submit_button_disabled':''
 const resolve=()=>{
   if(!onPage(editQuery))return 'route_mismatch'
   if(!sameOwner())return 'account_mismatch'
   const docs=documents()
   const fields=docs.flatMap(d=>visible(d,'input[placeholder*="标题"]'))
   if(owner.Smart==='type'){
     if(fields.length)return 'control_replaced'
     fields.push(...docs.flatMap(d=>visible(d,'input').filter(accessibleTitle)))
     if(fields.length!==1||!windowOf(rootOf(fields[0])).__creatorPublish?.same(fields[0]))return 'control_replaced'
   }
   const editors=docs.flatMap(d=>visible(d,'[contenteditable]:not([contenteditable=false])'))
   const norm=s=>String(s||'').replace(/\u200b/g,'').replace(/\r\n?/g,'\n').replace(/[\t \u00a0]+/g,' ').replace(/ *\n */g,'\n').replace(/\n+/g,'\n').trim()
   const unique=fields.length===1&&editors.length===1&&rootOf(fields[0])===rootOf(editors[0])
   const field=fields[0],editor=editors[0],doc=unique?rootOf(field):docs.length===1?docs[0]:null
   const uploaded=doc&&docs.includes(doc)&&windowOf(doc).__creatorPublish?.ready(doc)
   if(stage==='diagnose'){
     const issues=[]
     if(!unique)issues.push('editor_missing')
     if(!uploaded)issues.push('upload_unverified')
     if(doc){
       const checks=siteEditor(doc,stage,visibility,()=>null,()=>{})
       if(Array.isArray(checks))issues.push(...checks)
       else if(typeof checks==='string')issues.push(checks)
       issues.push(buttonIssue(buttons(doc)))
     }
     return {issues:[...new Set(issues.filter(Boolean))]}
   }
   if(!unique) {
     if(stage==='fill'&&!fields.length&&editors.length===1&&uploaded){
       const alt=visible(doc,'input').filter(accessibleTitle)
       if(alt.length===1&&windowOf(doc).__creatorPublish.pin(alt[0]))return 'accessible_title'
     }
     return 'editor_missing'
   }
   if(!uploaded)return 'upload_unverified'
   if(stage==='fill'||stage==='title'){
     if(field.value||norm(editor.innerText))return 'fields_not_empty'
     return field
   }
   if(field.value!==title)return 'title_mismatch'
   if(stage==='body')return norm(editor.innerText)?'fields_not_empty':editor
   if(norm(editor.innerText)!==norm(body))return 'content_mismatch'
   const controls=[field,editor]
   const res=siteEditor(doc,stage,visibility,el=>el,(...nodes)=>controls.push(...nodes))
   if(typeof res==='string')return res
   if(stage==='configure'&&res?.nodeType===1)return {target:res,controls}
   if(res!==true)return 'configure_control_unavailable'
   const btns=buttons(doc),issue=buttonIssue(btns)
   if(issue){
     if(stage==='configure'&&!btns.length&&owner.Smart===''){
       const alt=visible(doc,'button,[role=button]').filter(accessibleButton)
       if(alt.length===1&&!buttonIssue(alt)&&windowOf(doc).__creatorPublish.pin(alt[0]))return 'accessible_submit'
     }
     return issue
   }
   if(owner.Smart==='click'&&(!accessibleButton(btns[0])||!windowOf(doc).__creatorPublish.same(btns[0])))return 'control_replaced'
   return {target:btns[0],controls,ready:true}
 }
 const initial=resolve()
 if(stage==='diagnose')return typeof initial==='string'?{issues:[initial]}:initial
 if(stage==='title'||stage==='body')return typeof initial==='string'?undefined:initial
 if(typeof initial==='string')return stage==='submit'?initial:{ok:false,reason:initial}
 if(stage==='fill'||(stage==='configure'&&initial.ready))return {ok:true}
 const {target,controls}=initial
 const win=windowOf(rootOf(target))
 const ownerDoc=target.ownerDocument, targetURL=ownerDoc.location.href
 const changed=()=>{
   if(target.ownerDocument!==ownerDoc||ownerDoc.location.href!==targetURL)return 'route_mismatch'
   const now=resolve()
   if(typeof now==='string')return now
   if(now.target!==target)return 'submit_button_replaced'
   if(now.ready!==initial.ready||now.controls.length!==controls.length||
     controls.some((node,i)=>node!==now.controls[i]||!node.isConnected))return 'control_replaced'
   return ''
 }
 if(stage==='configure'){
   if(target.closest('button,[role=button],a')||target.querySelector('button,[role=button],a')||changed())
     return {ok:false,reason:'configure_control_unavailable'}
   win.HTMLElement.prototype.click.call(target)
   return {ok:false,reason:'configure_control'}
 }
 if(stage!=='submit')return 'invalid_stage'
 return checkOnly=>{
   let reason=changed()
   if(checkOnly||reason)return reason
   const ok=win.__creatorPublish.commit(target,()=>!(reason=changed()))
   return ok?'clicked':reason||'click_intercepted'
 }
}`

type formState struct {
	Issues []string `json:"issues,omitempty"`
	OK     bool     `json:"ok"`
	Reason string   `json:"reason,omitempty"`
}

var publishReasonText = map[string]string{
	"accessible_title":              "标题框改用无障碍名称",
	"accessible_submit":             "提交按钮改用无障碍名称",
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
	"submit_button_replaced":        "发布按钮已被替换",
	"control_replaced":              "表单控件已被替换",
	"click_intercepted":             "发布点击未到达目标控件",
	"submit_button_disabled":        "发布按钮处于禁用状态",
	"eval_failed":                   "读取发布表单状态失败",
	"account_mismatch":              "编辑页显示的账号与当前账号不一致",
	"upload_unverified":             "上传控件或已选视频发生变化",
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

func fillFields(p *rod.Page, field func(string) (*rod.Element, error), title, body string) bool {
	browser.Delay(p.GetContext(), browser.BeforeClick)
	input, err := field("title")
	if err != nil || browser.Type(p.GetContext(), input, title) != nil {
		return false
	}
	browser.Delay(p.GetContext(), browser.AfterType)
	if body != "" {
		browser.Delay(p.GetContext(), browser.BeforeClick)
		editor, err := field("body")
		if err != nil || browser.TypeContent(p.GetContext(), editor, body) != nil {
			return false
		}
		browser.Delay(p.GetContext(), browser.AfterType)
	}
	return true
}

func (d Site) waitFormStage(ctx context.Context, p *rod.Page, run func(string) (formState, error), stage string, timeout time.Duration) social.Result {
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
		if st.Reason == "control_replaced" || st.Reason == "accessible_title" || st.Reason == "accessible_submit" {
			return publishFail("page_changed", stage, st.Reason, "")
		}
		if st.Reason == "account_mismatch" {
			return publishFail("account_mismatch", stage, st.Reason, "")
		}
		if stage == "configure" && st.Reason == "configure_control" {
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

func (d Site) publish(ctx context.Context, v social.View, in publication.Post, submit social.Submit) social.Result {
	before, r := d.list(ctx, v)
	if r.Code != "" {
		if r.Submission == "not_sent" {
			r.Stage = "publish_preflight"
			if r.Code == "page_changed" {
				return publishFail(r.Code, "list", "baseline_unavailable", "未能读取发布前的作品列表，尚未上传。")
			}
		}
		return r
	}
	p := v.Page.Context(ctx).Timeout(3 * time.Minute)
	defer p.CancelTimeout()
	origin, _ := json.Marshal(d.Origin)
	button, _ := json.Marshal(d.Button)
	remove, err := p.EvalOnNewDocument("(" + publishGuard + ")(" + string(origin) + "," + string(button) + ")")
	if err != nil {
		return publishFail("page_changed", "open_upload", "eval_failed", "")
	}
	defer remove()
	if !d.openUpload(p) {
		return publishFail("page_changed", "open_upload", "route_or_button_missing", "打开发布上传页超时或路由异常，尚未点击发布。")
	}
	handle, _ := v.Identity.Data["handle"].(string)
	if handle == "" || v.Identity.Account != v.Account {
		return publishFail("account_mismatch", "upload_input", "account_mismatch", "")
	}
	badge := publishOwner{d.ProfileSelector, d.HandlePattern, handle, d.ShadowHost, d.ReplacementUpload, ""}
	file := d.input(p, badge, in.Video)
	if file == nil {
		return publishFail("page_changed", "upload_input", "upload_input_missing", "未找到视频上传控件，尚未点击发布。")
	}
	if file.SetFiles([]string{in.Video}) != nil {
		return publishFail("page_changed", "set_files", "set_files_failed", "选择上传视频文件失败，尚未点击发布。")
	}
	return d.finishEditor(ctx, v, in, submit, before, badge)
}

// Continue in the guarded document without opening another editor or
// uploading again. Re-resolve the fields, policy and account before submit.
func (d Site) finishEditor(ctx context.Context, v social.View, in publication.Post, submit social.Submit, before []post, badge publishOwner) social.Result {
	v.Page = v.Page.Context(ctx)
	p := v.Page.Timeout(3 * time.Minute)
	defer p.CancelTimeout()
	handle := badge.Handle
	script := strings.ReplaceAll(form, "SITE_EDITOR", d.Editor)
	eval := func(stage string) *rod.EvalOptions {
		return rod.Eval(script, d.Origin, d.EditPath, d.EditQuery, d.Frame, badge, in.Title, in.Content, in.Visibility, d.Button, stage)
	}
	field := func(stage string) (*rod.Element, error) { return p.ElementByJS(eval(stage)) }
	run := func(stage string) (formState, error) {
		var st formState
		v, e := p.Evaluate(eval(stage))
		if e != nil {
			return st, e
		}
		if err := v.Value.Unmarshal(&st); err != nil {
			return st, err
		}
		return st, nil
	}
	// One read-only pass over the same document on failure. Never return
	// free-form page data or perform another upload for diagnostics.
	diagnose := func(r social.Result) social.Result {
		if r.Data == nil || ctx.Err() != nil || (r.Code != "timeout" && r.Code != "page_changed") {
			return r
		}
		st, err := run("diagnose")
		if err == nil {
			var issues []string
			for _, reason := range st.Issues {
				if publishReasonText[reason] != "" {
					issues = append(issues, reason)
				}
			}
			if len(issues) > 0 {
				r.Data["issues"] = issues
			}
		}
		return r
	}
	alternate := func(r social.Result, op, route string) social.Result {
		if badge.Smart != "" || submit == nil {
			return r
		}
		badge.Smart = op
		return social.Offer(r, op, route, func(next context.Context, grant social.Submit) social.Result {
			return d.finishEditor(next, v, in, grant, before, badge)
		})
	}
	if badge.Smart != "click" {
		if r := d.waitFormStage(ctx, p, run, "fill", d.fillWindow()); r.Code != "" {
			if r.Data["reason"] == "accessible_title" {
				return alternate(r, "type", "upload.title")
			}
			return diagnose(r)
		}
		if !fillFields(p, field, in.Title, in.Content) {
			return diagnose(publishFail("page_changed", "fill_fields", "type_failed", "填写标题或正文失败，尚未点击发布。"))
		}
	}
	if badge.Smart == "type" {
		social.Step(ctx, "accessible_title")
	}
	if r := d.waitFormStage(ctx, p, run, "configure", d.configureWindow()); r.Code != "" {
		if r.Data["reason"] == "accessible_submit" {
			return alternate(r, "click", "upload.fill.button")
		}
		return diagnose(r)
	}
	if badge.Smart == "click" {
		social.Step(ctx, "accessible_button")
	}
	if badge.Smart != "" {
		social.Step(ctx, "configure")
	}
	// Read only the selected snapshot's metadata. Without it, require a platform ID.
	seconds := 0
	if d.PrivateCardReceipt && in.Visibility == "仅自己可见" {
		if duration, err := p.Eval(`()=>window.__creatorPublish.duration()`); err == nil {
			seconds = duration.Value.Int()
		}
	}
	// Bind before the independent owner check. A navigation while that check
	// is running invalidates the function instead of targeting a new document.
	commit, err := p.Evaluate(eval("submit").ByObject())
	if err != nil || commit.Type != proto.RuntimeRemoteObjectTypeFunction {
		reason := "eval_failed"
		if err == nil && commit.Type == proto.RuntimeRemoteObjectTypeString {
			reason = commit.Value.Str()
		}
		return publishFail("page_changed", "submit_preflight", reason, "")
	}
	defer p.Release(commit)
	check, err := p.Browser().Context(p.GetContext()).Page(proto.TargetCreateTarget{})
	if err != nil {
		return publishFail("page_changed", "owner_check", "new_tab_failed", "发布前创建账号核验页失败，尚未点击发布。")
	}
	browser.Delay(p.GetContext(), browser.BeforeSubmit)
	owner := d.Identify(p.GetContext(), check)
	atHome, routeErr := check.Context(p.GetContext()).Eval(`(origin,path)=>location.origin===origin&&location.pathname===path`, d.Origin, d.Home)
	check.Close()
	if owner.Account != v.Account || owner.Data["handle"] != handle || routeErr != nil || !atHome.Value.Bool() {
		if owner.Code == "verification" || owner.Code == "login_required" {
			return publishFail(owner.Code, "owner_check", owner.Code, owner.Advice)
		}
		return publishFail("account_mismatch", "owner_check", "account_mismatch", "发布前核对账号不一致，尚未点击发布。")
	}
	// Recheck the bound document after the separate owner tab, before journaling a click.
	checkForm, err := p.Evaluate(rod.Eval(`function(){return this(true)}`).This(commit))
	if err != nil {
		return publishFail("page_changed", "submit_preflight", "eval_failed", "")
	}
	if reason := checkForm.Value.Str(); reason != "" {
		if publishReasonText[reason] == "" {
			reason = "eval_failed"
		}
		return publishFail("page_changed", "submit_preflight", reason, "")
	}
	if submit == nil {
		r := social.DataResult(v.Account, map[string]any{"ready": true})
		r.Stage = "publish_preflight"
		return r
	}
	started := time.Now()
	attempted := false
	failure := "click_eval_failed"
	if err := submit(func() error {
		attempted = true
		clicked, err := p.Evaluate(rod.Eval(`function(){return this()}`).This(commit).ByUser())
		if err != nil {
			return err
		}
		if reason := clicked.Value.Str(); reason != "clicked" {
			if publishReasonText[reason] != "" {
				failure = reason
			}
			return errors.New("publication guard blocked the click")
		}
		return nil
	}); err != nil {
		if !attempted {
			return publishFail("cancelled", "submit_preflight", "submit_blocked", "提交未获授权或已取消，尚未点击发布。")
		}
		r := social.Uncertain("")
		r.Stage = failure
		return r
	}
	// A title alone never identifies a publication. Prefer the editor's ID.
	pending := social.Uncertain("")
	pending.Stage = "editor_unconfirmed"
	for time.Since(started) < d.submitWindow() && ctx.Err() == nil {
		time.Sleep(500 * time.Millisecond)
		if browser.CheckRoute(p) == browser.RouteVerification {
			return d.challenge(p)
		}
		state, err := p.Eval(`(originURL,path,frame,shadowHost)=>{`+editorDocuments+`
 if(location.origin!==originURL)return 'stop'
 if(location.pathname===path)return 'redirect'
 const docs=documents()
 const text=docs.map(d=>(d.body||d.querySelector('body'))?.innerText||'').join('\n')
 if(/接收短信验证码|使用原设备扫码|安全验证/.test(text))return 'challenge'
 if(!/发布成功|发表成功/.test(text))return ''
 const nodes=docs.flatMap(d=>[...d.querySelectorAll(frame?'[data-object-id],[data-feed-id]':'[data-aweme-id]')])
 .filter(e=>e.getClientRects().length&&e.checkVisibility({visibilityProperty:true,opacityProperty:true})
 &&!e.closest('[contenteditable],[aria-hidden=true],[inert]')&&/^(发布成功|发表成功)[!！。]?$/.test(e.innerText.trim()))
 if(!nodes.length && docs.flatMap(d=>[...d.querySelectorAll('[role=alert],[role=status],div,span')]).some(e=>
   !e.children.length && !e.closest('[contenteditable],[aria-hidden=true],[inert]') &&
   e.getClientRects().length && e.checkVisibility({visibilityProperty:true,opacityProperty:true}) &&
   (frame?/^(发布成功|发表成功)[!！。]?$/:/^发布成功[!！。]?$/).test(e.innerText.trim())))return 'success'
 if(nodes.length!==1)return 'stop'
 const ids=[...new Set(frame?[nodes[0].dataset.objectId,nodes[0].dataset.feedId].filter(Boolean):[nodes[0].dataset.awemeId])]
 return ids.length===1&&/^[A-Za-z0-9_-]{1,128}$/.test(ids[0])?'id:'+ids[0]:'stop'
 }`, d.Origin, d.List, d.Frame, d.ShadowHost)
		if err != nil || state.Value.Str() == "" {
			continue
		}
		if state.Value.Str() == "challenge" {
			return d.challenge(p)
		}
		expected, hasID := strings.CutPrefix(state.Value.Str(), "id:")
		if hasID {
			for _, row := range before {
				if row.ID == expected {
					return pending
				}
			}
			social.Observe(ctx, videoReceipt(expected, in))
		} else if state.Value.Str() != "redirect" && state.Value.Str() != "success" {
			return pending
		} else if d.WatchReceipt != nil {
			return d.confirmManaged(ctx, v, in, started, before)
		} else if seconds <= 0 {
			return pending
		}
		pending.Stage = "management_unconfirmed"
		deadline := time.Now().Add(d.receiptWindow())
		for {
			after, res := d.list(ctx, v)
			if res.Code != "" {
				if res.Code == "verification" {
					return d.challenge(p)
				}
				return pending
			}
			if hasID {
				if ref := match(in, before, after, started, time.Now()); ref == expected {
					return social.Verified(v.Account, ref)
				}
			} else if ref := matchPrivateCard(in, before, after, seconds, started, time.Now()); ref != "" {
				return social.Verified(v.Account, ref)
			}
			state := receiptState(in, before, after)
			if state == "pending" {
				pending.Stage = "processing"
			}
			if state == "terminal" || time.Now().After(deadline) || ctx.Err() != nil {
				break
			}
			t := time.NewTimer(d.receiptStep())
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return pending
			}
		}
		return pending
	}
	// A short success notification can disappear between polls. Only use
	// independent media evidence after a confirmed click on the original site.
	if d.WatchReceipt != nil && ctx.Err() == nil && browser.CheckRoute(p) == browser.RouteOK {
		if at, err := p.Eval(`(origin,path)=>location.origin===origin&&location.pathname===path`, d.Origin, d.EditPath); err == nil && at.Value.Bool() {
			return d.confirmManaged(ctx, v, in, started, before)
		}
	}
	return pending
}

func (d Site) confirmManaged(ctx context.Context, v social.View, in publication.Post, started time.Time, before []post) social.Result {
	// This checkpoint binds the delivered click and exact local file. A
	// verified receipt still requires independent evidence from the list.
	social.Observe(ctx, managedEvidence(in))
	pending := social.Uncertain("")
	pending.Stage = "management_unconfirmed"
	deadline := time.Now().Add(d.receiptWindow())
	const maxReads = 3
	for attempt := 0; attempt < maxReads; attempt++ {
		ref, res := d.managedReceipt(ctx, v, in, started, before, "")
		if res.Code == "verification" {
			return d.challenge(v.Page)
		}
		if res.Code != "" {
			return pending
		}
		if ref != "" {
			return social.Verified(v.Account, ref)
		}
		delay := d.receiptStep() << attempt
		if attempt+1 == maxReads || time.Until(deadline) <= delay || browser.Sleep(ctx, delay) != nil {
			break
		}
	}
	return pending
}

func parsePublished(raw string) (time.Time, error) {
	return ParsePublishedTime(raw, nil)
}

func normalizeSpace(s string) string {
	s = strings.ReplaceAll(s, "\u200b", "")
	return strings.Join(strings.Fields(s), " ")
}

func receiptState(in publication.Post, before, after []post) string {
	seen := map[string]bool{}
	for _, row := range before {
		seen[row.ID] = true
	}
	for _, row := range after {
		if seen[row.ID] || !titleMatches(row.Title, in.Title, in.Content) {
			continue
		}
		if pendingStatus(row.Status) || row.Published == "" {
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

// Only after a confirmed click and editor success or redirect. The card reference
// is local evidence, never a platform ID and never usable for historical lookup.
func matchPrivateCard(in publication.Post, before, after []post, seconds int, start, end time.Time) string {
	if seconds <= 0 || in.Visibility != "仅自己可见" || in.VideoDigest == "" {
		return ""
	}
	ref := newMatch(in, before, after, start, end, seconds)
	if ref == "" {
		return ""
	}
	return "card_" + social.Digest(videoReceipt(ref, in))[:24]
}

func match(in publication.Post, before, after []post, start, end time.Time) string {
	return newMatch(in, before, after, start, end, 0)
}

func newMatch(in publication.Post, before, after []post, start, end time.Time, privateSeconds int) string {
	seen := map[string]bool{}
	for _, row := range before {
		// A prior processing row with no platform ID may gain one on completion.
		if (strings.HasPrefix(row.ID, "pending_") || privateSeconds > 0 && (row.Status != "" || row.Published == "")) && titleMatches(row.Title, in.Title, in.Content) {
			return ""
		}
		seen[row.ID] = true
	}
	var ref string
	for _, row := range after {
		if seen[row.ID] || !titleMatches(row.Title, in.Title, in.Content) {
			continue
		}
		if ref != "" || row.Status != "" || row.ID == "" {
			return ""
		}
		if privateSeconds > 0 {
			if !strings.HasPrefix(row.ID, "local_") || row.PrivateSeconds != privateSeconds {
				return ""
			}
		} else if strings.HasPrefix(row.ID, "local_") || strings.HasPrefix(row.ID, "pending_") {
			return ""
		}
		if row.Visibility != in.Visibility || normalizeSpace(row.Title) != normalizeSpace(in.Title+" "+in.Content) {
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
