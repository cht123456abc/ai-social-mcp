package creator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type VideoPost struct {
	Title         string `json:"title"`
	Content       string `json:"content,omitempty"`
	Video         string `json:"video" jsonschema:"MP4 绝对路径"`
	Visibility    string `json:"visibility"`
	PreflightOnly bool   `json:"preflight_only,omitempty" jsonschema:"仅预检，会上传但不发表"`
}

func (s Site) ValidatePost(in VideoPost) error {
	if !social.Valid(in.Title, 300) || strings.ContainsAny(in.Title, "\r\n") || len(in.Content) > 8000 ||
		!strings.EqualFold(filepath.Ext(in.Video), ".mp4") {
		return errors.New("invalid title, content or video")
	}
	if in.Visibility != "公开可见" && !(s.Private && in.Visibility == "仅自己可见") {
		return errors.New("invalid visibility")
	}
	return nil
}

func (s Site) prepare(ctx context.Context, v social.View, in VideoPost) (social.Intent, social.Result) {
	post := publication.Post{Title: in.Title, Content: in.Content, Video: in.Video, Visibility: in.Visibility}
	plan, r := publication.Prepare(ctx, v, post, s.publish)
	plan.PreflightOnly = in.PreflightOnly
	return plan, r
}

func (s Site) Registration(summary string) social.Platform {
	return social.Platform{
		Name: s.Platform, Home: s.Origin + "/", Identify: s.Identify, QR: s.loginQR,
		Review: s.review, AllowUnboundMatch: s.WatchReceipt != nil,
		Capabilities: []social.Capability{social.Write(publication.Action, summary, s.ValidatePost, s.prepare)},
	}
}
