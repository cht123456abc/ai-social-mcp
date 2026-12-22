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

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Only the platform side of publication and review is simulated. The real
// capabilities, submit reservation, and review persistence remain in use.
type costPublicationFixture struct {
	workload     costWorkload
	root         string
	mu           sync.Mutex
	submissions  int
	observations map[string]social.Command
}

func (f *costPublicationFixture) Source() string    { return f.workload.platform + "-rod" }
func (*costPublicationFixture) Close()              {}
func (*costPublicationFixture) Release()            {}
func (*costPublicationFixture) WritesEnabled() bool { return true }

func (f *costPublicationFixture) Prepare(_ context.Context, c social.Command) social.Result {
	want := f.workload.inputs(f.root, c.Key)
	wrongAsset := c.Media.Video != "" || !slices.Equal(c.Images, []string{filepath.Join(f.root, "media", f.workload.asset)})
	if f.workload.asset == "video.mp4" {
		wrongAsset = c.Media.Video != want["video"] || len(c.Images) != 0
	}
	if c.Platform != f.workload.platform || !c.Confirm || c.Account != costAccount ||
		c.Media.Title != want["title"] || c.Media.Content != costContent || c.Visibility != f.workload.visibility ||
		wrongAsset || len(c.Media.Tags) != 0 || c.Original || c.AI {
		return social.Fail("fixture_scope", "preflight", "Unexpected offline publication intent.")
	}
	return social.DataResult(costAccount, nil)
}

func (f *costPublicationFixture) Fingerprint(ctx context.Context, c *social.Command) error {
	path := c.Media.Video
	if len(c.Images) == 1 {
		path = c.Images[0]
	}
	hash, err := media.Hash(ctx, f.root, path, nil)
	if err != nil {
		return err
	}
	if len(c.Images) == 1 {
		c.Images = []string{hash}
	} else {
		c.Media.Video = hash
	}
	return nil
}

func (f *costPublicationFixture) Publish(ctx context.Context, c social.Command) social.Result {
	if err := c.Submit(ctx, func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.submissions++
		f.observations[c.Media.Title] = c
		return nil
	}); err != nil || f.workload.review {
		return social.Uncertain("")
	}
	return social.Receipt(c, costReceipt, "verified")
}

func (f *costPublicationFixture) Review(_ context.Context, _ string, q social.PublicationReview) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.observations[q.Title]
	if !ok || q.Video != c.Media.Video || q.Visibility != c.Visibility || q.Content != c.Media.Content {
		return ""
	}
	return costReceipt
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
	site := &costPublicationFixture{workload: w, root: root, observations: map[string]social.Command{}}
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{w.platform: site})
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Install(platforms.Registry()); err != nil {
		return err
	}
	policy := social.DefaultRiskPolicy()
	policy.WriteMin, policy.WriteJitter = 0, 0
	s.SetRiskGuard(social.NewRiskGuard(policy))
	if err := server(s).Run(ctx, &mcp.StdioTransport{}); err != nil {
		return err
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	return os.WriteFile(filepath.Join(root, "submissions"), []byte(strconv.Itoa(site.submissions)), 0600)
}
