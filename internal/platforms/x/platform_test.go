package x

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const header = `<header><button data-testid="SideNav_AccountSwitcher_Button">@tester</button>
<a data-testid="AppTabBar_Profile_Link" href="/tester">Profile</a></header>`
const editorHTML = header + `<main><div data-testid="primaryColumn">
<div id="box" data-testid="tweetTextarea_0" contenteditable="true"></div>
<button disabled id="post" data-testid="tweetButtonInline">Post</button></div></main>
<script>
window.count=0
box.oninput=()=>post.disabled=!box.innerText
post.onclick=()=>{
 count++
 document.body.insertAdjacentHTML("beforeend",'<div data-testid="toast"><a href="/tester/status/2112345678901234567">View</a></div>')
}
</script>`
const detailHTML = header + `<article data-testid="tweet">
<div data-testid="User-Name"><a href="/tester">Tester</a></div>
<div data-testid="tweetText">hello</div>
<a href="/tester/status/2112345678901234567"><time>now</time></a></article>`

func fixture(t *testing.T) *rod.Page {
	t.Helper()
	tmp := t.TempDir()
	d := browser.NewProfile("x", tmp, os.Getenv("AI_SOCIAL_CHROME"))
	l := launcher.New().Context(t.Context()).Bin(d.Chrome).Headless(true).Leakless(false).UserDataDir(tmp).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").Env("HOME="+tmp, "TMPDIR="+tmp, "PATH=/usr/bin:/bin")
	endpoint, err := browser.Launch(l)
	if err != nil {
		t.Fatal(err)
	}
	b := rod.New().ControlURL(endpoint).MustConnect()
	t.Cleanup(func() {
		if b.Timeout(2*time.Second).Close() != nil {
			l.Kill()
		}
		l.Cleanup()
	})
	p, err := b.Page(proto.TargetCreateTarget{})
	if err != nil {
		t.Fatal(err)
	}
	router := p.HijackRequests()
	router.MustAdd("*", func(h *rod.Hijack) {
		u := h.Request.URL()
		if u.Host == "x.com" && h.Request.Method() == "GET" {
			switch u.Path {
			case "/home":
				h.Response.SetHeader("Content-Type", "text/html").SetBody(editorHTML)
				return
			case "/tester/status/2112345678901234567":
				h.Response.SetHeader("Content-Type", "text/html").SetBody(detailHTML)
				return
			}
		}
		h.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
	})
	go router.Run()
	t.Cleanup(func() { router.Stop() })
	return p
}

func TestPublish(t *testing.T) {
	p := fixture(t)
	ctx := t.Context()
	root := t.TempDir()
	d := browser.NewProfile("x", root, "invalid")
	d.Page = p
	d.AllowWrites = true
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{"x": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]social.Platform{Platform()}); err != nil {
		t.Fatal(err)
	}
	in := social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.publish", Account: "@tester", Confirm: true}, Args: map[string]any{"content": "hello"}}
	if r := s.Run(ctx, in); r.Submission != "verified" || r.Receipt != "2112345678901234567" {
		t.Fatalf("%+v", r)
	}
	// Reproduce a first-focus duplicate, then a new timeline permalink
	// with no visible numeric receipt or toast.
	p.MustNavigate(home + "home").MustWaitLoad()
	p.MustEval(`article=>{
       let first=true
       box.oninput=()=>{
         if(first){first=false;box.innerText+=box.innerText}
         post.disabled=!box.innerText
       }
       post.onclick=()=>{
         if(box.innerText!=='hello'||++count!==1)return
         document.body.insertAdjacentHTML('beforeend',article)
         document.querySelector('time').dateTime=new Date().toISOString()
       }
    }`, detailHTML[len(header):])
	view := social.View{Page: p, Account: "@tester"}
	echo, _ := prepare(ctx, view, post{"hello"})
	if r := echo.Execute(ctx, func(click func() error) error { return click() }); r.Submission != "verified" {
		t.Fatal("echo or missing toast", r)
	}
	const id = "2112345678901234567"
	old := social.Result{Action: "post.publish", Data: map[string]any{"review_digest": "3b0ca90e277b9d073be29049604738eaaedf404cdd0db589045b25c975c7a891"}}
	if review(ctx, view, old, map[string]any{"content": "hello", "id": id}) != id ||
		review(ctx, view, old, map[string]any{"content": "other", "id": id}) != "" ||
		review(ctx, view, old, map[string]any{"content": "hello", "id": "2112345678901234568"}) != "" {
		t.Fatal("review binding")
	}
	for _, change := range []string{
		"document.querySelector('button').innerText='@other'",
		"history.pushState({},'', '/compose/post')",
		"post.replaceWith(post.cloneNode(true))",
		"box.innerText='other'",
		"box.insertAdjacentHTML('afterend','<div data-testid=attachments>image</div>')",
	} {
		p.MustNavigate(home + "home").MustWaitLoad()
		v := social.View{Page: p, Account: "@tester"}
		plan, _ := prepare(ctx, v, post{"hello"})
		r := plan.Execute(ctx, func(click func() error) error {
			p.MustEval("()=>{" + change + "}")
			return click()
		})
		if r.Submission != "unknown" || p.MustEval("()=>count").Int() != 0 {
			t.Fatal(change, r)
		}
	}
	p.MustNavigate(home + "home").MustWaitLoad()
	p.MustEval("()=>post.onclick=()=>count++")
	timeout, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	plan, _ := prepare(ctx, social.View{Page: p, Account: "@tester"}, post{"hello"})
	r := plan.Execute(timeout, func(click func() error) error { return click() })
	if r.Submission != "unknown" || p.MustEval("()=>count").Int() != 1 {
		t.Fatal(r)
	}
}

func TestInput(t *testing.T) {
	if statusID.MatchString("0112345678901234567") || !statusID.MatchString("2112345678901234567") {
		t.Fatal("invalid status ID boundary")
	}
	for _, s := range []string{"", " ", " test", "trailing ", "a\tb", "a\rb", "test\x00", strings.Repeat("a", 281)} {
		if validate(post{s}) == nil {
			t.Error("invalid content accepted")
		}
	}
}
