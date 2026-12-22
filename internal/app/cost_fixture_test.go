package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const costXHSSubmitOrigin = "https://creator.xiaohongshu.com/"

type costPublicationFixture struct {
	target       *testutil.RodTarget
	home         string
	workload     costWorkload
	mu           sync.Mutex
	submissions  int
	observations map[string]publication.Post
}

func (f *costPublicationFixture) prepare(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
	want := f.workload.inputs(v.Root, v.Key)
	wrongAsset := in.Video != "" || !slices.Equal(in.Images, []string{filepath.Join(v.Root, "media", f.workload.asset)})
	if f.workload.asset == "video.mp4" {
		wrongAsset = in.Video != want["video"] || len(in.Images) != 0
	}
	if v.Platform != f.workload.platform || v.Account != costAccount ||
		in.Title != want["title"] || in.Content != costContent || in.Visibility != f.workload.visibility ||
		wrongAsset || len(in.Tags) != 0 || in.Original || in.AI {
		return social.Intent{}, social.Fail("fixture_scope", "preflight", "Unexpected offline publication intent.")
	}
	return publication.Prepare(ctx, v, in, func(_ context.Context, v social.View, snapshot publication.Post, submit social.Submit) social.Result {
		if (in.Video != "" && snapshot.Video == in.Video) || (len(in.Images) != 0 && slices.Equal(in.Images, snapshot.Images)) {
			return social.Fail("fixture_snapshot", "preflight", "Expected a separate asset snapshot.")
		}
		if f.workload.platform == "xiaohongshu" {
			f.target.SetURL(costXHSSubmitOrigin)
			defer f.target.SetURL(f.home)
		}
		err := submit(func() error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.submissions++
			f.observations[in.Title] = in
			return nil
		})
		if err != nil {
			return social.Uncertain("")
		}
		if f.workload.review {
			r := social.Uncertain("")
			r.Data = map[string]any{"review_digest": social.Digest(costReceipt)}
			return r
		}
		return social.Verified(v.Account, costReceipt)
	})
}

func (f *costPublicationFixture) review(_ context.Context, v social.View, old social.Result, args map[string]any) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	title, _ := args["title"].(string)
	in, ok := f.observations[title]
	if !ok || old.Data["review_digest"] != social.Digest(costReceipt) || old.Action != "publish_with_video" || v.Account != costAccount ||
		args["video"] != in.Video || args["content"] != in.Content || args["visibility"] != in.Visibility ||
		args["published"] == nil || args["published"] != old.Data["started_at"] {
		return ""
	}
	return costReceipt
}

// The production platform and input schema are mirrored at the single
// callback boundary where the browser submit and observation are simulated.
func (f *costPublicationFixture) platform() social.Platform {
	var platform social.Platform
	writeVideo := func(site creator.Site, summary string) social.Capability {
		return social.Write("post.publish", summary, site.ValidatePost,
			func(ctx context.Context, v social.View, in creator.VideoPost) (social.Intent, social.Result) {
				return f.prepare(ctx, v, publication.Post{Title: in.Title, Content: in.Content, Video: in.Video, Visibility: in.Visibility})
			})
	}
	var publish social.Capability
	switch f.workload.platform {
	case "xiaohongshu":
		platform = xiaohongshu.Platform()
		publish = social.Write("post.publish", "发布本人图文或视频，保留可见范围、原创与 AI 声明。",
			func(in publication.Post) error {
				if (in.Video != "") == (len(in.Images) > 0) {
					return fmt.Errorf("choose images or video")
				}
				return nil
			}, f.prepare).WithSubmitOrigin(costXHSSubmitOrigin)
	case "douyin":
		platform = douyin.Platform()
		publish = writeVideo(douyin.Site(), "发布本人 MP4 视频。必须指定公开可见或仅自己可见。")
	case "wechat_channels":
		platform = wechat_channels.Platform()
		publish = writeVideo(wechat_channels.Site(), "发布本人 MP4 视频。必须指定公开可见，设为不显示位置并立即发表。")
	}
	platform.Capabilities = []social.Capability{publish}
	platform.Identify = func(context.Context, *rod.Page) social.Result {
		return social.DataResult(costAccount, nil)
	}
	platform.Review = nil
	if f.workload.review {
		platform.Review = f.review
	}
	return platform
}

// TestCostFixtureMCP is a subprocess entry point. Its stdout is reserved for MCP.
func TestCostFixtureMCP(t *testing.T) {
	if os.Getenv("AI_SOCIAL_COST_CHILD") != "1" {
		t.Skip("started by TestPublishCostMatrix")
	}
	if err := runCostFixtureMCP(t.Context()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runCostFixtureMCP(ctx context.Context) error {
	name := os.Getenv("AI_SOCIAL_COST_WORKLOAD")
	i := slices.IndexFunc(costWorkloads, func(w costWorkload) bool { return w.name == name })
	if i < 0 {
		return fmt.Errorf("unknown offline workload %q", name)
	}
	root := os.Getenv("AI_SOCIAL_DATA_DIR")
	w := costWorkloads[i]
	site := &costPublicationFixture{workload: w, observations: map[string]publication.Post{}}
	platform := site.platform()
	session := browser.NewProfile(w.platform, root, "unused")
	session.AllowWrites = true
	site.home = platform.Home
	site.target = testutil.NewRodTarget(ctx, site.home)
	session.Page = site.target.Page
	session.SourceName = w.platform + "-rod"
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{w.platform: session})
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Install([]social.Platform{platform}); err != nil {
		return err
	}
	policy := social.DefaultRiskPolicy()
	policy.WriteMin, policy.WriteJitter = 0, 0
	policy.ReadMin, policy.ReadJitter = 0, 0
	s.SetRiskGuard(social.NewRiskGuard(policy))
	if err := server(s).Run(ctx, &mcp.StdioTransport{}); err != nil {
		return err
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	if site.submissions != len(site.observations) {
		return fmt.Errorf("a publication intent triggered multiple simulated clicks")
	}
	return os.WriteFile(filepath.Join(root, "submissions"), []byte(strconv.Itoa(site.submissions)), 0600)
}
