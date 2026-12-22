package social_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// Every phase runs in a fresh process using the same SQLite ledger. The
// candidate simulates only the platform click and uses the normal preparation,
// media snapshot, identity and submit reservation.
func TestLedgerV217(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	dbPath := filepath.Join(dir, "v217.sqlite")
	root, asset := fixtureAssets(t)
	// Fixed task IDs observed on v2.17.0 with these synthetic inputs.
	fixtures := []struct {
		slot, key, op, state, id string
		args                     map[string]any
		home                     string
	}{
		{"xiaohongshu", "image", "publish_content", "verified", "6c81bc5f1da142fed4cc0c83234f5af61b5ba0778c3d8436084b6242185e3328", map[string]any{
			"title": "账本图片", "images": []any{asset("image.jpg", "fixture image")},
			"content": "line\nnext", "tags": []any{"topic"},
		}, "https://www.xiaohongshu.com/"},
		{"xiaohongshu:video", "xhs-video", "publish_with_video", "verified", "15c5d0ab892996b991aad7281c9a7fe478975f9f351a553772e0b1eba941ee58", map[string]any{
			"title": "账本小红书视频", "video": asset("xhs.mp4", "fixture xhs video"),
		}, "https://www.xiaohongshu.com/"},
		{"douyin:work", "dy-video", "publish_with_video", "unknown", "083a34a651ba6ebf56ba143928b272cd9a4b756c05bd5452f36bae91b7322d59", map[string]any{
			"title": "账本抖音视频", "video": asset("dy.mp4", "fixture dy video"), "visibility": "仅自己可见",
		}, "https://creator.douyin.com/"},
		{"wechat_channels", "wx-video", "publish_with_video", "not_sent", "d4043a08dca606538fd2b0dd89bb2c7364eabdf8c2b1f18de46dfdbf6a17dfc4", map[string]any{
			"title": "账本视频号视频", "video": asset("wx.mp4", "fixture wx video"), "visibility": "公开可见",
		}, "https://channels.weixin.qq.com/"},
	}
	run := func(t *testing.T, phase string) {
		t.Helper()
		if _, err := os.Stat(dbPath); err != nil {
			t.Fatal("open seeded ledger:", err)
		}
		publishers := make(map[string]*fixturePublisher)
		var specs []fixturePlatform
		for _, f := range fixtures {
			p := &fixturePublisher{outcome: f.state}
			if phase != "seed" {
				p.outcome = "verified"
			}
			publishers[f.slot] = p
			specs = append(specs, fixturePlatform{slot: f.slot, home: f.home, publisher: p, writes: true})
		}
		s := fixtureService(t, dbPath, root, specs...)
		for _, f := range fixtures {
			t.Run(f.key, func(t *testing.T) {
				p := publishers[f.slot]
				in := social.RunArgs{
					Scope: social.Scope{Platform: f.slot, Account: "fixture", Action: "post.publish", Key: f.key, Confirm: true},
					Args:  f.args,
				}
				want := f.state
				wantID, receipt := f.id, ""
				reused, entered, clicks := phase != "seed", 0, 0
				if phase == "seed" {
					entered, clicks = 1, 1
					if f.state == "not_sent" {
						wantID, clicks = "", 0
					}
				}
				if phase != "seed" && f.state == "not_sent" {
					want = "verified"
					if phase == "advance" {
						assertLedgerV217Status(t, s, f.id, "", "", "", "")
						reused, entered, clicks = false, 1, 1
					}
				}
				if reused {
					in.Key += "-retry"
					if video, ok := in.Args["video"].(string); ok {
						data, err := os.ReadFile(video)
						if err != nil {
							t.Fatal(err)
						}
						in.Args["video"] = asset(f.key+"-renamed.mp4", string(data))
					} else {
						in.Args["images"] = []any{asset("renamed.jpg", "fixture image")}
						in.Args["content"], in.Args["tags"], in.Args["visibility"] = "line\r\nnext", []any{"#topic"}, "公开可见"
					}
				}
				if want == "verified" {
					receipt = "fixture-" + f.key
				}
				got := s.Run(t.Context(), in)
				if got.ID != wantID || got.Action != "post.publish" || got.Platform != f.slot || got.Submission != want || got.Receipt != receipt || got.Reused != reused || p.entered != entered || p.clicks != clicks {
					t.Fatalf("result=%+v entered=%d clicks=%d; want id=%q submission=%s receipt=%q reused=%v entered=%d clicks=%d", got, p.entered, p.clicks, wantID, want, receipt, reused, entered, clicks)
				}
				if want == "not_sent" {
					if got.Code != "fixture_preflight" {
						t.Fatal(got)
					}
					assertLedgerV217Status(t, s, f.id, "", "", "", "")
					return
				}
				assertLedgerV217Status(t, s, f.id, f.slot, f.op, want, receipt)
				if f.key == "xhs-video" && phase == "advance" {
					in.Platform, in.Key = "xiaohongshu", "cross-profile"
					main := publishers[in.Platform]
					if result := s.Run(t.Context(), in); !result.Reused || result.ID != f.id || main.clicks != 0 {
						t.Fatal("cross-profile replay", result, main.clicks)
					}
				}
				if f.key == "image" && phase == "advance" {
					in.Key = f.key
					in.Args = map[string]any{"title": "switch", "video": asset("switch.mp4", "switch")}
					if result := s.Run(t.Context(), in); result.Code != "key_conflict" || p.clicks != 0 {
						t.Fatal("media-switch upgrade", result, p.clicks)
					}
				}
			})
		}
		assertLedgerV217Status(t, s, deleteID, "xiaohongshu", "delete_post", "unknown", "")
		checkFrozen(t, dbPath, deleteID, deleteIntent, deleteGuard)
		checkLedgerV217Counts(t, dbPath, phase)
	}
	for _, phase := range []string{"seed", "advance", "return"} {
		t.Run(phase, func(t *testing.T) { run(t, phase) })
	}
}

func assertLedgerV217Status(t *testing.T, s *social.Service, id, platform, action, state, receipt string) {
	t.Helper()
	got := s.CheckTask(t.Context(), social.Task{ID: id})
	if state == "" {
		if got.Code != "not_found" {
			t.Fatalf("task %s should be absent: %+v", id, got)
		}
		return
	}
	if got.ID != id || got.Platform != platform || got.Action != action || got.Submission != state || got.Receipt != receipt || got.Reused || (state == "unknown" && got.Next != "verify_first") {
		t.Fatalf("unexpected stored task %s: %+v", id, got)
	}
}

func checkLedgerV217Counts(t *testing.T, path, phase string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wantTasks := 5
	if phase == "seed" {
		wantTasks = 4
	}
	for query, want := range map[string]int{
		"SELECT count(*) FROM tasks WHERE id NOT LIKE 'key:%' AND intent NOT LIKE 'alias:%'": wantTasks,
		"SELECT count(*) FROM pending_guards":                                                2,
	} {
		var count int
		if err := db.QueryRow(query).Scan(&count); err != nil || count != want {
			t.Errorf("%s: count=%d want=%d err=%v", query, count, want, err)
		}
	}
}
