package x

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const home = "https://x.com/"

//go:embed page.js
var pageJS string

const maxCharacters = 280

type post struct {
	Content string `json:"content" jsonschema:"单条纯文字，按账号默认受众立即发帖。"`
}

type reviewInput struct {
	Content string `json:"content"`
	ID      string `json:"id" jsonschema:"详情链接中的 16–20 位数字字符串，首位非零"`
}

func Platform() social.Platform {
	return social.Platform{Name: "x", DisplayName: "X", Home: home, Identify: identify, Review: review, Capabilities: []social.Capability{
		social.WithReview[reviewInput](
			social.Write("post.publish", fmt.Sprintf("account 含 @。仅首页立即发单条纯文字，沿用账号受众，正文非空，禁止首尾空白、NUL、CR、Tab，最多 %d 字符且须通过页面限制。不支持附件、回复、串帖、定时或指定受众。", maxCharacters), validate, prepare),
			"原内容和作品 ID 须与提交证据一致。"),
	}}
}

func validate(in post) error {
	if !social.Valid(in.Content, 4096) || !utf8.ValidString(in.Content) || strings.TrimSpace(in.Content) != in.Content || strings.ContainsAny(in.Content, "\x00\r\t") || utf8.RuneCountInString(in.Content) > maxCharacters {
		return errors.New("invalid text")
	}
	return nil
}

func identify(ctx context.Context, p *rod.Page) social.Result {
	if p.Navigate(home+"home") != nil || p.WaitLoad() != nil {
		return social.PageError()
	}
	for i := 0; i < 60; i++ {
		if route := browser.CheckRoute(p); route != "" {
			return social.Fail(route, "account", "请在 X 完成登录或验证。")
		}
		v, err := p.Eval(pageJS, "identify")
		if err == nil && v.Value.Str() != "" {
			return social.DataResult(v.Value.Str(), nil)
		}
		if browser.Sleep(ctx, 200*time.Millisecond) != nil {
			break
		}
	}
	return social.Fail("identity_unknown", "account", "无法核对 X 账号菜单与个人资料链接。")
}

func prepare(_ context.Context, v social.View, in post) (social.Intent, social.Result) {
	return social.Intent{Values: []string{in.Content}, Execute: func(ctx context.Context, submit social.Submit) social.Result {
		p := v.Page
		// Navigation can render the account menu before the composer.
		var editor *proto.RuntimeRemoteObject
		if !poll(ctx, 6*time.Second, func() bool {
			var err error
			editor, err = p.Evaluate(rod.Eval(pageJS, "editor", v.Account, in.Content).ByObject())
			return err == nil && editor.ObjectID != ""
		}) {
			return social.PageError()
		}
		defer p.Release(editor)
		call := func(method string) bool {
			r, e := p.Evaluate(rod.Eval("function(method){return this[method]()}", method).This(editor).ByUser())
			return e == nil && r.Value.Bool()
		}
		if !call("fill") {
			return social.PageError()
		}
		// Let the controlled editor finish reconciling the input before clicking.
		stable := false
		if !poll(ctx, 5*time.Second, func() bool {
			previous := stable
			stable = call("ready")
			return previous && stable
		}) {
			return social.PageError()
		}
		if submit(func() error {
			if !call("submit") {
				return errors.New("X editor changed")
			}
			return nil
		}) != nil {
			return social.Uncertain("")
		}
		var id string
		if !poll(ctx, 15*time.Second, func() bool {
			r, e := p.Evaluate(rod.Eval("function(){return this.receipt()}").This(editor))
			if e == nil {
				id = r.Value.Str()
			}
			return statusID.MatchString(id)
		}) {
			return social.Uncertain("")
		}
		social.Observe(ctx, proof(v.Account, in.Content, id))
		if !detail(ctx, v, in.Content, id) {
			return social.Uncertain("")
		}
		return social.Verified(v.Account, id)
	}}, social.Success()
}

var statusID = regexp.MustCompile(`^[1-9][0-9]{15,19}$`)

func proof(account, content, id string) []string { return []string{account, content, id} }

func poll(ctx context.Context, d time.Duration, check func() bool) bool {
	for end := time.Now().Add(d); time.Now().Before(end); {
		if check() {
			return true
		}
		if browser.Sleep(ctx, 150*time.Millisecond) != nil {
			break
		}
	}
	return false
}

func detail(ctx context.Context, v social.View, content, id string) bool {
	if !statusID.MatchString(id) || v.Page.Navigate(home+strings.TrimPrefix(v.Account, "@")+"/status/"+id) != nil {
		return false
	}
	return poll(ctx, 15*time.Second, func() bool {
		r, e := v.Page.Eval(pageJS, "detail", v.Account, content, id)
		return e == nil && r.Value.Bool()
	})
}

func review(ctx context.Context, v social.View, old social.Result, q map[string]any) string {
	content, _ := q["content"].(string)
	id, _ := q["id"].(string)
	if old.Action == "post.publish" && old.Data["review_digest"] == social.Digest(proof(v.Account, content, id)) && detail(ctx, v, content, id) {
		return id
	}
	return ""
}
