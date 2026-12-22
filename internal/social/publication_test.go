package social_test

import (
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestPublicationReplaysAcrossProfiles(t *testing.T) {
	root, asset := fixtureAssets(t)
	path := asset("note.jpg", "fixture image")
	original := &fixturePublisher{outcome: "unknown"}
	other := &fixturePublisher{outcome: "verified"}
	const platform, sibling = "xiaohongshu", "xiaohongshu:work"
	const home = "https://www.xiaohongshu.com/"
	s := fixtureService(t, filepath.Join(root, "tasks.sqlite"), root,
		fixturePlatform{slot: platform, home: home, publisher: original, writes: true},
		fixturePlatform{slot: sibling, home: home, publisher: other, writes: true},
	)
	in := fixtureInput(platform, "original", map[string]any{
		"title": "fixture", "images": []any{path}, "content": "one\r\ntwo\rthree", "tags": []any{" #topic"},
	})
	r := s.Run(t.Context(), in)
	if r.Submission != "unknown" || r.ID == "" || r.Action != "post.publish" || original.clicks != 1 {
		t.Fatal(r)
	}

	in.Platform, in.Key = sibling, "replay"
	in.Args["content"], in.Args["tags"], in.Args["visibility"] = "one\ntwo\nthree", []any{"topic"}, "公开可见"
	if got := s.Run(t.Context(), in); got.ID != r.ID || !got.Reused || got.Platform != platform || got.Submission != "unknown" {
		t.Fatal(got)
	}
	in.Args["title"] = "different title"
	for _, key := range []string{"original", "replay"} {
		in.Key = key
		if got := s.Run(t.Context(), in); got.Code != "key_conflict" {
			t.Fatal(key, got)
		}
	}
	if original.clicks != 1 || other.entered != 0 || s.TaskStatus(r.ID).Submission != "unknown" {
		t.Fatal("another publication was attempted or the recorded outcome changed")
	}
}

func TestConcurrentPublicationsShareReservationAndBindBothKeys(t *testing.T) {
	root, asset := fixtureAssets(t)
	path := asset("note.jpg", "fixture image")
	db := filepath.Join(root, "tasks.sqlite")
	const home = "https://www.xiaohongshu.com/"
	slots := []string{"xiaohongshu", "xiaohongshu:work"}
	start := make(chan struct{})
	results := make(chan social.Result, len(slots))
	publishers := make([]*fixturePublisher, len(slots))
	services := make([]*social.Service, len(slots))
	for i, slot := range slots {
		publishers[i] = &fixturePublisher{outcome: "unknown"}
		services[i] = fixtureService(t, db, root, fixturePlatform{slot: slot, home: home, publisher: publishers[i], writes: true})
	}
	for i, slot := range slots {
		in := fixtureInput(slot, slot, map[string]any{"title": "concurrent", "images": []any{path}})
		go func() {
			<-start
			results <- services[i].Run(t.Context(), in)
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.ID == "" || a.ID != b.ID || a.Submission != "unknown" || b.Submission != "unknown" || a.Reused == b.Reused {
		t.Fatal(a, b)
	}
	if publishers[0].clicks+publishers[1].clicks != 1 {
		t.Fatal("independent services did not share one submission")
	}
	for _, key := range slots {
		in := fixtureInput(slots[0], key, map[string]any{"title": "different", "images": []any{path}})
		if got := services[0].Run(t.Context(), in); got.Code != "key_conflict" {
			t.Fatal(key, got)
		}
	}
}

func TestPublicationPreflightFailureReleasesKey(t *testing.T) {
	root, asset := fixtureAssets(t)
	const slot = "xiaohongshu"
	publisher := &fixturePublisher{outcome: "not_sent"}
	s := fixtureService(t, filepath.Join(root, "tasks.sqlite"), root, fixturePlatform{
		slot: slot, home: "https://www.xiaohongshu.com/", publisher: publisher, writes: true,
	})
	in := fixtureInput(slot, "retry", map[string]any{"title": "original", "images": []any{asset("note.jpg", "fixture image")}})
	if got := s.Run(t.Context(), in); got.Code != "fixture_preflight" || got.ID != "" || publisher.clicks != 0 {
		t.Fatal(got)
	}
	publisher.outcome = "verified"
	in.Args["title"] = "updated"
	if got := s.Run(t.Context(), in); got.Submission != "verified" || got.ID == "" || publisher.clicks != 1 {
		t.Fatal(got)
	}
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
