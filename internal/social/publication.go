package social

import (
	"context"
	"encoding/json"
	"strings"
)

// Publisher is the compatibility boundary for existing, media-backed posts.
// Keep the historical action, scope and media fields byte-for-byte stable.
// The same session must provide the write switch, identity, asset snapshot
// and final submit routine. Missing any of them disables execution.
type Publisher interface {
	WritesEnabled() bool
	Fingerprint(context.Context, *Command) error
	Publish(context.Context, Command) Result
}

func Publication[T any](summary string, validate func(T) error, normalize func(T) (Video, Options)) Capability {
	c := definition[T]("post.publish", summary, Self)
	if c.schema == nil || validate == nil || normalize == nil {
		return Capability{}
	}
	c.publication = func(args map[string]any) (Video, Options, error) {
		in, err := decodeInput(c.schema, args, validate)
		if err != nil {
			return Video{}, Options{}, err
		}
		v, o := normalize(in)
		return v, o, nil
	}
	return c
}

// EquivalentPosts supplies alternate v2 spellings of the same submitted payload.
// It cannot modify the actual command, task ID or guard.
func (c Capability) EquivalentPosts(f func(Command) []Command) Capability {
	if c.publication == nil || f == nil {
		return Capability{}
	}
	c.equivalents = f
	return c
}

func publishCommand(scope Scope, v Video, options Options) Command {
	scope.Action = ""
	v.Platform, v.Account, v.Key = scope.Platform, scope.Account, scope.Key
	op := "publish_with_video"
	if len(options.Images) > 0 {
		op = "publish_content"
	}
	return Command{Scope: scope, Op: op, Media: v, Options: options}
}

// Publish accepts the v2 wire format. No candidate field is serialized into
// the v2 command, including when a client changes tools after a restart.
func (s *Service) Publish(ctx context.Context, v PublishRequest) Result {
	if !v.Confirm {
		return Fail("confirmation_required", "validate", "请先取得发布授权。")
	}
	scope := Scope{Platform: v.Platform, Account: v.Account, Key: v.Key, Confirm: v.Confirm, Action: "post.publish"}
	if c, ok := s.platform(v.Platform).find(scope.Action); ok && c.publication != nil {
		b, err := json.Marshal(v)
		var args map[string]any
		if err != nil || json.Unmarshal(b, &args) != nil {
			return Fail("invalid_input", "validate", "检查发布参数。")
		}
		for _, key := range []string{"platform", "account", "key", "confirm"} {
			delete(args, key)
		}
		out := s.run(ctx, RunArgs{Scope: scope, Args: args}, true)
		out.Action = publishCommand(scope, v.VideoInput, v.Options).Op
		return out
	}
	return s.Invoke(ctx, publishCommand(scope, v.VideoInput, v.Options))
}

// EditorLineEndings checks both directions across v2 and current builds.
// Bound the compatibility set to whole-document conventions plus the original.
func EditorLineEndings(c Command) []Command {
	out := []Command{c}
	raw := c.Media.Content
	lf := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	if !strings.Contains(lf, "\n") {
		return out
	}
	for _, sep := range []string{"\n", "\r\n", "\r"} {
		c.Media.Content = strings.ReplaceAll(lf, "\n", sep)
		if c.Media.Content != raw {
			out = append(out, c)
		}
	}
	return out
}
