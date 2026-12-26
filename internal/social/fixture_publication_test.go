package social_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
)

type fixturePost struct {
	Title      string   `json:"title"`
	Visibility string   `json:"visibility,omitempty"`
	Video      string   `json:"video,omitempty"`
	Images     []string `json:"images,omitempty"`
}

type fixturePublisher struct {
	outcome         string
	entered, clicks int
}

func (f *fixturePublisher) prepare(ctx context.Context, v social.View, in fixturePost) (social.Intent, social.Result) {
	paths := in.Images
	if in.Video != "" {
		paths = []string{in.Video}
	}
	return publication.Prepare(ctx, v, paths, []string{in.Title, in.Visibility}, in.Video != "", func(_ context.Context, snapshot media.Snapshot, submit social.Submit) social.Result {
		f.entered++
		if f.outcome == "not_sent" {
			return social.Fail("fixture_preflight", "publish_preflight", "")
		}
		copies := snapshot.Files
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
			return social.Verified(v.Account, "fixture-post")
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
	prepare := func(ctx context.Context, v social.View, in fixturePost) (social.Intent, social.Result) {
		return publishers[v.Platform].prepare(ctx, v, in)
	}
	for _, spec := range specs {
		name, profile, _ := strings.Cut(spec.slot, ":")
		session := browser.NewProfile(name, root, "unused")
		session.SetProfileSuffix(profile)
		session.AllowWrites = spec.writes
		session.Page = testutil.NewRodTarget(t.Context(), spec.home).Page
		sessions[spec.slot] = session
		publishers[spec.slot] = spec.publisher
		registrations[name] = social.Platform{
			Name: name, Home: spec.home,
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

func validateFixturePost(p fixturePost) error {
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

func fixtureInput(slot string, args map[string]any) social.RunArgs {
	return social.RunArgs{Scope: social.Scope{Platform: slot, Account: "fixture", Action: "post.publish", Confirm: true}, Args: args}
}
