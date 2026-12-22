package social_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewPublicationSeed(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	db := filepath.Join(dir, "v216-fixture", "tasks.sqlite")
	if err := os.Mkdir(filepath.Dir(db), 0700); err != nil {
		t.Fatal(err)
	}
	root, asset := fixtureAssets(t)
	p := &fixturePublisher{outcome: "unknown"}
	slot := "douyin:work"
	s := fixtureService(t, db, root, fixturePlatform{
		slot: slot, home: "https://creator.douyin.com/", publisher: p, writes: true,
	})
	in := fixtureInput(slot, "video", map[string]any{"title": "离线视频", "video": asset("video.mp4", "synthetic video"), "visibility": "仅自己可见"})
	r := s.Run(t.Context(), in)
	if r.Submission != "unknown" || r.ID != videoID || r.Action != "post.publish" || p.clicks != 1 {
		t.Fatal(r)
	}
	checkFrozen(t, db, videoID, videoIntent, videoID)
}

func TestNewPublicationReadOnly(t *testing.T) {
	for _, platform := range []fixturePlatform{
		{slot: "douyin", home: "https://creator.douyin.com/", publisher: &fixturePublisher{}},
		{slot: "xiaohongshu", home: "https://www.xiaohongshu.com/", publisher: &fixturePublisher{}},
	} {
		t.Run(platform.slot, func(t *testing.T) {
			root, _ := fixtureAssets(t)
			s := fixtureService(t, filepath.Join(root, "tasks.sqlite"), root, platform)
			in := fixtureInput(platform.slot, "video", map[string]any{"title": "demo", "video": "fake.mp4", "visibility": "仅自己可见"})
			if r := s.Run(t.Context(), in); r.Code != "permission" || r.ID != "" {
				t.Fatal(platform.slot, r)
			}
			in.Args["unrecognized"] = true
			if r := s.Run(t.Context(), in); r.Code != "invalid_input" {
				t.Fatal(r)
			}
			in.Confirm = false
			if r := s.Run(t.Context(), in); r.Code != "confirmation_required" {
				t.Fatal(r)
			}
			if platform.publisher.entered != 0 || platform.publisher.clicks != 0 {
				t.Fatal("read-only publication reached the submit fixture")
			}
		})
	}
}
