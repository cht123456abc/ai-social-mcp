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
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/x"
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
	observations map[string]fixturePost
}

func (f *costPublicationFixture) prepare(ctx context.Context, v social.View, in fixturePost) (social.Intent, social.Result) {
	asset := filepath.Join(v.Root, "media", f.workload.asset)
	wrongAsset := in.Video != "" || !slices.Equal(in.Images, []string{asset})
	if f.workload.asset == "video.mp4" {
		wrongAsset = in.Video != asset || len(in.Images) != 0
	}
	if v.Platform != f.workload.platform || v.Account != costAccount ||
		(in.Title != "离线发布 first" && in.Title != "离线发布 known") || in.Content != costContent || in.Visibility != f.workload.visibility ||
		wrongAsset || len(in.Tags) != 0 || in.AI {
		return social.Intent{}, social.Fail("fixture_scope", "preflight", "Unexpected offline publication intent.")
	}
	return publication.Prepare(ctx, v, []string{asset}, []string{in.Title, in.Content, in.Visibility}, in.Video != "", func(ctx context.Context, snapshot media.Snapshot, submit social.Submit) social.Result {
		if len(snapshot.Files) != 1 || snapshot.Files[0] == asset {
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
			social.Observe(ctx, costReceipt)
			return r
		}
		return social.Verified(v.Account, costReceipt)
	})
}

func (f *costPublicationFixture) review(_ context.Context, v social.View, old social.Result, args map[string]any) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.workload.platform == "x" {
		content, _ := args["content"].(string)
		if args["id"] == costStatus && f.observations[content].Content == content && content != "" && old.Data["review_digest"] == social.Digest([]string{v.Account, content, costStatus}) {
			return costStatus
		}
		return ""
	}
	title, _ := args["title"].(string)
	in, ok := f.observations[title]
	if !ok || old.Data["review_digest"] != social.Digest(costReceipt) || old.Action != "post.publish" || v.Account != costAccount ||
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
	writeVideo := func(site creator.Site) social.Capability {
		return social.Write("post.publish", "fixture", site.ValidatePost,
			func(ctx context.Context, v social.View, in creator.VideoPost) (social.Intent, social.Result) {
				return f.prepare(ctx, v, fixturePost{Title: in.Title, Content: in.Content, Video: in.Video, Visibility: in.Visibility})
			})
	}
	var publish social.Capability
	switch f.workload.platform {
	case "x":
		platform = x.Platform()
		publish = social.Write("post.publish", "fixture", func(in costText) error {
			if in.Content != costContent+" first" && in.Content != costContent+" known" {
				return fmt.Errorf("unexpected text")
			}
			return nil
		}, f.prepareText)
	case "xiaohongshu":
		platform = xiaohongshu.Platform()
		publish = social.Write("post.publish", "fixture",
			func(in xiaohongshu.Post) error {
				if in.Original || (in.Video != "") == (len(in.Images) > 0) {
					return fmt.Errorf("choose images or video")
				}
				return nil
			}, func(ctx context.Context, v social.View, in xiaohongshu.Post) (social.Intent, social.Result) {
				return f.prepare(ctx, v, fixturePost{Title: in.Title, Content: in.Content, Video: in.Video, Images: in.Images, Visibility: in.Visibility, Tags: in.Tags, AI: in.AI})
			}).WithSubmitOrigin(costXHSSubmitOrigin)
	case "douyin":
		platform = douyin.Platform()
		publish = writeVideo(douyin.Site())
	case "wechat_channels":
		platform = wechat_channels.Platform()
		publish = writeVideo(wechat_channels.Site())
	}
	publish.Description = platform.Capabilities[0].Description
	platform.Capabilities = []social.Capability{publish}
	platform.Identify = func(context.Context, *rod.Page) social.Result {
		return social.DataResult(f.workload.account(), nil)
	}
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
	site := &costPublicationFixture{workload: w, observations: map[string]fixturePost{}}
	platform := site.platform()
	session := browser.NewProfile(w.platform, root, "unused")
	session.AllowWrites = true
	site.home = platform.Home
	site.target = testutil.NewRodTarget(ctx, site.home)
	session.Page = site.target.Page
	var driver social.Session = session
	if w.handoff {
		driver = &costHandoff{Session: session, site: site}
	}
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{w.platform: driver})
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
	return os.WriteFile(filepath.Join(root, "submissions"), []byte(strconv.Itoa(site.submissions)), 0600)
}

const costStatus = "2112345678901234567"

type costText struct {
	Content string `json:"content" jsonschema:"单条纯文字，按账号默认受众立即发帖。"`
}

func (f *costPublicationFixture) prepareText(_ context.Context, v social.View, in costText) (social.Intent, social.Result) {
	return social.Intent{Values: []string{in.Content}, Execute: func(ctx context.Context, submit social.Submit) social.Result {
		if f.workload.handoff {
			return social.PageError()
		}
		if err := submit(func() error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.submissions++
			f.observations[in.Content] = fixturePost{Content: in.Content}
			return nil
		}); err != nil {
			return social.Uncertain("")
		}
		if f.workload.review {
			social.Observe(ctx, []string{v.Account, in.Content, costStatus})
			return social.Uncertain("")
		}
		return social.Verified(v.Account, costStatus)
	}}, social.Success()
}

type costHandoff struct {
	*browser.Session
	site           *costPublicationFixture
	typed, receipt string
}

func (d *costHandoff) Control(_ context.Context, w *social.BrowserWork, a social.BrowserArgs, before func(string) bool) social.Result {
	switch a.Action {
	case "snapshot":
		d.typed, d.receipt = "", ""
		return social.DataResult(w.Account, map[string]any{"refs": []string{"1", "2"}})
	case "act":
		if a.Op == "type" && a.Ref == "1" && len(w.Values) == 1 && w.Values[0] == a.Text && before("act.type.editable") {
			d.typed = a.Text
			return social.Success()
		}
	case "submit":
		if a.Op == "click" && a.Ref == "2" && d.typed != "" && d.receipt == "" && before("submit.click.button") {
			d.receipt = costStatus
			d.site.mu.Lock()
			d.site.submissions++
			d.site.mu.Unlock()
			return social.Success()
		}
	case "verify":
		if w.Submitted && d.receipt != "" && a.Text == d.receipt && a.URL == "https://x.com/offline" {
			return social.Verified(w.Account, "smart_"+social.Digest(d.receipt)[:32])
		}
	}
	return social.PageError()
}
