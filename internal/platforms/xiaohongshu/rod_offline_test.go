package xiaohongshu

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Replace all page navigations BEFORE Chrome receives them. Tests never forward a
// platform URL, load a profile from disk or pass a real endpoint to the adapter.
type offlineCDP struct {
	rod.CDPClient
	doc       string
	navigates int
}

func (c *offlineCDP) Call(ctx context.Context, sid, m string, arg any) ([]byte, error) {
	if m == "Network.clearBrowserCookies" {
		c.doc = `<!doctype html><div class="login-container"><img class="qrcode-img" src="data:image/png;base64,AA=="></div>`
		return []byte("{}"), nil
	}
	if m == "Page.navigate" {
		c.navigates++
		// Rehydrate a comment only when the prior fixture form was actually submitted.
		doc := c.doc
		raw, e := c.CDPClient.Call(ctx, sid, "Runtime.evaluate", proto.RuntimeEvaluate{Expression: "window.saved || null", ReturnByValue: true})
		var prior struct {
			Result struct {
				Value map[string]any `json:"value"`
			} `json:"result"`
		}
		if e == nil && json.Unmarshal(raw, &prior) == nil && prior.Result.Value != nil {
			saved, _ := json.Marshal(prior.Result.Value)
			doc += "<script>{const posted=" + string(saved) + ";const list=window.__INITIAL_STATE__.note.noteDetailMap.n1.comments.list;if(posted.parent){list[0].subComments=[posted]}else{list.push(posted)}}</script>"
		}
		arg = proto.PageNavigate{URL: "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte(doc))}
	}
	if m == "Target.createTarget" {
		if v, ok := arg.(proto.TargetCreateTarget); !ok || v.URL != "about:blank" {
			return nil, errors.New("expected blank target")
		}
	}
	return c.CDPClient.Call(ctx, sid, m, arg)
}
func TestRodOffline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	tmp := t.TempDir()
	d := newRodDriver(tmp, os.Getenv("AI_SOCIAL_CHROME"), true)
	l := launcher.New().Context(ctx).Bin(d.Chrome).Headless(true).Leakless(false).UserDataDir(tmp).
		Set("remote-debugging-port", "0").Set("disable-extensions").Set("disable-component-update").Set("host-resolver-rules", "MAP * ~NOTFOUND").Set("proxy-server", "http://127.0.0.1:1").Env("HOME="+tmp, "TMPDIR="+tmp, "PATH=/usr/bin:/bin")
	endpoint, err := l.Launch()
	if err != nil {
		t.Fatal(err)
	}
	ws, err := cdp.StartWithURL(ctx, endpoint, nil)
	if err != nil {
		l.Kill()
		t.Fatal(err)
	}
	doc, err := os.ReadFile("testdata/xhs.html")
	if err != nil {
		t.Fatal(err)
	}
	// Reserve the editor and rendered message space before the first keystroke.
	// Otherwise the empty editable paragraph can shift the submit button.
	const layout = `<style>
		.comment-item button, .bottom button { min-height: 36px; min-width: 112px }
		p.content-input, #rendered { display:block; min-height:32px; line-height:32px; margin:0 }
	</style>`
	client := &offlineCDP{CDPClient: ws, doc: string(doc) + layout}
	b := rod.New().Client(client).Context(ctx)
	if err = b.Connect(); err != nil {
		l.Kill()
		t.Fatal(err)
	}
	defer func() {
		if b.Timeout(2*time.Second).Close() != nil {
			l.Kill()
		}
		l.Cleanup()
	}()
	p, err := b.Page(proto.TargetCreateTarget{})
	if err != nil {
		t.Fatal(err)
	}
	d.Chrome = "/invalid/offline-only"
	d.Page = p
	s := actionService(t, d)
	invoke := func(c social.Command) social.Result {
		t.Helper()
		c.Platform = "xiaohongshu"
		c.Account = fixtureAccount
		c.Confirm = true
		c.Key = c.Op
		r := s.Invoke(ctx, c)
		if r.Code != "" || r.Source != "xhs-rod" || r.Action != c.Op {
			if c.Op == "reply_comment_in_feed" || c.Op == "post_comment_to_feed" {
				state, err := p.Timeout(time.Second).Eval(`() => ({
					target: !!window.replyTo, typed: !!document.querySelector('p.content-input')?.innerText.trim(),
					submitted: !!window.saved, nested: !!window.__INITIAL_STATE__?.note?.noteDetailMap?.n1?.comments?.list?.[0]?.subComments?.length
				})`)
				if err == nil {
					t.Log("offline form state", state.Value.String())
				}
			}
			t.Fatalf("%s: %+v", c.Op, r)
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "fixture-reference-only") {
			t.Fatal("token leaked")
		}
		t.Log(c.Op, r.State)
		return r
	}
	if r := invoke(social.Command{Op: "check_login_status"}); r.Account != fixtureAccount {
		t.Fatal(r)
	}
	beforeNav := client.navigates
	if r := invoke(social.Command{Op: "list_feeds"}); len(r.Items) != 1 || r.Items[0].ID != "n1" {
		t.Fatal(r)
	}
	if got := client.navigates - beforeNav; got != 1 {
		t.Fatalf("list_feeds navigated %d times, want 1", got)
	}
	if r := invoke(social.Command{Op: "get_feed_detail", Feed: "n1"}); r.Data["title"] != "样例视频" {
		t.Fatal(r)
	}
	beforeNav = client.navigates
	if r := invoke(social.Command{Op: "get_unread_count"}); r.Data["unread"] != 6 {
		t.Fatal(r)
	}
	if got := client.navigates - beforeNav; got != 1 {
		t.Fatalf("get_unread_count navigated %d times, want 1", got)
	}
	beforeNav = client.navigates
	if r := invoke(social.Command{Op: "get_my_profile"}); len(r.Items) != 1 {
		t.Fatal(r)
	}
	if got := client.navigates - beforeNav; got != 1 {
		t.Fatalf("get_my_profile navigated %d times, want 1", got)
	}
	for _, op := range []string{"like_feed", "favorite_feed"} {
		if r := invoke(social.Command{Op: op, Feed: "n1"}); r.Submission != "verified" {
			t.Fatal(r)
		}
	}
	if r := invoke(social.Command{Op: "list_notifications"}); r.Data["tab"] == nil {
		t.Fatal(r)
	}
	if r := invoke(social.Command{Op: "post_comment_to_feed", Feed: "n1", Interaction: social.Interaction{Text: "评论一"}}); r.Receipt != "comment-id" {
		t.Fatal(r)
	}
	if r := invoke(social.Command{Op: "reply_comment_in_feed", Feed: "n1", Interaction: social.Interaction{Comment: "c1", Text: "回复一"}}); r.Receipt != "reply-id" {
		t.Fatal(r)
	}
	client.doc = `<!doctype html><div class="login-container"><img class="qrcode-img" src="data:image/png;base64,AA=="></div>`
	beforeNav = client.navigates
	if r := invoke(social.Command{Op: "get_login_qrcode"}); r.Data["image"] == nil {
		t.Fatal(r)
	}
	if got := client.navigates - beforeNav; got != 1 {
		t.Fatalf("get_login_qrcode navigated %d times, want 1", got)
	}
}

func TestReadOnlyLogin(t *testing.T) {
	d := newRodDriver(t.TempDir(), "/invalid/offline-only", false)
	if d.writes {
		t.Fatal("QR login must retain read-only mode")
	}
	for _, op := range []string{"list_notifications", "like_feed", "favorite_feed", "post_comment_to_feed", "reply_comment_in_feed", "publish_content", "publish_with_video"} {
		r := d.Prepare(t.Context(), social.Command{Op: op})
		d.Release()
		if r.Code != "permission" || r.Stage != "preflight" || r.Submission != "not_sent" {
			t.Errorf("%s was not blocked before browser startup", op)
		}
	}
}
