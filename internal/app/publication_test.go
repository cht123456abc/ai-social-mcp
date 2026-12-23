package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// All uploads and clicks are simulated. The service, registry, MCP, SQLite transactions and submit grants are real.
const fixtureAccount = "fixture"

type publicationFixture struct {
	clicks             atomic.Int32
	mode, video, image string
	saved              social.Submit
	entered, resume    chan struct{}
	cancel             context.CancelFunc
}

func (f *publicationFixture) execute(ctx context.Context, v social.View, c publication.Post, submit social.Submit) social.Result {
	f.saved = submit
	if f.entered != nil && v.Key == "first" {
		close(f.entered)
		<-f.resume
		return social.Fail("verification", "preflight", "challenge")
	}
	if f.mode == "cancel-before" {
		f.cancel()
	}
	switch f.mode {
	case "changed":
		return social.Fail("page_changed", "publish_preflight", "missing button")
	case "challenge":
		return social.Fail("verification", "preflight", "challenge")
	case "before":
		panic("before click")
	case "preflight":
		return social.Fail("target_changed", "publish_preflight", "stop")
	case "fabricated":
		return social.Verified(c.Account, "no-click")
	}
	err := submit(func() error {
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
	if f.mode == "cancel-after" {
		f.cancel()
	}
	if submit(func() error { f.clicks.Add(1); return nil }) == nil {
		panic("duplicate grant")
	}
	return social.Verified(c.Account, "offline")
}

func publicationService(t *testing.T, path, slot string, f *publicationFixture) *social.Service {
	t.Helper()
	root, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	media := filepath.Join(root, "media")
	if err = os.MkdirAll(media, 0700); err != nil {
		t.Fatal(err)
	}
	f.video, f.image = filepath.Join(media, "demo.mp4"), filepath.Join(media, "cover.png")
	for _, file := range []string{f.video, f.image, filepath.Join(media, "copy.mp4")} {
		if err = os.WriteFile(file, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if files, _ := filepath.Glob(filepath.Join(root, "upload-*")); len(files) != 0 {
			t.Errorf("snapshot leaked %v", files)
		}
	})
	name, _, _ := strings.Cut(slot, ":")
	const home = "https://demo.example/"
	d := browser.NewProfile(name, root, "unused")
	d.Page = testutil.NewRodTarget(t.Context(), home).Page
	d.AllowWrites = true
	s, err := social.New(path, map[string]social.Session{slot: d})
	if err != nil {
		t.Fatal(err)
	}
	cap := social.Write("post.publish", "fixture", func(publication.Post) error { return nil }, func(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
		return publication.Prepare(ctx, v, in, f.execute)
	})
	if err = s.Install([]social.Platform{{Name: name, Home: home, Identify: func(context.Context, *rod.Page) social.Result { return social.DataResult(fixtureAccount, nil) }, Capabilities: []social.Capability{cap}}}); err != nil {
		t.Fatal(err)
	}
	return s
}
func publicationClient(t *testing.T, s *social.Service) *mcp.ClientSession {
	t.Helper()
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

func TestPublicationConcurrentReplay(t *testing.T) {
	for _, slot := range []string{"douyin:work", "xiaohongshu"} {
		t.Run(slot, func(t *testing.T) {
			f := &publicationFixture{}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), slot, f)
			t.Cleanup(func() { s.Close() })
			client := publicationClient(t, s)
			var group sync.WaitGroup
			results := make(chan social.Result, 8)
			for i := range cap(results) {
				group.Go(func() {
					tool := "social_run"
					fields := map[string]any{"title": "demo", "visibility": "仅自己可见", "content": "test"}
					if slot == "xiaohongshu" {
						fields["images"] = []string{f.image}
						fields["is_ai_generated"] = true
						fields["tags"] = []string{"demo"}
					} else {
						fields["video"] = f.video
					}
					args := map[string]any{"platform": slot, "account": fixtureAccount, "confirm": true, "key": string(rune('a' + i))}
					args["action"] = "post.publish"
					args["args"] = fields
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
					if res.IsError || r.Submission != "verified" || r.ID == "" || r.Platform != slot || r.Account != fixtureAccount || r.Action != "post.publish" {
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
			if stored := s.TaskStatus(id); stored.Source == "" || stored.Action != "post.publish" {
				t.Fatal(stored)
			}
		})
	}
}

func TestPublicationBoundary(t *testing.T) {
	for _, mode := range []string{"before", "after", "late", "unknown", "transport", "fabricated", "wrong-receipt", "preflight", "cancel-before", "cancel-after"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tasks.sqlite")
			f := &publicationFixture{mode: mode}
			s := publicationService(t, path, "xiaohongshu", f)
			in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Account: fixtureAccount, Key: "one", Confirm: true}, Args: map[string]any{"title": "demo", "video": f.video}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.cancel = cancel
			r := s.Run(ctx, in)
			s.Close()
			if f.saved(func() error { t.Fatal("stale grant"); return nil }) == nil {
				t.Fatal("closed grant accepted")
			}
			f.mode = ""
			s = publicationService(t, path, "xiaohongshu", f)
			defer s.Close()
			in.Key = "another"
			in.Args["video"] = filepath.Join(filepath.Dir(f.video), "copy.mp4")
			old := s.Run(t.Context(), in)
			if mode == "preflight" || mode == "cancel-before" {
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
			f := &publicationFixture{mode: mode}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "xiaohongshu", f)
			in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Action: "post.publish", Key: "first", Confirm: true}, Args: map[string]any{
				"title": "test", "content": "a\r\nb", "tags": []any{"#topic"}, "video": f.video, "visibility": initial,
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

func TestPublicationConcurrentCooldown(t *testing.T) {
	f := &publicationFixture{entered: make(chan struct{}), resume: make(chan struct{})}
	s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "xiaohongshu", f)
	defer s.Close()
	s.SetRiskGuard(social.NewRiskGuard(social.DefaultRiskPolicy()))
	run := func(key string) social.Result {
		return s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Action: "post.publish", Key: key, Confirm: true}, Args: map[string]any{"title": key, "video": f.video}})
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

func TestV3PublicationRoundTrip(t *testing.T) {
	for _, slot := range []string{"xiaohongshu", "xiaohongshu:album", "douyin", "wechat_channels"} {
		t.Run(slot, func(t *testing.T) {
			f := &publicationFixture{mode: "unknown"}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), slot, f)
			defer s.Close()
			in := social.RunArgs{Scope: social.Scope{Platform: slot, Account: fixtureAccount, Confirm: true, Key: "same", Action: "post.publish"}, Args: map[string]any{"title": "first", "video": f.video}}
			if slot == "xiaohongshu:album" {
				delete(in.Args, "video")
				in.Args["images"] = []any{f.image}
			}
			if r := s.Run(t.Context(), in); r.Submission != "unknown" {
				t.Fatal(r)
			}
			in.Args["title"] = "different"
			if r := s.Run(t.Context(), in); r.Code != "key_conflict" || f.clicks.Load() != 1 {
				t.Fatal(r)
			}
		})
	}
}

func TestMediaKeyConflict(t *testing.T) {
	for _, first := range []string{"video", "images"} {
		f := &publicationFixture{mode: "unknown"}
		s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "xiaohongshu", f)
		defer s.Close()
		a, b := map[string]any{"title": "demo", "video": f.video}, map[string]any{"title": "demo", "images": []any{f.image}}
		if first == "images" {
			a, b = b, a
		}
		in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "cross-media", Action: "post.publish"}, Args: a}
		if got := s.Run(t.Context(), in); got.Submission != "unknown" {
			t.Fatal(got)
		}
		in.Args = b
		if got := s.Run(t.Context(), in); got.Code != "key_conflict" || f.clicks.Load() != 1 {
			t.Error(first, got, f.clicks.Load())
		}
	}
}

func TestReusedKeyIsBoundAcrossRestarts(t *testing.T) {
	for _, mode := range []string{"verified", "unknown"} {
		f := &publicationFixture{mode: mode}
		path := filepath.Join(t.TempDir(), "tasks.sqlite")
		s := publicationService(t, path, "xiaohongshu", f)
		in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Confirm: true, Account: fixtureAccount, Key: "first"}, Args: map[string]any{"title": "one", "video": f.video}}
		original := s.Run(t.Context(), in)
		in.Key = "retry"
		if r := s.Run(t.Context(), in); !r.Reused || r.ID != original.ID {
			t.Fatal(r)
		}
		s.Close()
		s = publicationService(t, path, "xiaohongshu", f)
		in.Args["title"] = "two"
		if r := s.Run(t.Context(), in); r.Code != "key_conflict" || f.clicks.Load() != 1 {
			t.Error(mode, r, f.clicks.Load())
		}
		s.Close()
	}
}

func TestAccountAcrossSlots(t *testing.T) {
	for _, slots := range [][]string{{"demo", "demo:work"}, {"demo:work", "demo"}, {"demo:work", "demo:other"}} {
		for _, outcome := range []string{"verified", "unknown"} {
			file := filepath.Join(t.TempDir(), "tasks.sqlite")
			f := &publicationFixture{mode: outcome}
			s := publicationService(t, file, slots[0], f)
			in := social.RunArgs{Scope: social.Scope{Platform: slots[0], Account: fixtureAccount, Confirm: true, Key: "one", Action: "post.publish"}, Args: map[string]any{"title": "same", "video": f.video}}
			a := s.Run(t.Context(), in)
			s.Close()
			s = publicationService(t, file, slots[1], f)
			in.Platform, in.Key = slots[1], "two"
			b := s.Run(t.Context(), in)
			if a.ID == "" || b.ID != a.ID || !b.Reused || b.Submission != outcome || f.clicks.Load() != 1 {
				t.Error(slots, outcome, b, f.clicks.Load())
			}
			in.Key, in.Args["title"] = "one", "changed"
			if got := s.Run(t.Context(), in); got.Code != "key_conflict" || f.clicks.Load() != 1 {
				t.Error(slots, got)
			}
			s.Close()
		}
	}
}

func TestTaskKeyRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.sqlite")
	f := &publicationFixture{mode: "unknown"}
	s := publicationService(t, path, "demo:work", f)
	in := social.RunArgs{Scope: social.Scope{Platform: "demo:work", Account: fixtureAccount, Action: "post.publish", Key: "lost", Confirm: true}, Args: map[string]any{"title": "demo", "video": f.video}}
	old := s.Run(t.Context(), in)
	s.Close()
	s = publicationService(t, path, "demo:work", f)
	defer s.Close()
	cs := publicationClient(t, s)
	for _, bad := range []string{"", "account", "action", "platform", "key", "task_id", "missing", "alias"} {
		args := map[string]any{"platform": "demo:work", "account": fixtureAccount, "action": "post.publish", "key": "lost"}
		if bad == "alias" {
			args["platform"] = "demo:other"
		} else if bad == "missing" {
			delete(args, "key")
		} else if bad != "" {
			args[bad] = "different"
		}
		got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "social_task", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(got.StructuredContent)
		var r social.Result
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		if bad == "" && (r.ID == "" || r.ID != old.ID || r.Stage != "click_confirmed" || r.Submission != "unknown") || bad != "" && r.ID != "" || f.clicks.Load() != 1 {
			t.Errorf("%q: %s", bad, raw)
		}
	}
}

func TestRepairGuidance(t *testing.T) {
	f := &publicationFixture{}
	path := filepath.Join(t.TempDir(), "tasks.sqlite")
	for _, tc := range []struct {
		mode, next, submission string
		clicks                 int32
	}{
		{"challenge", "user", "not_sent", 0},
		{"changed", "diagnose", "not_sent", 0},
		{"unknown", "verify_first", "unknown", 1},
		{"verified", "verify_first", "unknown", 1}, // A repaired driver must not replay a frozen intent.
	} {
		s := publicationService(t, path, "demo", f)
		client := publicationClient(t, s)
		args := map[string]any{"platform": "demo", "action": "post.publish", "confirm": true, "account": fixtureAccount, "key": "one", "args": map[string]any{"title": "demo", "video": f.video}}
		f.mode = tc.mode
		res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "social_run", Arguments: args})
		s.Close()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var r social.Result
		if json.Unmarshal(raw, &r) != nil || r.Next != tc.next || r.Submission != tc.submission || f.clicks.Load() != tc.clicks {
			t.Fatalf("%s: %s clicks=%d", tc.mode, raw, f.clicks.Load())
		}
		if tc.mode == "changed" && (!strings.Contains(r.Advice, "missing button") || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "只读诊断")) {
			t.Fatal(r)
		}
	}
}
