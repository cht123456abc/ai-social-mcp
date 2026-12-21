package creator

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type ListInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"返回上限 1 至 50，0 使用平台默认值"`
}
type SearchInput struct {
	Keyword string `json:"keyword"`
}
type DetailInput struct {
	Feed  string `json:"feed_id"`
	Brief bool   `json:"brief,omitempty" jsonschema:"仅返回标题"`
}
type StatsInput struct {
	Note string `json:"note_id"`
}

var postID = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var invalid = errors.New("invalid post arguments")

func ValidateList(in ListInput) error {
	if in.Limit < 0 || in.Limit > 50 {
		return invalid
	}
	return nil
}
func ValidateSearch(in SearchInput) error {
	if !social.Valid(in.Keyword, 200) {
		return invalid
	}
	return nil
}
func ValidateDetail(in DetailInput) error {
	if !postID.MatchString(in.Feed) {
		return invalid
	}
	return nil
}
func ValidateStats(in StatsInput) error {
	if !postID.MatchString(in.Note) {
		return invalid
	}
	return nil
}

func (s Site) Unread(ctx context.Context, v social.View, _ struct{}) social.Result {
	page := v.Page.Context(ctx).Timeout(6 * time.Second)
	defer page.CancelTimeout()
	for page.GetContext().Err() == nil {
		value, err := page.Eval(s.Notice, s.Origin)
		if err == nil && !value.Value.Nil() {
			if owner := s.Identify(ctx, v.Page); owner.Code != "" {
				return owner
			} else if owner.Account != v.Account {
				return social.Fail("account_mismatch", "account", "账号已变化。")
			}
			return social.DataResult(v.Account, map[string]any{"has_indicator": value.Value.Bool()})
		}
		time.Sleep(250 * time.Millisecond)
	}
	return social.PageError()
}
