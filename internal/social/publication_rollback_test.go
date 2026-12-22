package social_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func publicImageFixture(t *testing.T) (*social.Service, *fixturePublisher, social.RunArgs) {
	t.Helper()
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	root, asset := fixtureAssets(t)
	p := &fixturePublisher{outcome: "unknown"}
	s := fixtureService(t, filepath.Join(dir, "public.sqlite"), root, fixturePlatform{
		slot: "xiaohongshu", home: "https://www.xiaohongshu.com/", publisher: p, writes: true,
	})
	return s, p, fixtureInput("xiaohongshu", "original", map[string]any{
		"title": "public", "images": []any{asset("example.jpg", "test image")}, "visibility": os.Getenv("AI_SOCIAL_TEST_VISIBILITY"),
	})
}

func TestPublicImageSeed(t *testing.T) {
	s, p, in := publicImageFixture(t)
	got := s.Run(t.Context(), in)
	if got.Submission != "unknown" || got.ID == "" || got.Reused || p.clicks != 1 {
		t.Fatal(got, p.clicks)
	}
}
