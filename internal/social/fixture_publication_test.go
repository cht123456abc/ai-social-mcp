package social_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
)

type fixturePublisher struct {
	outcome                string
	entered, clicks, reads int
	review                 func(context.Context, social.View, social.Result, map[string]any) string
}

func (f *fixturePublisher) prepare(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
	return publication.Prepare(ctx, v, in, func(_ context.Context, v social.View, snapshot publication.Post, submit social.Submit) social.Result {
		f.entered++
		if f.outcome == "not_sent" {
			return social.Fail("fixture_preflight", "publish_preflight", "")
		}
		paths := in.Images
		copies := snapshot.Images
		if in.Video != "" {
			paths, copies = []string{in.Video}, []string{snapshot.Video}
		}
		if len(paths) != 1 || len(copies) != 1 || paths[0] == copies[0] || filepath.Base(paths[0]) != filepath.Base(copies[0]) {
			return social.Fail("fixture_snapshot", "publish_preflight", "Expected one separate media snapshot.")
		}
		original, originalErr := os.ReadFile(paths[0])
		prepared, preparedErr := os.ReadFile(copies[0])
		if originalErr != nil || preparedErr != nil || !bytes.Equal(original, prepared) {
			return social.Fail("fixture_snapshot", "publish_preflight", "Snapshot bytes differ from the fixture.")
		}
		if err := submit(func() error { f.clicks++; return nil }); err != nil {
			return social.PageError()
		}
		if f.outcome == "verified" {
			return social.Verified(v.Account, "fixture-"+v.Key)
		}
		if f.outcome == "image-1" {
			return social.Verified(v.Account, "image-1")
		}
		return social.Uncertain("")
	})
}

type fixturePlatform struct {
	slot, home string
	publisher  *fixturePublisher
	writes     bool
}

func fixtureService(t *testing.T, db, root string, specs ...fixturePlatform) *social.Service {
	t.Helper()
	sessions := make(map[string]social.Session)
	registrations := make(map[string]social.Platform)
	publishers := make(map[string]*fixturePublisher)
	prepare := func(ctx context.Context, v social.View, in publication.Post) (social.Intent, social.Result) {
		return publishers[v.Platform].prepare(ctx, v, in)
	}
	review := func(ctx context.Context, v social.View, old social.Result, q map[string]any) string {
		f := publishers[v.Platform]
		if f.review == nil {
			return ""
		}
		f.reads++
		return f.review(ctx, v, old, q)
	}
	for _, spec := range specs {
		name, profile, _ := strings.Cut(spec.slot, ":")
		session := browser.NewProfile(name, root, "unused")
		session.SetProfileSuffix(profile)
		session.SourceName = name + "-rod"
		if name == "xiaohongshu" {
			session.SourceName = "xhs-rod"
		}
		session.AllowWrites = spec.writes
		session.Page = testutil.NewRodTarget(t.Context(), spec.home).Page
		sessions[spec.slot] = session
		publishers[spec.slot] = spec.publisher
		registrations[name] = social.Platform{
			Name: name, Home: spec.home, Review: review,
			Identify:     func(context.Context, *rod.Page) social.Result { return social.DataResult("fixture", nil) },
			Capabilities: []social.Capability{social.Write("post.publish", "Fixture publication.", validateFixturePost, prepare)},
		}
	}
	var platforms []social.Platform
	for _, p := range registrations {
		platforms = append(platforms, p)
	}
	s, err := social.New(db, sessions)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	s.SetRiskGuard(social.NewRiskGuard(social.RiskPolicy{}))
	if err := s.Install(platforms); err != nil {
		t.Fatal(err)
	}
	return s
}

func validateFixturePost(p publication.Post) error {
	if (p.Video != "") == (len(p.Images) != 0) {
		return os.ErrInvalid
	}
	return nil
}

func fixtureAssets(t *testing.T) (string, func(string, string) string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	return root, func(name, data string) string {
		t.Helper()
		path := filepath.Join(root, "media", name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
}

func fixtureInput(slot, key string, args map[string]any) social.RunArgs {
	return social.RunArgs{Scope: social.Scope{Platform: slot, Account: "fixture", Action: "post.publish", Key: key, Confirm: true}, Args: args}
}
