package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callLegacy(t *testing.T, c *mcp.ClientSession, tool string, fields map[string]any) social.Result {
	t.Helper()
	res, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: fields})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res.StructuredContent)
	var r social.Result
	if err != nil || json.Unmarshal(raw, &r) != nil || r.State == "" {
		t.Fatalf("invalid result: %s", raw)
	}
	return r
}

func TestLegacyMCPContracts(t *testing.T) {
	s, err := social.New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	client := publicationClient(t, s)
	// Valid requests must reach the disconnected session boundary without opening Chrome.
	for _, tc := range []struct {
		platform string
		args     map[string]any
		code     string
	}{
		{"x", map[string]any{"content": strings.Repeat("字", 280)}, "offline"},
		{"x", map[string]any{"content": strings.Repeat("字", 281)}, "invalid_input"},
		{"xiaohongshu", map[string]any{"title": "n", "images": []string{"/a"}, "tags": []string{"#tag"}, "is_ai_generated": true, "is_original": true, "visibility": "仅互关好友可见"}, "offline"},
		{"xiaohongshu", map[string]any{"title": "n", "images": []string{}}, "invalid_input"},
		{"xiaohongshu", map[string]any{"title": "n", "images": slices.Repeat([]string{"/a"}, 18), "visibility": "公开可见"}, "offline"},
		{"xiaohongshu", map[string]any{"title": "n", "images": slices.Repeat([]string{"/a"}, 19)}, "invalid_input"},
		{"xiaohongshu", map[string]any{"title": "n", "video": "/a.mp4"}, "offline"},
		{"xiaohongshu", map[string]any{"title": "n", "images": []string{"/a"}, "video": "/a.mp4"}, "invalid_input"},
		{"douyin", map[string]any{"title": "n", "video": "/a.mp4", "visibility": "仅自己可见", "preflight_only": true}, "offline"},
		{"douyin", map[string]any{"title": "n", "video": "/a.mov", "visibility": "公开可见"}, "invalid_input"},
		{"wechat_channels", map[string]any{"title": "n", "video": "/a.mp4", "visibility": "公开可见", "preflight_only": true}, "offline"},
		{"wechat_channels", map[string]any{"title": "n", "video": "/a.mp4", "visibility": "仅自己可见"}, "invalid_input"},
	} {
		r := callLegacy(t, client, "social_run", map[string]any{"platform": tc.platform, "account": "@owner", "confirm": true, "action": "post.publish", "args": tc.args})
		if r.Code != tc.code || r.Submission != "not_sent" || r.ID != "" {
			t.Errorf("%s: want %s, got %+v", tc.platform, tc.code, r)
		}
	}
}

// The original JSON bytes matter: review uses a compare-and-swap against them.
func TestLegacyLedgerReview(t *testing.T) {
	const home = "https://demo.example/"
	const old = `{"data":{"review_digest":"4788d7d1c49ec2dd3e9fa1f561f90280705744f940c393a3a5ae55fa7f38ed8e","sent_at":"2026-01-01T00:00:00Z"},"adapter_version":"3.12.0","state":"unknown","submission":"unknown","platform":"demo","action":"post.publish","source":"demo-browser","account":"owner","task_id":"legacy"}`
	root := t.TempDir()
	path := filepath.Join(root, "tasks.sqlite")
	d := browser.NewProfile("demo", root, "unused")
	d.Page = testutil.NewRodTarget(t.Context(), home).Page
	s, err := social.New(path, map[string]social.Session{"demo": d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("INSERT INTO tasks(id,result) VALUES('legacy',?)", []byte(old)); err != nil {
		t.Fatal(err)
	}
	owner := "owner"
	identities := 0
	reads := 0
	if err = s.Install([]social.Platform{{Name: "demo", Home: home, Identify: func(context.Context, *rod.Page) social.Result { identities++; return social.DataResult(owner, nil) },
		Review: func(_ context.Context, _ social.View, r social.Result, q map[string]any) string {
			reads++
			if q != nil && len(q) == 0 && r.Data["review_digest"] == social.Digest([]string{"n1", "sample", "公开可见"}) {
				return "n1"
			}
			return ""
		}}}); err != nil {
		t.Fatal(err)
	}
	s.SetRiskGuard(social.NewRiskGuard(social.RiskPolicy{}))
	client := publicationClient(t, s)
	q := map[string]any{"task_id": "legacy"}
	lookup := func() social.Result { return callLegacy(t, client, "social_task", q) }
	if r := lookup(); r.Submission != "unknown" || reads != 0 || identities != 0 || r.Data["review_digest"] != nil {
		t.Fatal(r)
	}
	owner = "other"
	q["verify"] = map[string]any{}
	if r := lookup(); r.Submission != "unknown" || reads != 0 || identities != 1 {
		t.Fatal(r)
	}
	owner = "owner"
	if r := lookup(); r.Submission != "verified" || r.Receipt != "n1" || reads != 1 {
		t.Fatal(r)
	}
	if r := lookup(); r.Submission != "verified" || reads != 1 {
		t.Fatal(r)
	}
	var raw []byte
	if err = db.QueryRow("SELECT result FROM tasks WHERE id='legacy'").Scan(&raw); err != nil || string(raw) != old {
		t.Fatal("original task changed", err)
	}
}

func TestCostCoverage(t *testing.T) {
	for _, name := range []string{"x_text", "x_review", "x_handoff", "xhs_image", "xhs_video", "douyin_video", "wechat_video", "douyin_review", "wechat_review"} {
		if !slices.ContainsFunc(costWorkloads, func(w costWorkload) bool { return w.name == name }) {
			t.Errorf("missing cost workload: %s", name)
		}
	}
	for _, w := range costWorkloads {
		schema := func(p social.Platform) string {
			s, err := social.New(":memory:", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.Install([]social.Platform{p}); err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(s.Discover(w.platform, "post.publish").Data)
			if err != nil || string(raw) == "null" {
				t.Fatal("missing schema", w.name)
			}
			return string(raw)
		}
		for _, p := range platforms.Registry() {
			if p.Name == w.platform && schema(p) != schema((&costPublicationFixture{workload: w}).platform()) {
				t.Errorf("%s: fixture discovery drift", w.name)
			}
		}
	}
}

func TestCostHandoffRejectsEcho(t *testing.T) {
	d := &costHandoff{receipt: costStatus}
	r := d.Control(t.Context(), &social.BrowserWork{Submitted: true}, social.BrowserArgs{Action: "verify", Text: costStatus, URL: "https://x.com/offline/status/" + costStatus}, nil)
	if r.Submission == "verified" {
		t.Fatal("receipt echoed in URL")
	}
}

func TestDiscoveredPostLimits(t *testing.T) {
	s, err := social.New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"douyin", "wechat_channels"} {
		summary, _ := s.Discover(slot, "post.publish").Data["summary"].(string)
		if !strings.Contains(summary, "300") || !strings.Contains(summary, "8000") {
			t.Error("missing byte limits", slot)
		}
		for _, tc := range []struct{ title, body, want string }{
			{strings.Repeat("字", 100), strings.Repeat("a", 8000), "offline"},
			{strings.Repeat("字", 101), "", "invalid_input"},
			{"a\nb", "", "invalid_input"}, {"t", strings.Repeat("a", 8001), "invalid_input"},
		} {
			in := social.RunArgs{Scope: social.Scope{Platform: slot, Account: "owner", Action: "post.publish", Confirm: true}, Args: map[string]any{"title": tc.title, "content": tc.body, "video": "/v.mp4", "visibility": "公开可见"}}
			if r := s.Run(t.Context(), in); r.Code != tc.want {
				t.Errorf("%s: want %s, got %s", slot, tc.want, r.Code)
			}
		}
	}
}
