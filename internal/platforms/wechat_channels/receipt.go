package wechat_channels

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const listPath = "/micro/content/cgi-bin/mmfinderassistant-bin/post/post_list"

// Observe only the list response already loaded by the authenticated page.
// No direct API calls, replay, or capture of request parameters.
func watchReceipt(p *rod.Page, in publication.Post, since time.Time) func() (string, time.Time) {
	ctx, cancel := context.WithCancel(p.GetContext())
	var id proto.NetworkRequestID
	var body []byte
	wait := p.Context(ctx).EachEvent(func(e *proto.NetworkResponseReceived) {
		u, err := url.Parse(e.Response.URL)
		if err != nil || u.Scheme != "https" || u.Host != "channels.weixin.qq.com" || u.User != nil || u.EscapedPath() != listPath || e.Response.Status < 200 || e.Response.Status >= 300 || e.Response.MIMEType != "application/json" {
			return
		}
		id = e.RequestID
	}, func(e *proto.NetworkLoadingFinished) bool {
		if id == "" || id != e.RequestID {
			return false
		}
		if e.EncodedDataLength > 4<<20 {
			return true
		}
		result, err := (proto.NetworkGetResponseBody{RequestID: id}).Call(p.Context(ctx))
		if err != nil || len(result.Body) > 4<<20 {
			return true
		}
		if result.Base64Encoded {
			body, _ = base64.StdEncoding.DecodeString(result.Body)
		} else {
			body = []byte(result.Body)
		}
		return true
	})
	return func() (string, time.Time) {
		// The DOM is already populated. Only drain events for this navigation.
		timer := time.AfterFunc(time.Second, cancel)
		wait()
		timer.Stop()
		cancel()
		return matchList(p.GetContext(), body, in, since, time.Now())
	}
}

type feedRow struct {
	ObjectID            string
	CreateTime          int64
	Status, VisibleType int
	Desc                struct {
		Description *string
		MediaType   int
		ShortTitle  []struct{ ShortTitle string }
		Media       []struct {
			MediaType, VideoPlayLen int
			FileSize, MD5Sum        string
		}
	}
}

type byteCount int64

func (n *byteCount) Write(b []byte) (int, error) { *n += byteCount(len(b)); return len(b), nil }

func matchList(ctx context.Context, body []byte, in publication.Post, since, now time.Time) (string, time.Time) {
	var result struct {
		ErrCode *int
		Data    struct{ List []feedRow }
	}
	if in.Visibility != "公开可见" || in.Account == "" || in.VideoDigest == "" || since.IsZero() || json.Unmarshal(body, &result) != nil || result.ErrCode == nil || *result.ErrCode != 0 {
		return "", time.Time{}
	}
	var candidate *feedRow
	for i := range result.Data.List {
		r := &result.Data.List[i]
		if r.CreateTime < since.Unix() || r.CreateTime > now.Unix() || r.CreateTime > since.Add(3*time.Minute).Unix() {
			continue
		}
		// More than one publication in the submission window is ambiguous.
		if candidate != nil {
			return "", time.Time{}
		}
		candidate = r
	}
	if candidate == nil || candidate.Status != 1 || candidate.VisibleType != 1 || !social.Valid(candidate.ObjectID, 128) {
		return "", time.Time{}
	}
	d := candidate.Desc
	if d.MediaType != 4 || len(d.Media) != 1 || len(d.ShortTitle) != 1 || d.ShortTitle[0].ShortTitle != in.Title || d.Description == nil ||
		strings.ReplaceAll(*d.Description, "\r\n", "\n") != strings.ReplaceAll(in.Content, "\r\n", "\n") {
		return "", time.Time{}
	}
	m := d.Media[0]
	if m.MediaType != 4 || m.VideoPlayLen <= 0 || len(m.MD5Sum) != 32 {
		return "", time.Time{}
	}
	// MD5 is the site's file comparison field only. Retain the local SHA-256
	// binding and verify the byte count against the exact same file read.
	h := md5.New()
	var n byteCount
	digest, err := media.Hash(ctx, in.Video, io.MultiWriter(h, &n))
	if err != nil || digest != in.VideoDigest || strconv.FormatInt(int64(n), 10) != m.FileSize || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), m.MD5Sum) {
		return "", time.Time{}
	}
	return "card_" + social.Digest([]string{in.Account, candidate.ObjectID, in.VideoDigest})[:24], time.Unix(candidate.CreateTime, 0)
}
