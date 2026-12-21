package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// All uploads and clicks are simulated. The service, registry, both MCP wire
// formats, SQLite transactions and submit grants are real.
type publicationFixture struct {
	*fixtureDriver
	clicks atomic.Int32
	mode   string
	saved  social.Command
}

func (*publicationFixture) Legacy() social.Legacy { return nil }

func (f *publicationFixture) Prepare(ctx context.Context, c social.Command) social.Result {
	if c.Media.Video == "fixture://renamed.mp4" {
		c.Media.Video = sampleVideo
	}
	return f.fixtureDriver.Prepare(ctx, c)
}

func (f *publicationFixture) Fingerprint(_ context.Context, c *social.Command) error {
	if c.Media.Video != "" {
		c.Media.Video = social.Digest("video")
	}
	if len(c.Images) > 0 {
		c.Images = []string{social.Digest("image")}
	}
	return nil
}
func (f *publicationFixture) Publish(ctx context.Context, c social.Command) social.Result {
	f.saved = c
	switch f.mode {
	case "before":
		panic("before click")
	case "preflight":
		return social.Fail("target_changed", "publish_preflight", "stop")
	case "fabricated":
		return social.Receipt(c, "no-click", "verified")
	}
	err := c.Submit(ctx, func() error {
		f.clicks.Add(1)
		if f.mode == "after" {
			panic("lost response")
		}
		if f.mode == "transport" {
			return errors.New("transport")
		}
		return nil
	})
	if err != nil || f.mode == "late" {
		return social.Fail("timeout", "publish_preflight", "stop")
	}
	if f.mode == "unknown" {
		return social.Uncertain("")
	}
	if f.mode == "wrong-receipt" {
		c.Account = "other"
	}
	return social.Receipt(c, "offline", "verified")
}

func publicationService(t *testing.T, path, slot string, f *publicationFixture) *social.Service {
	t.Helper()
	s, err := social.New(path, map[string]social.Session{slot: f})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	return s
}

func publicationClient(t *testing.T, s *social.Service, mode string) *mcp.ClientSession {
	t.Helper()
	t.Setenv("AI_SOCIAL_TOOLS", mode)
	a, b := mcp.NewInMemoryTransports()
	srv, err := server(s).Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestPublicationCrossToolRace(t *testing.T) {
	for _, slot := range []string{"douyin:work", "xiaohongshu"} {
		t.Run(slot, func(t *testing.T) {
			f := &publicationFixture{fixtureDriver: newFixture()}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), slot, f)
			t.Cleanup(func() { s.Close() })
			old, five := publicationClient(t, s, "11"), publicationClient(t, s, "5")
			var group sync.WaitGroup
			results := make(chan social.Result, 8)
			for i := range cap(results) {
				group.Go(func() {
					client, tool := old, "social_publish"
					fields := map[string]any{"title": "demo", "visibility": "仅自己可见", "content": "test"}
					if slot == "xiaohongshu" {
						fields["images"] = []string{"fixture://cover.png"}
						fields["is_ai_generated"] = true
						fields["tags"] = []string{"demo"}
					} else {
						fields["video"] = sampleVideo
					}
					args := map[string]any{"platform": slot, "account": fixtureAccount, "confirm": true, "key": string(rune('a' + i))}
					if i%2 == 0 {
						client, tool = five, "social_run"
						args["action"] = "post.publish"
						args["args"] = fields
					} else {
						for k, v := range fields {
							args[k] = v
						}
					}
					res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
					if err != nil {
						t.Error(err)
						return
					}
					b, _ := json.Marshal(res.StructuredContent)
					var r social.Result
					if err = json.Unmarshal(b, &r); err != nil {
						t.Error(err)
						return
					}
					if res.IsError || r.Submission != "verified" || r.ID == "" || r.Platform != slot || r.Account != fixtureAccount || i%2 == 0 && r.Action != "post.publish" {
						t.Errorf("%s: %+v", tool, r)
					}
					results <- r
				})
			}
			group.Wait()
			close(results)
			fresh := 0
			id := ""
			for r := range results {
				if !r.Reused {
					fresh++
				}
				if id != "" && id != r.ID {
					t.Fatal("different task IDs")
				}
				id = r.ID
			}
			if fresh != 1 || f.clicks.Load() != 1 {
				t.Fatalf("fresh %d clicks %d", fresh, f.clicks.Load())
			}
			if stored := s.TaskStatus(id); stored.Action != f.saved.Op || stored.Action == "post.publish" || stored.Source != f.Source() {
				t.Fatal(stored)
			}
			if f.saved.Action != "" || f.saved.Media.Platform != slot || f.saved.Media.Account != fixtureAccount || f.saved.Visibility != "仅自己可见" {
				t.Fatal("lost v2 parameters")
			}
		})
	}
}

func TestPublicationBoundary(t *testing.T) {
	for _, mode := range []string{"before", "after", "late", "unknown", "transport", "fabricated", "wrong-receipt", "preflight"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tasks.sqlite")
			f := &publicationFixture{fixtureDriver: newFixture(), mode: mode}
			s := publicationService(t, path, "xiaohongshu", f)
			in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Account: fixtureAccount, Key: "one", Confirm: true}, Args: map[string]any{"title": "demo", "video": sampleVideo}}
			r := s.Run(t.Context(), in)
			s.Close()
			if f.saved.Submit(t.Context(), func() error { t.Fatal("stale grant"); return nil }) == nil {
				t.Fatal("closed grant accepted")
			}
			f.mode = ""
			s = publicationService(t, path, "xiaohongshu", f)
			defer s.Close()
			old := s.Publish(t.Context(), social.PublishRequest{Confirm: true, VideoInput: social.Video{Platform: "xiaohongshu", Account: fixtureAccount, Key: "another", Title: "demo", Video: "fixture://renamed.mp4"}})
			if mode == "preflight" {
				if r.Submission != "not_sent" || r.ID != "" || old.Submission != "verified" || old.Reused || f.clicks.Load() != 1 {
					t.Fatal(r, old)
				}
				return
			}
			if r.Submission != "unknown" || r.Next != "verify_first" || old.ID != r.ID || !old.Reused || old.Submission != "unknown" || f.clicks.Load() > 1 {
				t.Fatal(r, old)
			}
		})
	}
}

func TestPublicationEquivalentInputs(t *testing.T) {
	for _, initial := range []string{"", "公开可见"} {
		for _, mode := range []string{"preflight", "unknown", "verified"} {
			f := &publicationFixture{fixtureDriver: newFixture(), mode: mode}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "xiaohongshu", f)
			in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Action: "post.publish", Key: "first", Confirm: true}, Args: map[string]any{
				"title": "test", "content": "a\r\nb", "tags": []any{"#topic"}, "video": sampleVideo, "visibility": initial,
			}}
			r := s.Run(t.Context(), in)
			f.mode = ""
			in.Key = "changed"
			in.Args["visibility"] = "公开可见"
			if initial != "" {
				in.Args["visibility"] = ""
			}
			in.Args["content"] = "a\nb"
			in.Args["tags"] = []any{"topic"}
			got := s.Run(t.Context(), in)
			if mode == "preflight" {
				if r.Submission != "not_sent" || got.Submission != "verified" || got.Reused {
					t.Fatal(r, got)
				}
			} else if !got.Reused || got.ID != r.ID || got.Submission != mode {
				t.Fatal(r, got)
			}
			if f.clicks.Load() != 1 {
				t.Fatal("unexpected clicks", f.clicks.Load())
			}
			s.Close()
		}
	}
}

type cooldownFixture struct {
	*publicationFixture
	entered, resume chan struct{}
}

func (f *cooldownFixture) Publish(ctx context.Context, c social.Command) social.Result {
	if c.Key == "first" {
		close(f.entered)
		<-f.resume
		return social.Fail("verification", "publish_preflight", "challenge")
	}
	return f.publicationFixture.Publish(ctx, c)
}

func TestPublicationConcurrentCooldown(t *testing.T) {
	f := &cooldownFixture{&publicationFixture{fixtureDriver: newFixture()}, make(chan struct{}), make(chan struct{})}
	s, err := social.New(filepath.Join(t.TempDir(), "tasks.sqlite"), map[string]social.Session{"xiaohongshu": f})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	s.SetRiskGuard(social.NewRiskGuard(social.DefaultRiskPolicy()))
	run := func(key string) social.Result {
		return s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Action: "post.publish", Key: key, Confirm: true}, Args: map[string]any{"title": key, "video": sampleVideo}})
	}
	first, second := make(chan social.Result, 1), make(chan social.Result, 1)
	go func() { first <- run("first") }()
	<-f.entered
	go func() { second <- run("second") }()
	close(f.resume)
	a, b := <-first, <-second
	if a.Code != "verification" || b.Stage != "cooldown" || f.clicks.Load() != 0 {
		t.Fatal(a, b)
	}
}

func (*publicationFixture) WritesEnabled() bool { return true }
