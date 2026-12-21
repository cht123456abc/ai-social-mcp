package social_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type uncertainPublisher struct{ *baselineDriver }

func (uncertainPublisher) Legacy() social.Legacy { return nil }

func (p uncertainPublisher) Publish(ctx context.Context, c social.Command) social.Result {
	if c.Submit(ctx, func() error { p.writes++; return nil }) != nil {
		return social.PageError()
	}
	return social.Uncertain("")
}

func (p uncertainPublisher) Release() { p.normalizer.(social.Session).Release() }

func (p uncertainPublisher) Prepare(ctx context.Context, c social.Command) social.Result {
	// The normalizer belongs to the actual session, so acquire its lock but
	// deliberately never open a real page.
	p.normalizer.(interface{ Acquire(time.Duration) }).Acquire(0)
	return social.DataResult("fixture", nil)
}

// Substitute this seed for TestLedgerV216/seed and run both remaining phases
// with the unmodified v2.16.0 test binary, against the same SQLite file.
func TestNewPublicationSeed(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	db := filepath.Join(dir, "v216-fixture", "tasks.sqlite")
	if err := os.Mkdir(filepath.Dir(db), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(root, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "media", "video.mp4")
	if err = os.WriteFile(path, []byte("synthetic video"), 0600); err != nil {
		t.Fatal(err)
	}
	d := uncertainPublisher{&baselineDriver{normalizer: douyin.New(root, "unused", false).(normalizer)}}
	s, err := social.New(db, map[string]social.Session{"douyin:work": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]social.Platform{douyin.Platform()}); err != nil {
		t.Fatal(err)
	}
	in := social.RunArgs{Scope: social.Scope{Platform: "douyin:work", Action: "post.publish", Account: "fixture", Key: "video", Confirm: true}, Args: map[string]any{"title": "离线视频", "video": path, "visibility": "仅自己可见"}}
	r := s.Run(t.Context(), in)
	if r.Submission != "unknown" || r.ID != videoID || r.Action != "post.publish" || d.writes != 1 {
		t.Fatal(r)
	}
	checkFrozen(t, db, videoID, videoIntent, videoID)
}

func TestNewPublicationReadOnly(t *testing.T) {
	for _, p := range []struct {
		def  social.Platform
		open func(string, string, bool) social.Session
	}{
		{douyin.Platform(), douyin.New}, {xiaohongshu.Platform(), xiaohongshu.New},
	} {
		root := t.TempDir()
		name := p.def.Name
		s, err := social.New(filepath.Join(root, "tasks.sqlite"), map[string]social.Session{name: p.open(root, "invalid-chrome", false)})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.Install([]social.Platform{p.def}); err != nil {
			t.Fatal(err)
		}
		in := social.RunArgs{Scope: social.Scope{Platform: name, Action: "post.publish", Account: "fixture", Key: "video", Confirm: true}, Args: map[string]any{"title": "demo", "video": "fake.mp4", "visibility": "仅自己可见"}}
		if r := s.Run(t.Context(), in); r.Code != "permission" || r.ID != "" {
			t.Fatal(name, r)
		}
		in.Args["unrecognized"] = true
		if r := s.Run(t.Context(), in); r.Code != "invalid_input" {
			t.Fatal(r)
		}
		in.Confirm = false
		if r := s.Run(t.Context(), in); r.Code != "confirmation_required" {
			t.Fatal(r)
		}
	}
}

func TestPublicImageSeed(t *testing.T) {
	db, d, c := publicImageFixture(t)
	s, err := social.New(db, map[string]social.Session{"xiaohongshu": uncertainPublisher{d}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]social.Platform{xiaohongshu.Platform()}); err != nil {
		t.Fatal(err)
	}
	got := s.Run(t.Context(), social.RunArgs{Scope: social.Scope{Platform: c.Platform, Account: c.Account, Confirm: true, Key: "original", Action: "post.publish"}, Args: map[string]any{"title": c.Media.Title, "images": []any{c.Images[0]}, "visibility": c.Visibility}})
	if got.Submission != "unknown" || got.ID == "" || d.writes != 1 {
		t.Fatal(got, d.writes)
	}
}

func (uncertainPublisher) WritesEnabled() bool { return true }

func TestImageSpellingCandidate(t *testing.T) {
	db, d, c := publicImageFixture(t)
	spelling(&c)
	s, err := social.New(db, map[string]social.Session{c.Platform: uncertainPublisher{d}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install([]social.Platform{xiaohongshu.Platform()}); err != nil {
		t.Fatal(err)
	}
	checkSpelling(t, s.Invoke(t.Context(), c), d)
}
