package creator_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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
		{"navigate", "window.onstorage=()=>location.replace('/replacement')", "", "", 0},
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
					if tc.name == "wrong_owner" && files.Load() > 0 {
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
					file.onchange=()=>{fetch('/file'); history.replaceState({},'',%q)}
					priv.onchange=()=>{
					  pubScope.dataset.checked=false;pubScope.firstChild.checked=false
					  priv.dataset.checked=true
					}
					document.addEventListener('click',e=>{if(e.target===pub){fetch('/capture');%s}},true)
					pub.onclick=()=>fetch('/clicked').then(()=>{document.body.innerText='发布成功'})
					%s
					</script>`, site.EditPath, tc.onCapture, tc.setup)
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
			d, s := localService(t, root, site)
			defer s.Close()
			d.SetTestTiming(3*time.Second, 1200*time.Millisecond, time.Second, time.Second, 100*time.Millisecond, 70*time.Millisecond)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: "douyin"}, Op: social.Inspect})
			if ins.Account == "" {
				t.Fatal(ins)
			}
			cmd := social.Command{
				Scope: social.Scope{Platform: "douyin", Account: ins.Account, Key: "attempt", Confirm: true},
				Op:    "publish_with_video", Options: social.Options{Visibility: "仅自己可见"},
				Media: social.Video{Platform: "douyin", Account: ins.Account, Title: "标题", Content: "正文", Video: prepareTestMedia(t, root, "local.mp4")},
			}
			r := s.Invoke(ctx, cmd)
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
			wantCaptures := int32(1)
			if tc.name == "navigate" {
				wantCaptures = 0
			}
			if r.Submission != "unknown" || r.ID == "" || captures.Load() != wantCaptures {
				t.Fatalf("expected one captured attempt with frozen outcome, got %+v, captures=%d", r, captures.Load())
			}
			cmd.Key = "changed-key"
			if again := s.Invoke(ctx, cmd); again.ID != r.ID || !again.Reused || again.Submission != "unknown" || captures.Load() != wantCaptures || clicks.Load() != tc.clicks {
				t.Fatalf("attempt was not frozen: %+v", again)
			}
		})
	}
}
