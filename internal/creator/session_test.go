package creator_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

var sites = map[string]creator.Site{"douyin": douyin.Site(), "wechat_channels": wechat_channels.Site()}

var platforms = map[string]social.Platform{
	"douyin": douyin.Platform(), "wechat_channels": wechat_channels.Platform(),
}

func localService(t *testing.T, root string, site creator.Site) (*browser.Session, *social.Service) {
	t.Helper()
	target, err := url.Parse(site.Origin)
	if err != nil || target.Scheme != "http" || target.Hostname() != "127.0.0.1" {
		t.Fatal("expected loopback fixture")
	}
	site.Origin = sites[site.Platform].Origin
	origin, err := url.Parse(site.Origin)
	if err != nil {
		t.Fatal(err)
	}
	p := site.Registration("offline video fixture")
	d := browser.NewProfile(p.Name, root, os.Getenv("AI_SOCIAL_CHROME"))
	d.AllowWrites, d.SourceName = true, p.Name+"-rod"
	var routed *rod.Browser
	p.Identify = func(ctx context.Context, page *rod.Page) social.Result {
		// Fulfill every browser tab, including the independent owner check and list iframes.
		b := page.Browser()
		if routed != d.Browser {
			router := b.Context(t.Context()).HijackRequests()
			client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			if err := router.Add("*", "", func(h *rod.Hijack) {
				u := h.Request.URL()
				if u.Scheme != origin.Scheme || u.Host != origin.Host {
					h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
					return
				}
				req := h.Request.Req()
				req.URL.Scheme, req.URL.Host, req.Host = target.Scheme, target.Host, target.Host
				if err := h.LoadResponse(client, true); err != nil {
					h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
					return
				}
				h.Response.SetHeader("Cache-Control", "no-store")
			}); err != nil {
				t.Fatal(err)
			}
			go router.Run()
			routed = d.Browser
		}
		return site.Identify(ctx, page)
	}
	s, err := social.New(filepath.Join(root, "db"), map[string]social.Session{p.Name: d})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Install([]social.Platform{p}); err != nil {
		s.Close()
		t.Fatal(err)
	}
	return d, s
}

func TestLocalWorkflow(t *testing.T) {
	t.Parallel()
	for platform, site := range sites {
		t.Run(platform, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			site.EditPath = site.Upload
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				switch r.URL.Path {
				case site.Home:
					if platform == "wechat_channels" {
						fmt.Fprint(w, "<div class='finder-card finder-info'><h2 class='finder-nickname'>测试视频号</h2>视频号ID:<br>test_123</div>")
					} else {
						fmt.Fprint(w, `<div class="name-test">测试抖音</div><div class="unique_id-test">抖音号：test_123</div>`)
					}
				case site.List, "/items":
					row := `<article class="creator-work-card-test" data-aweme-id="123"><button class="creator-work-card__title-test">样片 模拟</button><span>__PUB_TIME__</span><span>私密</span></article>`
					if site.Frame {
						row = `<div class="post-feed-item" data-object-id="123"><div class="post-title">样片 模拟</div><span class="post-visibility">公开</span><span class="time-label">__PUB_TIME__</span></div>`
					}
					if site.Frame && r.URL.Path == site.List {
						fmt.Fprint(w, `<iframe src="/items"></iframe>`)
						return
					}
					renderPosts(w, row)
				case site.Upload:
					if platform == "wechat_channels" {
						fmt.Fprint(w, `<iframe src="/frame"></iframe>`)
						return
					}
					fallthrough
				case "/frame":
					fmt.Fprint(w, `<input type=file accept="video/*"><input placeholder="标题"><div contenteditable></div>`)
					if site.Frame {
						fmt.Fprint(w, `封面预览<label><input type=radio checked>不定时</label><div class="position-display" onclick="document.querySelector('.location-filter-wrap').style.display='block'">默认位置</div><div class="location-filter-wrap" style="display:none"><div onclick="document.querySelector('.position-display').innerText='不显示位置'"><span class="name">不显示位置</span></div></div>`)
					} else {
						fmt.Fprint(w, `<label data-checked=true><input type=checkbox checked>公开</label><label data-checked=false><input type=checkbox>好友可见</label><label data-checked=false><input type=checkbox onchange="let a=document.querySelectorAll('label');a[0].dataset.checked=false;a[0].firstChild.checked=false;a[2].dataset.checked=true">仅自己可见</label><label data-checked=true><input type=checkbox checked>立即发布</label><label data-checked=false><input type=checkbox>定时发布</label>`)
					}
					fmt.Fprint(w, `<button onclick="if(document.querySelector('input').files.length){const d=new Date(Date.now()+8*3600*1000);const pad=n=>String(n).padStart(2,'0');localStorage.pubTime=d.getUTCFullYear()+'年'+(d.getUTCMonth()+1)+'月'+d.getUTCDate()+'日 '+pad(d.getUTCHours())+':'+pad(d.getUTCMinutes());localStorage.sent=1;document.body.dataset.awemeId='123';document.body.dataset.objectId='123';document.body.innerText='发布成功'}">`+site.Button+`</button>`)
				}
			}))
			defer srv.Close()
			site.Origin = srv.URL
			d, s := localService(t, root, site)
			defer s.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			r := s.InspectAccount(ctx, platform)
			if r.Account != platform+"_"+social.Digest("test_123")[:24] || r.Data["handle"] != nil || r.Data["nickname"] != nil || r.Data["writes_enabled"] != true {
				t.Fatal(r)
			}
			visibility := "公开可见"
			if site.Private {
				visibility = "仅自己可见"
			}
			req := social.RunArgs{
				Scope: social.Scope{Platform: platform, Action: "post.publish", Account: r.Account, Key: "test"},
				Args:  map[string]any{"title": "样片", "content": "模拟", "video": prepareTestMedia(t, root, "sample.mp4"), "visibility": visibility},
			}
			if got := s.Run(ctx, req); got.Code != "confirmation_required" {
				t.Fatal(got)
			}
			req.Confirm = true
			d.AllowWrites = false
			if got := s.Run(ctx, req); got.Code != "permission" {
				t.Fatal(got)
			}
			d.AllowWrites = true
			req.Account = "wrong"
			if got := s.Run(ctx, req); got.Code != "account_mismatch" {
				t.Fatal(got)
			}
			req.Account = r.Account
			pub := s.Run(ctx, req)
			if pub.Submission != "verified" || pub.Receipt == "" {
				t.Fatal(pub)
			}
			ref := pub.Receipt
			if ref != "123" {
				t.Fatal(pub)
			}
			req.Key = "new-key"
			if dup := s.Run(ctx, req); !dup.Reused || dup.ID != pub.ID || dup.Receipt != ref {
				t.Fatal(dup)
			}
			if !site.Private {
				req.Args["visibility"] = "仅自己可见"
				if got := s.Run(ctx, req); got.Code != "invalid_input" || got.Submission != "not_sent" {
					t.Fatal(got)
				}
			}
			for range 2 {
				if got := s.SessionAction(ctx, platform, "release", false); got.Data["released"] != true || d.Browser != nil || d.Page != nil {
					t.Fatal(got)
				}
			}
			if got := s.InspectAccount(ctx, platform); got.Account != r.Account {
				t.Fatal(got)
			}
		})
	}
}

func TestCreatorLoginQR(t *testing.T) {
	t.Parallel()
	for platform, site := range sites {
		t.Run(platform, func(t *testing.T) {
			t.Parallel()
			const pattern = "width:158px;height:158px;background:repeating-conic-gradient(#000 0% 25%, #fff 0% 50%) 0 0/12px 12px"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				switch r.URL.Path {
				case site.Home:
					fmt.Fprint(w, "<header>扫码登录</header>")
					if site.Frame {
						fmt.Fprint(w, `<div class="login-qrcode-wrap"><div class="qrcode-wrap"><iframe title="二维码" style="width:158px;height:158px;border:0" src="/qr"></iframe></div></div>`)
					} else {
						fmt.Fprintf(w, `<div style="%s">如何扫码</div>`, pattern)
					}
				case "/qr":
					fmt.Fprintf(w, `<body style="margin:0;%s"></body>`, pattern)
				}
			}))
			defer srv.Close()
			site.Origin = srv.URL
			_, s := localService(t, t.TempDir(), site)
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			guest := s.InspectAccount(ctx, platform)
			if guest.Account != "" || guest.Code != "login_required" {
				t.Fatal(guest)
			}
			res := s.SessionAction(ctx, platform, "qr", false)
			image, _ := res.Data["image"].(string)
			if res.Code != "" || res.Account != "" || !strings.HasPrefix(image, "data:image/png;base64,") {
				t.Fatalf("QR unavailable: %s %s", res.Stage, res.Code)
			}
		})
	}
}

func renderPosts(w http.ResponseWriter, row string) {
	fmt.Fprint(w, `<body>暂无作品<script>
	if(localStorage.sent){
	  document.body.innerHTML=('`+row+`').replace('__PUB_TIME__', localStorage.pubTime || '')
	}
	</script>`)
}
