package xiaohongshu

import (
	"context"
	"errors"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
)

const home = "https://www.xiaohongshu.com/"

func Platform() social.Platform {
	return social.Platform{Name: "xiaohongshu", Home: home, Identify: identify, Capabilities: []social.Capability{
		social.Read("account.profile", "本人昵称与粉丝显示值。指定 tab 时附当前页最多五条笔记。", social.Self, validateProfile, profile),
	}}
}

type profileInput struct {
	Tab string `json:"tab,omitempty" jsonschema:"note、fav 或 liked"`
}

func validateProfile(in profileInput) error {
	switch in.Tab {
	case "", "note", "fav", "liked":
		return nil
	}
	return errors.New("invalid tab")
}

func identify(ctx context.Context, page *rod.Page) social.Result {
	logged, err := checkLogin(ctx, page)
	if err != nil {
		return browserFailure(err)
	}
	if !logged {
		return browserFailure(errLoginRequired)
	}
	me, err := currentUser(ctx, page)
	if err != nil || !social.Valid(me.UserID, 128) {
		return social.Fail("identity_unknown", "account", "未取得稳定登录 ID。")
	}
	return social.DataResult(me.UserID, nil)
}

func (d *rodDriver) BindReferences(id string) func(string, string, string) {
	if d.owner != id {
		clear(d.tokens)
		d.owner = id
	}
	return d.remember
}
