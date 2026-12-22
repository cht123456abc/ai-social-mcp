package social_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

type ledgerPublisher struct {
	baselineDriver
	outcome string
	entered int
	clicks  int
}

func (*ledgerPublisher) WritesEnabled() bool   { return true }
func (*ledgerPublisher) Legacy() social.Legacy { return nil }

func (p *ledgerPublisher) Prepare(context.Context, social.Command) social.Result {
	p.normalizer.(interface{ Acquire(time.Duration) }).Acquire(0)
	return social.DataResult("fixture", nil)
}

func (p *ledgerPublisher) Release() { p.normalizer.(social.Session).Release() }

func (p *ledgerPublisher) Publish(ctx context.Context, c social.Command) social.Result {
	p.entered++
	if p.outcome == "not_sent" {
		return social.Fail("fixture_preflight", "publish_preflight", "")
	}
	if err := c.Submit(ctx, func() error { p.clicks++; return nil }); err != nil {
		return social.PageError()
	}
	if p.outcome == "verified" {
		return social.Receipt(c, "fixture-"+c.Key, "verified")
	}
	return social.Uncertain("")
}

// Each phase runs in a fresh process. Both builds use the existing SQLite file,
// actual platform normalizers, and the one-shot submission grant.
func TestLedgerV217History(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	path := filepath.Join(dir, "v217.sqlite")
	root := t.TempDir()
	p := &baselineDriver{normalizer: xiaohongshu.New(root, "unused", false).(normalizer)}
	s, err := social.New(path, map[string]social.Session{"xiaohongshu": p})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := social.Command{
		Scope: social.Scope{Platform: "xiaohongshu", Account: "fixture", Action: "delete", Key: "delete", Confirm: true},
		Op:    "delete_post", Feed: "0123456789abcdef01234567", Patch: &social.Edit{Title: "原题"},
	}
	checkInvocation(t, s, c, deleteID, "unknown", false)
	if p.writes != 1 {
		t.Fatalf("historical delete attempts=%d, want 1", p.writes)
	}
	checkFrozen(t, path, deleteID, deleteIntent, deleteGuard)
}

func TestLedgerV217(t *testing.T) {
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	dbPath := filepath.Join(dir, "v217.sqlite")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	asset := func(name, content string) string {
		t.Helper()
		path := filepath.Join(root, "media", name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Fixed task IDs observed on v2.17.0 with these synthetic inputs.
	fixtures := []struct {
		slot, key, op, state, id string
		args                     map[string]any
		open                     func(string, string, bool) social.Session
	}{
		{"xiaohongshu", "image", "publish_content", "verified", "6c81bc5f1da142fed4cc0c83234f5af61b5ba0778c3d8436084b6242185e3328", map[string]any{
			"title": "账本图片", "images": []any{asset("image.jpg", "fixture image")},
			"content": "line\nnext", "tags": []any{"topic"},
		}, xiaohongshu.New},
		{"xiaohongshu:video", "xhs-video", "publish_with_video", "verified", "15c5d0ab892996b991aad7281c9a7fe478975f9f351a553772e0b1eba941ee58", map[string]any{
			"title": "账本小红书视频", "video": asset("xhs.mp4", "fixture xhs video"),
		}, xiaohongshu.New},
		{"douyin:work", "dy-video", "publish_with_video", "unknown", "083a34a651ba6ebf56ba143928b272cd9a4b756c05bd5452f36bae91b7322d59", map[string]any{
			"title": "账本抖音视频", "video": asset("dy.mp4", "fixture dy video"), "visibility": "仅自己可见",
		}, douyin.New},
		{"wechat_channels", "wx-video", "publish_with_video", "not_sent", "d4043a08dca606538fd2b0dd89bb2c7364eabdf8c2b1f18de46dfdbf6a17dfc4", map[string]any{
			"title": "账本视频号视频", "video": asset("wx.mp4", "fixture wx video"), "visibility": "公开可见",
		}, wechat_channels.New},
	}
	run := func(t *testing.T, phase string) {
		t.Helper()
		if _, err := os.Stat(dbPath); err != nil {
			t.Fatal("open seeded ledger:", err)
		}
		publishers := make(map[string]*ledgerPublisher)
		sessions := make(map[string]social.Session)
		for _, f := range fixtures {
			p := &ledgerPublisher{baselineDriver: baselineDriver{normalizer: f.open(root, "unused", false).(normalizer)}, outcome: f.state}
			if phase != "seed" {
				p.outcome = "verified"
			}
			publishers[f.slot], sessions[f.slot] = p, p
		}
		s, err := social.New(dbPath, sessions)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		s.SetRiskGuard(social.NewRiskGuard(social.RiskPolicy{}))
		if err := s.Install([]social.Platform{xiaohongshu.Platform(), douyin.Platform(), wechat_channels.Platform()}); err != nil {
			t.Fatal(err)
		}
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
		"SELECT count(*) FROM tasks WHERE intent NOT LIKE 'alias:%'": wantTasks,
		"SELECT count(*) FROM pending_guards":                        2,
	} {
		var count int
		if err := db.QueryRow(query).Scan(&count); err != nil || count != want {
			t.Errorf("%s: count=%d want=%d err=%v", query, count, want, err)
		}
	}
}
