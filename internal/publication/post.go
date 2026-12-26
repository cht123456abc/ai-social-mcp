// Package publication prepares media-backed intents. Editors own their
// input types, validation, defaults and the order of authorized values.
package publication

import (
	"context"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const Action = "post.publish"

type Execute func(context.Context, media.Snapshot, social.Submit) social.Result

func Prepare(ctx context.Context, v social.View, paths, values []string, hash bool, execute Execute) (social.Intent, social.Result) {
	snap, cleanup, err := media.Freeze(ctx, v.Root, paths, hash)
	if err != nil {
		return social.Intent{}, social.Fail("invalid_asset", "preflight", "请核对素材绝对路径，须为可读的非空普通文件，路径不能含符号链接。")
	}
	return social.Intent{Files: snap.Files, Values: values, Cleanup: cleanup, Execute: func(ctx context.Context, submit social.Submit) social.Result {
		return execute(ctx, snap, submit)
	}}, social.Success()
}
