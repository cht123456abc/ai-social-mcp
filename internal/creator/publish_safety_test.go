package creator_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestDouyinPublishGuards(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, setup, onCapture string
		phase                  string // empty after the irreversible boundary
		clicks                 int32
	}{
		{"redirect", "history.replaceState({},'', '/other')", "", "upload_input", 0},
		{"redirect_query", "history.replaceState({},'', '?to=other')", "", "upload_input", 0},
		{"edit_query", "file.addEventListener('change',()=>history.replaceState({},'', '?draftId=other'))", "", "fill", 0},
		{"duplicate_file", "file.after(file.cloneNode())", "", "upload_input", 0},
		{"wrong_badge", "badge.innerText='抖音号：other'", "", "upload_input", 0},
		{"wrong_owner", "", "", "owner_check", 0},
		{"config_overlay", `
		    priv.style.cssText='position:fixed;top:200px;left:200px'
		    pub.style.cssText=priv.style.cssText+';z-index:1;width:300px;height:60px'
		    priv.onchange=()=>{pub.click();setTimeout(()=>pub.click(),10)}`, "", "configure", 0},
		{"duplicate_scope", "priv.after(priv.cloneNode(true))", "", "configure", 0},
		{"replace_file", "", "file.replaceWith(file.cloneNode())", "", 0},
		{"replace_body", "", "bodyField.replaceWith(bodyField.cloneNode(true))", "", 0},
		{"replace_title", "", "heading.replaceWith(heading.cloneNode())", "", 0},
		{"duplicate_body", "", "bodyField.after(bodyField.cloneNode(true))", "", 0},
		{"change_body", "", "bodyField.innerText='已改写'", "", 0},
		{"change_scope", "", "priv.firstChild.checked=false;priv.dataset.checked=false;pubScope.firstChild.checked=true;pubScope.dataset.checked=true", "", 0},
		{"replace_button", "", "pub.replaceWith(pub.cloneNode(true))", "", 0},
		{"replace_scope", "", "priv.replaceWith(priv.cloneNode(true))", "", 0},
		{"change_owner", "", "badge.innerText='抖音号：other'", "", 0},
		{"change_path", "", "history.replaceState({},'', '/other')", "", 0},
		{"change_query", "", "history.replaceState({},'', '?draftId=other')", "", 0},
		{"change_fragment", "", "history.replaceState({},'', '#other')", "", 0},
		{"remove_owner", "", "badge.remove()", "", 0},
		{"navigate", "window.onstorage=()=>location.replace('/replacement')", "", "submit_preflight", 0},
		{"smart_title", "heading.placeholder='';heading.ariaLabel='作品标题';pub.onclick=()=>fetch('/clicked').then(()=>location.href='/creator-micro/content/manage')", "", "", 1},
		{"smart_button", "pub.innerText='';pub.ariaLabel='发布';pub.onclick=()=>fetch('/clicked').then(()=>location.href='/creator-micro/content/manage')", "", "", 1},
		{"smart_replaced", "heading.placeholder='';heading.ariaLabel='标题'", "", "", 0},
		{"smart_owner", "heading.placeholder='';heading.ariaLabel='标题'", "", "", 0},
		{"smart_unknown", "heading.placeholder='';heading.ariaLabel='标题'", "", "", 1},
		{"private_card", "pub.onclick=()=>fetch('/clicked').then(()=>location.href='/creator-micro/content/manage')", "", "", 1},
		{"duration_conflict", "pub.onclick=()=>fetch('/clicked').then(()=>location.href='/creator-micro/content/manage')", "", "", 1},
		{"wrong_receipt_owner", "", "", "", 1},
		{"conflicting_receipt", "", "", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			site := douyin.Site()
			var files, clicks, captures atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				switch r.URL.Path {
				case site.Home:
					handle := "owner"
					if (tc.name == "wrong_owner" || tc.name == "smart_owner") && files.Load() > 0 {
						handle = "other"
					}
					if tc.name == "navigate" && files.Load() > 0 {
						fmt.Fprint(w, `<header></header><script>
						localStorage.switched="true"
						setTimeout(()=>document.querySelector('header').innerText='抖音号：owner',300)
						</script>`)
						return
					}
					fmt.Fprintf(w, `<header>抖音号：%s</header>`, handle)
				case "/replacement":
					fmt.Fprint(w, `<button style="position:fixed;inset:0" onclick="fetch('/clicked')">发布</button>`)
				case site.List:
					if clicks.Load() == 0 {
						fmt.Fprint(w, `<div>暂无作品</div>`)
						return
					}
					if strings.HasPrefix(tc.name, "smart_") || tc.name == "private_card" || tc.name == "duration_conflict" {
						duration := "00:08"
						if tc.name == "duration_conflict" {
							duration = "00:09"
						}
						fmt.Fprintf(w, `<article class="creator-work-card-test">
						<button class="creator-work-card__cover-test" data-private="true"><span>%s</span><span role="img" aria-label="私密作品">锁</span></button>
						<button class="creator-work-card__title-test">标题 正文</button>
						<span>%s</span><span>私密</span></article>`, duration, time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04"))
						return
					}
					if tc.name == "wrong_receipt_owner" {
						fmt.Fprint(w, `<header>抖音号：other</header>`)
					}
					fmt.Fprintf(w, `<article data-aweme-id="foo"><span class="creator-work-card__title-test">标题</span>
					     <span>%s</span><span>私密</span></article>`,
						time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04"))
					if tc.name == "conflicting_receipt" {
						fmt.Fprint(w, `<script>document.querySelector('article').insertAdjacentHTML('beforeend','<span>公开</span>')</script>`)
					}
				case site.Upload:
					fmt.Fprintf(w, `<header id="badge">抖音号：owner</header>
					<input id="file" type="file" accept=".mp4">
					<input id="heading" placeholder="标题">
					<div id="bodyField" contenteditable="true"></div>
					<label id="pubScope" data-checked="true"><input type="checkbox" checked>公开</label>
					<label data-checked="false"><input type="checkbox">好友可见</label>
					<label id="priv" data-checked="false"><input type="checkbox">仅自己可见</label>
					<label data-checked="true"><input type="checkbox" checked>立即发布</label>
					<label data-checked="false"><input type="checkbox">定时发布</label>
					<button id="pub">发布</button>
					<script>
					// The synthetic file has no codec. Supply only its metadata to the browser.
					const create=document.createElement.bind(document)
					document.createElement=(tag,...rest)=>tag==='video'?{duration:8,set src(v){queueMicrotask(()=>this.onloadedmetadata())}}:create(tag,...rest)
					file.onchange=()=>{fetch('/file'); history.replaceState({},'', '/creator-micro/content/post/video?enter_from=publish_page')}
					priv.onchange=()=>{
					  pubScope.dataset.checked=false;pubScope.firstChild.checked=false
					  priv.dataset.checked=true
					}
					document.addEventListener('click',e=>{if(e.target===pub){fetch('/capture');%s}},true)
					pub.onclick=()=>fetch('/clicked').then(()=>{document.body.innerText='发布成功'})
					%s
					</script>`, tc.onCapture, tc.setup)
				case "/file":
					files.Add(1)
				case "/capture":
					captures.Add(1)
				case "/clicked":
					clicks.Add(1)
				}
			}))
			defer srv.Close()
			site.Origin = srv.URL
			site.SetTestTiming(3*time.Second, 1200*time.Millisecond, time.Second, time.Second, 100*time.Millisecond, 70*time.Millisecond)
			session, s := localService(t, root, site)
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			ins := s.InspectAccount(ctx, "douyin")
			if ins.Account == "" {
				t.Fatal(ins)
			}
			cmd := social.RunArgs{
				Scope: social.Scope{Action: "post.publish", Platform: "douyin", Account: ins.Account, Confirm: true},
				Args:  map[string]any{"title": "标题", "content": "正文", "video": prepareTestMedia(t, root, "local.mp4"), "visibility": "仅自己可见"},
			}
			r := s.Run(ctx, cmd)
			if strings.HasPrefix(tc.name, "smart_") {
				if r.Next != "act" || r.ID != "" || r.Submission != "not_sent" || clicks.Load() != 0 {
					t.Fatal(r)
				}
				ref, _ := r.Data["ref"].(string)
				op := "type"
				if tc.name == "smart_button" {
					op = "click"
				}
				act := social.BrowserArgs{Platform: "douyin", Action: "act", Ref: ref, Op: op}
				bad := act
				bad.Text = "different"
				if s.RunBrowser(ctx, bad).Code != "invalid_input" {
					t.Fatal("changed intent")
				}
				bad = act
				bad.Platform = "douyin:other"
				if s.RunBrowser(ctx, bad).Code != "invalid_input" {
					t.Fatal("other profile")
				}
				if tc.name == "smart_replaced" {
					session.Page.MustEval(`()=>heading.replaceWith(heading.cloneNode())`)
				}
				r = s.RunBrowser(ctx, act)
				if tc.clicks == 0 {
					if r.Code == "" || r.Submission != "not_sent" || r.Next == "act" || clicks.Load() != 0 || s.RunBrowser(ctx, act).Code != "invalid_input" {
						t.Fatal(r)
					}
					return
				}
				if s.RunBrowser(ctx, act).Code != "invalid_input" || files.Load() != 1 || clicks.Load() != 1 {
					t.Fatal("replay or repeated upload", r, files.Load(), clicks.Load())
				}
				if tc.name == "smart_unknown" {
					if r.Next != "verify_first" || r.Submission != "unknown" || r.Data["repair_path"] != nil {
						t.Fatal(r)
					}
					return
				}
				if r.Next != "deliver_then_repair" || r.Submission != "verified" || s.TaskStatus(r.ID).Data["repair_path"] == nil {
					t.Fatal(r)
				}
				return
			}
			if clicks.Load() != tc.clicks {
				t.Fatalf("unexpected submit count %d, result %+v", clicks.Load(), r)
			}
			if tc.phase != "" {
				if r.Submission != "not_sent" || r.Stage != "publish_preflight" || r.Data["phase"] != tc.phase || r.ID != "" || captures.Load() != 0 {
					t.Fatalf("expected preflight stop in %s, got %+v", tc.phase, r)
				}
				if tc.phase == "upload_input" && files.Load() != 0 {
					t.Fatal("selected a file on an unverified target")
				}
				return
			}
			if tc.name == "private_card" {
				if r.Submission != "verified" || !strings.HasPrefix(r.Receipt, "card_") || s.TaskStatus(r.ID).Receipt != r.Receipt {
					t.Fatalf("missing private card receipt: %+v", r)
				}
				return
			}
			if tc.name == "change_scope" && (r.Stage != "visibility_not_ready" || s.TaskStatus(r.ID).Stage != r.Stage) {
				t.Fatalf("lost guard failure: %+v", r)
			}
			if tc.name == "replace_button" && r.Stage != "submit_button_replaced" {
				t.Fatalf("lost target failure: %+v", r)
			}
			if r.Submission != "unknown" || r.ID == "" || captures.Load() != 1 {
				t.Fatalf("expected captured click with unknown outcome, got %+v, captures=%d", r, captures.Load())
			}
		})
	}
}
