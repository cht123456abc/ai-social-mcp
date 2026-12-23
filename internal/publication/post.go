// Package publication shares asset handling across post editors.
package publication

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type Post struct {
	Account    string   `json:"-"`
	Title      string   `json:"title"`
	Content    string   `json:"content,omitempty"`
	Video      string   `json:"video,omitempty" jsonschema:"视频绝对路径，与 images 二选一"`
	Images     []string `json:"images,omitempty" jsonschema:"图片绝对路径，最多 18 张，与 video 二选一"`
	Tags       []string `json:"tags,omitempty"`
	Visibility string   `json:"visibility,omitempty" jsonschema:"公开可见、仅自己可见或仅互关好友可见"`
	Original   bool     `json:"is_original,omitempty"`
	AI         bool     `json:"is_ai_generated,omitempty"`
}

const Action = "post.publish"

func Topic(raw string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), "#"))
}

func (p Post) normalized() Post {
	p.Content = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(p.Content)
	if p.Visibility == "" {
		p.Visibility = "公开可见"
	}
	if len(p.Tags) > 0 {
		tags := make([]string, len(p.Tags))
		for i, tag := range p.Tags {
			tags[i] = Topic(tag)
		}
		p.Tags = tags
	}
	return p
}

// Intent describes a post whose asset paths have been replaced by their hashes.
func (p Post) Intent() social.Intent {
	return social.Intent{Target: p.Account, Parameters: p.normalized()}
}

// Copy the stream being hashed. Separate folders preserve order and duplicate basenames.
func Prepare(ctx context.Context, v social.View, in Post, execute func(context.Context, social.View, Post, social.Submit) social.Result) (social.Intent, social.Result) {
	bad := social.Fail("invalid_asset", "preflight", "请核对素材绝对路径，须为可读的非空普通文件，路径不能含符号链接。")
	if v.Root == "" || (in.Video != "") == (len(in.Images) > 0) || len(in.Images) > 18 {
		return social.Intent{}, bad
	}
	dir, err := os.MkdirTemp(v.Root, "upload-*")
	if err != nil {
		return social.Intent{}, bad
	}
	clean := func() { _ = os.RemoveAll(dir) }
	ready := false
	defer func() {
		if !ready {
			clean()
		}
	}()
	in = in.normalized()
	in.Account = v.Account
	hashed := in
	paths := in.Images
	if in.Video != "" {
		paths = []string{in.Video}
	} else {
		in.Images = make([]string, len(paths))
		hashed.Images = make([]string, len(paths))
	}
	for i, path := range paths {
		dst := filepath.Join(dir, strconv.Itoa(i), filepath.Base(path))
		if os.Mkdir(filepath.Dir(dst), 0700) != nil {
			return social.Intent{}, bad
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
		if err != nil {
			return social.Intent{}, bad
		}
		hash, err := media.Hash(ctx, path, f)
		if errors.Join(err, f.Close()) != nil {
			return social.Intent{}, bad
		}
		if in.Video != "" {
			in.Video, hashed.Video = dst, hash
		} else {
			in.Images[i], hashed.Images[i] = dst, hash
		}
	}
	plan := hashed.Intent()
	plan.Cleanup = clean
	plan.Execute = func(ctx context.Context, submit social.Submit) social.Result {
		return execute(ctx, v, in, submit)
	}
	ready = true
	return plan, social.Success()
}
