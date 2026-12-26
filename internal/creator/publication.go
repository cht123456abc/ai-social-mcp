package creator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// VideoEvidence contains the original inputs used for read-only review.
type VideoEvidence struct {
	Title      string `json:"title"`
	Content    string `json:"content,omitempty"`
	Video      string `json:"video"`
	Visibility string `json:"visibility"`
}

const maxTitleBytes, maxBodyBytes = 300, 8000

type VideoPost struct {
	Account       string `json:"-"`
	VideoDigest   string `json:"-"`
	Title         string `json:"title"`
	Content       string `json:"content,omitempty"`
	Video         string `json:"video" jsonschema:"MP4 绝对路径"`
	Visibility    string `json:"visibility"`
	PreflightOnly bool   `json:"preflight_only,omitempty" jsonschema:"需写授权，上传填表但不发表。成功 ready=true、not_sent，失败查 issues，禁止接管"`
}

func (s Site) ValidatePost(in VideoPost) error {
	if !social.Valid(in.Title, maxTitleBytes) || strings.ContainsAny(in.Title, "\r\n") || len(in.Content) > maxBodyBytes ||
		!strings.EqualFold(filepath.Ext(in.Video), ".mp4") {
		return errors.New("invalid title, content or video")
	}
	if in.PreflightOnly && !s.SupportsPreflight {
		return errors.New("unsupported preflight")
	}
	if in.Visibility == "" || (in.Visibility != s.PublicVisibility && in.Visibility != s.PrivateVisibility) {
		return errors.New("invalid visibility")
	}
	return nil
}

func (s Site) prepare(ctx context.Context, v social.View, in VideoPost) (social.Intent, social.Result) {
	in.Account = v.Account
	in.Content = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(in.Content)
	values := []string{in.Title, in.Content, in.Visibility}
	plan, r := publication.Prepare(ctx, v, []string{in.Video}, values, true, func(ctx context.Context, snap media.Snapshot, submit social.Submit) social.Result {
		in.Video, in.VideoDigest = snap.Files[0], snap.Digests[0]
		return s.publish(ctx, v, in, submit)
	})
	plan.PreflightOnly = in.PreflightOnly
	return plan, r
}

func (s Site) Registration(summary string) social.Platform {
	summary += fmt.Sprintf("标题非空单行且 ≤%d 字节，正文 ≤%d 字节。", maxTitleBytes, maxBodyBytes)
	return social.Platform{
		Name: s.Platform, Home: s.Origin + "/", Identify: s.Identify, QR: s.loginQR,
		Review: s.review, AllowUnboundMatch: s.WatchReceipt != nil,
		Capabilities: []social.Capability{social.Write(publication.Action, summary, s.ValidatePost, s.prepare)},
	}
}
