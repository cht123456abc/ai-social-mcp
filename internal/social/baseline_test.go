package social_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Use the actual media normalizers, without exposing a browser or submission
// path to the fixture. Creator upload copies live under t.TempDir.
type normalizer interface {
	Source() string
	Fingerprint(context.Context, *social.Command) error
}

type baselineDriver struct {
	normalizer
	writes, reads int
}

func (d *baselineDriver) Legacy() social.Legacy {
	return social.Legacy{"publish_with_video": d.Perform, "publish_content": d.Perform, "delete_post": d.Perform}
}
func (*baselineDriver) Close()   {}
func (*baselineDriver) Release() {}
func (*baselineDriver) Prepare(context.Context, social.Command) social.Result {
	return social.DataResult("fixture", nil)
}
func (d *baselineDriver) Perform(_ context.Context, c social.Command) social.Result {
	d.writes++
	if c.Op == "publish_content" {
		return social.Receipt(c, "image-1", "verified")
	}
	return social.Uncertain("")
}
func (d *baselineDriver) Review(_ context.Context, id string, q social.PublicationReview) string {
	d.reads++
	if id == videoID && q.Title == "离线视频" {
		return "video-1"
	}
	return ""
}

// Frozen from 59ee35a. Never regenerate these from the implementation under test.
const (
	videoID      = "73bba51b02171ead87d793381daf30786a28146affbf4b3a727ab8e6b54f64cf"
	imageID      = "d1a681659e4bcca677b34f994f53cd8108b00fae4f0ee7ccd9ef2b6f704cd5c3"
	deleteID     = "21077bfa0faafb8c5a6c3bfbf2c90c0c065c85801404f41a4d88f56196c29ff2"
	deleteGuard  = "9e2732bf0e2fb0f96bfa2bfc7f58caec4870533c50d9c8a92ec04d8d5127a68c"
	deleteIntent = "cdec680a0983848f45c589de1e86d22a79e2720458f76499ed340daca66588a2"
	videoIntent  = "318a9f4fd3a9519ad76ce4d7e36ff0a45c78cb19cbf7be3aaae0c1e0ed79a879"
)

func TestLegacyActionsV216(t *testing.T) {
	for group, actions := range map[string]map[string]string{
		"account":       {"status": "check_login_status", "qr": "get_login_qrcode", "me": "get_my_profile", "release": "release_session", "cdp": "browser_cdp"},
		"posts":         {"list": "list_feeds", "detail": "get_feed_detail", "delete": "delete_post"},
		"interact":      {"like": "like_feed", "favorite": "favorite_feed", "comment": "post_comment_to_feed", "reply": "reply_comment_in_feed"},
		"notifications": {"list": "list_notifications", "unread": "get_unread_count"},
		"analytics":     {"creator": "get_creator_stats", "note": "get_note_stats"},
		"browser":       {"open": "browser_open", "snapshot": "browser_snapshot", "screenshot": "browser_screenshot", "act": "browser_act", "wait": "browser_wait", "close": "browser_close"},
	} {
		for action, want := range actions {
			if got := social.Action(group, action); got != want {
				t.Errorf("%s.%s = %q, want %q", group, action, got, want)
			}
		}
	}
}

// For a cross-build run, point AI_SOCIAL_TEST_LEDGER_DIR at the same fresh
// temporary directory and run -count=1 -run '^TestLedgerV216$/^seed$' on
// v2.16.0, then candidate on the new build and rollback on v2.16.0.
func TestLedgerV216(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	dbPath := filepath.Join(dir, "v216-fixture", "tasks.sqlite")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	asset := func(name, data string) string {
		path := filepath.Join(root, "media", name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	video := social.Command{
		Scope:   social.Scope{Platform: "douyin:work", Account: "fixture", Key: "video", Confirm: true},
		Op:      "publish_with_video",
		Options: social.Options{Visibility: "仅自己可见"},
		Media:   social.Video{Platform: "douyin:work", Account: "fixture", Key: "video", Title: "离线视频", Video: asset("original.mp4", "synthetic video")},
	}
	image := social.Command{
		Scope:   social.Scope{Platform: "xiaohongshu", Account: "fixture", Key: "image", Confirm: true},
		Op:      "publish_content",
		Options: social.Options{Visibility: "仅自己可见", Images: []string{asset("a.jpg", "synthetic image")}},
		Media:   social.Video{Platform: "xiaohongshu", Account: "fixture", Key: "image", Title: "离线图片", Tags: []string{"测试"}},
	}
	del := social.Command{
		Scope: social.Scope{Platform: "xiaohongshu", Account: "fixture", Action: "delete", Key: "delete", Confirm: true},
		Op:    social.Action("posts", "delete"),
		Feed:  "0123456789abcdef01234567",
		Patch: &social.Edit{Title: "原题"},
	}
	open := func(t *testing.T) (*social.Service, *baselineDriver, *baselineDriver) {
		t.Helper()
		dy := &baselineDriver{normalizer: douyin.New(root, "unused", false).(normalizer)}
		xhs := &baselineDriver{normalizer: xiaohongshu.New(root, "unused", false).(normalizer)}
		s, err := social.New(dbPath, map[string]social.Session{"douyin:work": dy, "xiaohongshu": xhs})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		})
		return s, dy, xhs
	}
	t.Run("seed", func(t *testing.T) {
		if err := os.Mkdir(filepath.Dir(dbPath), 0700); err != nil {
			t.Fatal(err)
		}
		s, dy, _ := open(t)

		checkInvocation(t, s, video, videoID, "unknown", false)
		if dy.writes != 1 {
			t.Fatal("expected one simulated upload")
		}

		checkFrozen(t, dbPath, videoID, videoIntent, videoID)
	})
	t.Run("candidate", func(t *testing.T) {
		s, dy, xhs := open(t)

		old := s.CheckTask(t.Context(), social.Task{ID: videoID})
		start, ok := old.Data["started_at"].(string)
		if !ok || old.Action != "publish_with_video" || old.Source != "douyin-rod" || old.Submission != "unknown" || old.Next != "verify_first" || dy.reads != 0 {
			t.Fatalf("legacy lookup: %+v", old)
		}
		video.Media.Video = asset("renamed.mp4", "synthetic video")
		video.Key, video.Media.Key = "retry", "retry"
		checkInvocation(t, s, video, videoID, "unknown", true)
		q := social.PublicationReview{Title: video.Media.Title, Video: video.Media.Video, Visibility: video.Visibility, Published: start}
		got := s.CheckTask(t.Context(), social.Task{ID: videoID, Verify: &q})
		if got.Receipt != "video-1" || got.Submission != "verified" || dy.reads != 1 || dy.writes != 0 {
			t.Fatalf("review: %+v", got)
		}
		checkInvocation(t, s, image, imageID, "verified", false)
		checkInvocation(t, s, del, deleteID, "unknown", false)
		if xhs.writes != 2 {
			t.Fatal("expected two simulated writes")
		}

		checkFrozen(t, dbPath, videoID, videoIntent, videoID)
		checkFrozen(t, dbPath, deleteID, deleteIntent, deleteGuard)
	})
	t.Run("rollback", func(t *testing.T) {
		s, dy, xhs := open(t)

		if r := s.TaskStatus(videoID); r.Receipt != "video-1" || r.Submission != "verified" {
			t.Fatal(r)
		}
		checkInvocation(t, s, video, videoID, "verified", true)
		image.Images = []string{asset("renamed.jpg", "synthetic image")}
		image.Key, image.Media.Key = "retry", "retry"
		checkInvocation(t, s, image, imageID, "verified", true)
		image.Key, image.Media.Key = "image", "image"
		image.Media.Title = "不同意图"
		if r := s.Invoke(t.Context(), image); r.Code != "key_conflict" {
			t.Fatal(r)
		}
		del.Key, del.Patch.Title = "retry", "新题"
		checkInvocation(t, s, del, deleteID, "unknown", true)
		if dy.writes+xhs.writes+dy.reads+xhs.reads != 0 {
			t.Fatal("rollback repeated an operation")
		}

		checkFrozen(t, dbPath, videoID, videoIntent, videoID)
		checkFrozen(t, dbPath, deleteID, deleteIntent, deleteGuard)
	})
}

func checkInvocation(t *testing.T, s *social.Service, c social.Command, id, submission string, reused bool) {
	t.Helper()
	r := s.Invoke(t.Context(), c)
	if r.ID != id || r.Submission != submission || r.Reused != reused || r.Action != c.Op || r.Platform != c.Platform {
		t.Fatalf("%s: %+v", c.Op, r)
	}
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
