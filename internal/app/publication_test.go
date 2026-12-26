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
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// All uploads and clicks are simulated. The service, registry, MCP, SQLite transactions and submit grants are real.
const fixtureAccount = "fixture"

type fixturePost struct {
	Account    string   `json:"-"`
	Title      string   `json:"title"`
	Content    string   `json:"content,omitempty"`
	Visibility string   `json:"visibility,omitempty"`
	Video      string   `json:"video,omitempty"`
	Images     []string `json:"images,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	AI         bool     `json:"is_ai_generated,omitempty"`
}

type publicationFixture struct {
	clicks             atomic.Int32
	mode, video, image string
	saved              social.Submit
	entered, resume    chan struct{}
	cancel             context.CancelFunc
}

func (f *publicationFixture) execute(ctx context.Context, v social.View, c fixturePost, submit social.Submit) social.Result {
	f.saved = submit
	if f.entered != nil && c.Title == "first" {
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
	return social.Verified(c.Account, "offline")
}

func publicationService(t *testing.T, path, slot string, f *publicationFixture) *social.Service {
	t.Helper()
	root, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	mediaDir := filepath.Join(root, "media")
	if err = os.MkdirAll(mediaDir, 0700); err != nil {
		t.Fatal(err)
	}
	f.video, f.image = filepath.Join(mediaDir, "demo.mp4"), filepath.Join(mediaDir, "cover.png")
	for _, file := range []string{f.video, f.image} {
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
	cap := social.Write("post.publish", "fixture", func(fixturePost) error { return nil }, func(ctx context.Context, v social.View, in fixturePost) (social.Intent, social.Result) {
		in.Account = v.Account
		paths := in.Images
		if in.Video != "" {
			paths = []string{in.Video}
		}
		return publication.Prepare(ctx, v, paths, append([]string{in.Title, in.Content, in.Visibility}, in.Tags...), in.Video != "", func(ctx context.Context, snap media.Snapshot, submit social.Submit) social.Result {
			if in.Video != "" {
				in.Video = snap.Files[0]
			} else {
				in.Images = snap.Files
			}
			return f.execute(ctx, v, in, submit)
		})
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

func TestInspectLiveContract(t *testing.T) {
	f := &publicationFixture{}
	s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "demo", f)
	t.Cleanup(func() { s.Close() })
	client := publicationClient(t, s)
	if instructions := client.InitializeResult().Instructions; !strings.Contains(instructions, "明确要求发布即授权本次") || !strings.Contains(instructions, "confirm=true") {
		t.Fatal("missing direct publication guidance")
	}
	for _, live := range []bool{false, true} {
		args := map[string]any{}
		if live {
			args = map[string]any{"platform": "demo", "action": "post.publish", "live": true}
		}
		res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "social_inspect", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var r social.Result
		if json.Unmarshal(raw, &r) != nil || r.Data["version"] != client.InitializeResult().ServerInfo.Version ||
			live && (r.Account != fixtureAccount || r.Data["writes_enabled"] != true || r.Data["args"] == nil || r.Data["tool"] != "social_run") || f.clicks.Load() != 0 {
			t.Errorf("inspect live=%v: %s", live, raw)
		}
	}
}

func TestPublicationConcurrentRequests(t *testing.T) {
	for _, slot := range []string{"douyin:work", "xiaohongshu"} {
		t.Run(slot, func(t *testing.T) {
			f := &publicationFixture{}
			s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), slot, f)
			t.Cleanup(func() { s.Close() })
			client := publicationClient(t, s)
			var group sync.WaitGroup
			results := make(chan social.Result, 8)
			for range cap(results) {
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
					args := map[string]any{"platform": slot, "account": fixtureAccount, "confirm": true}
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
			ids := map[string]bool{}
			for r := range results {
				if ids[r.ID] || s.TaskStatus(r.ID).Action != "post.publish" {
					t.Fatal("expected an independent task", r)
				}
				ids[r.ID] = true
			}
			if len(ids) != cap(results) || int(f.clicks.Load()) != len(ids) {
				t.Fatalf("tasks %d clicks %d", len(ids), f.clicks.Load())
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
			in := social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Account: fixtureAccount, Confirm: true}, Args: map[string]any{"title": "demo", "video": f.video}}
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
			old := s.TaskStatus(r.ID)
			if mode == "preflight" || mode == "cancel-before" {
				if r.Submission != "not_sent" || r.ID != "" || old.Code != "not_found" || f.clicks.Load() != 0 {
					t.Fatal(r, old)
				}
				return
			}
			if r.Submission != "unknown" || r.Next != "verify_first" || old.ID != r.ID || old.Submission != "unknown" || f.clicks.Load() > 1 {
				t.Fatal(r, old)
			}
		})
	}
}

func TestPublicationConcurrentCooldown(t *testing.T) {
	f := &publicationFixture{entered: make(chan struct{}), resume: make(chan struct{})}
	s := publicationService(t, filepath.Join(t.TempDir(), "tasks.sqlite"), "xiaohongshu", f)
	defer s.Close()
	s.SetRiskGuard(social.NewRiskGuard(social.DefaultRiskPolicy()))
	run := func(key string) social.Result {
		return s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Action: "post.publish", Confirm: true}, Args: map[string]any{"title": key, "video": f.video}})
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

func TestRepairGuidance(t *testing.T) {
	f := &publicationFixture{}
	path := filepath.Join(t.TempDir(), "tasks.sqlite")
	for _, tc := range []struct {
		mode, next, submission string
		clicks                 int32
	}{
		{"challenge", "user", "not_sent", 0},
		{"changed", "act", "not_sent", 0},
		{"unknown", "verify_first", "unknown", 1},
	} {
		s := publicationService(t, path, "demo", f)
		client := publicationClient(t, s)
		args := map[string]any{"platform": "demo", "action": "post.publish", "confirm": true, "account": fixtureAccount, "args": map[string]any{"title": "demo", "video": f.video}}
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
		if tc.mode == "changed" && (!strings.Contains(r.Advice, "missing button") || r.Data["grant"] == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "grant=")) {
			t.Fatal(r)
		}
	}
}

func TestHandoffKeepsFrozenAssetUntilClose(t *testing.T) {
	f := &publicationFixture{mode: "changed"}
	root := t.TempDir()
	s := publicationService(t, filepath.Join(root, "tasks.sqlite"), "demo", f)
	defer s.Close()
	r := s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: "demo", Action: "post.publish", Account: fixtureAccount, Confirm: true}, Args: map[string]any{"title": "note", "video": f.video}})
	grant, _ := r.Data["grant"].(string)
	if r.Next != "act" || r.Submission != "not_sent" || grant == "" {
		t.Fatal("no handoff", r.Code)
	}
	if err := os.WriteFile(f.video, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	copies, err := filepath.Glob(filepath.Join(root, "upload-*", "*", "demo.mp4"))
	if err != nil || len(copies) != 1 {
		t.Fatal("snapshot not retained", err)
	}
	data, err := os.ReadFile(copies[0])
	if err != nil || string(data) != "sample" {
		t.Fatal("wrong frozen bytes", err)
	}
	closed := s.RunBrowser(t.Context(), social.BrowserArgs{Platform: "demo", Action: "close", Grant: grant})
	if closed.Data["closed"] != true || f.clicks.Load() != 0 {
		t.Fatal("close changed submission", closed.Code)
	}
	if _, err = os.Stat(copies[0]); !os.IsNotExist(err) {
		t.Fatal("snapshot outlived grant", err)
	}
}
