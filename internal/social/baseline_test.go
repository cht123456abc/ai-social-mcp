package social_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Frozen from 59ee35a. Never regenerate these from the implementation under test.
const (
	videoID      = "73bba51b02171ead87d793381daf30786a28146affbf4b3a727ab8e6b54f64cf"
	imageID      = "d1a681659e4bcca677b34f994f53cd8108b00fae4f0ee7ccd9ef2b6f704cd5c3"
	deleteID     = "21077bfa0faafb8c5a6c3bfbf2c90c0c065c85801404f41a4d88f56196c29ff2"
	deleteGuard  = "9e2732bf0e2fb0f96bfa2bfc7f58caec4870533c50d9c8a92ec04d8d5127a68c"
	deleteIntent = "cdec680a0983848f45c589de1e86d22a79e2720458f76499ed340daca66588a2"
	videoIntent  = "318a9f4fd3a9519ad76ce4d7e36ff0a45c78cb19cbf7be3aaae0c1e0ed79a879"
)

// The archived v2.16.0 process seeds the ledger and later reopens this file.
func TestLedgerV216(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	t.Run("candidate", func(t *testing.T) {
		dbPath := filepath.Join(dir, "v216-fixture", "tasks.sqlite")
		if _, err := os.Stat(dbPath); err != nil {
			t.Fatal(err)
		}
		root, asset := fixtureAssets(t)
		path := asset("renamed.mp4", "synthetic video")
		dy := &fixturePublisher{outcome: "unknown"}
		dy.review = func(ctx context.Context, v social.View, old social.Result, q map[string]any) string {
			if old.ID != videoID || q["title"] != "离线视频" || q["video"] != path || q["published"] != old.Data["started_at"] ||
				q["visibility"] != "仅自己可见" {
				return ""
			}
			hash, err := media.Hash(ctx, v.Root, path, nil)
			if err != nil {
				return ""
			}
			finger := publication.Fingerprint(v, publication.Post{Title: "离线视频", Video: hash, Visibility: "仅自己可见"})
			if finger.ID != old.ID {
				return ""
			}
			return "video-1"
		}
		xhs := &fixturePublisher{outcome: "image-1"}
		s := fixtureService(t, dbPath, root,
			fixturePlatform{slot: "douyin:work", home: "https://creator.douyin.com/", publisher: dy, writes: true},
			fixturePlatform{slot: "xiaohongshu", home: "https://www.xiaohongshu.com/", publisher: xhs, writes: true},
		)
		old := s.CheckTask(t.Context(), social.Task{ID: videoID})
		start, ok := old.Data["started_at"].(string)
		if !ok || old.Action != "publish_with_video" || old.Source != "douyin-rod" || old.Submission != "unknown" || old.Next != "verify_first" || dy.reads != 0 {
			t.Fatalf("legacy lookup: %+v", old)
		}
		video := fixtureInput("douyin:work", "retry", map[string]any{"title": "离线视频", "video": path, "visibility": "仅自己可见"})
		r := s.Run(t.Context(), video)
		if r.ID != videoID || r.Submission != "unknown" || !r.Reused || dy.entered != 0 {
			t.Fatalf("legacy video replay: %+v", r)
		}
		q := map[string]any{"title": "离线视频", "video": path, "visibility": "仅自己可见", "published": start}
		got := s.CheckTask(t.Context(), social.Task{ID: videoID, Verify: q})
		if got.ID != videoID || got.Receipt != "video-1" || got.Submission != "verified" || dy.reads != 1 || dy.clicks != 0 {
			t.Fatalf("review: %+v, reads=%d clicks=%d", got, dy.reads, dy.clicks)
		}
		image := fixtureInput("xiaohongshu", "image", map[string]any{
			"title": "离线图片", "tags": []any{"测试"}, "visibility": "仅自己可见",
			"images": []any{asset("a.jpg", "synthetic image")},
		})
		r = s.Run(t.Context(), image)
		if r.ID != imageID || r.Submission != "verified" || r.Receipt != "image-1" || r.Reused || xhs.clicks != 1 {
			t.Fatalf("new image publication: %+v, clicks=%d", r, xhs.clicks)
		}
		del := s.CheckTask(t.Context(), social.Task{ID: deleteID, Verify: q})
		if del.ID != deleteID || del.Action != "delete_post" || del.Submission != "unknown" || xhs.reads != 0 {
			t.Fatalf("removed operation should remain read-only history: %+v", del)
		}
		checkFrozen(t, dbPath, videoID, videoIntent, videoID)
		checkFrozen(t, dbPath, deleteID, deleteIntent, deleteGuard)
	})
}

// Reviews supplement the original uncertainty. Both the raw task and the
// guard must survive independently of the public task status.
func checkFrozen(t *testing.T, path, id, intent, guard string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var key, fingerprint string
	var raw []byte
	var old social.Result
	err = db.QueryRow("SELECT intent,fingerprint,result FROM tasks JOIN pending_guards ON task_id=id WHERE id=?", id).Scan(&key, &fingerprint, &raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if old.ID != id || old.Submission != "unknown" || key != intent || fingerprint != guard {
		t.Errorf("unexpected history for %s: intent=%s guard=%s task=%s", id, key, fingerprint, raw)
	}
}
