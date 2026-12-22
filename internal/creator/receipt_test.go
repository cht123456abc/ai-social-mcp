package creator

import (
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"testing"
	"time"
)

var china = time.FixedZone("CST", 8*3600)

func TestAmbiguousPriorPost(t *testing.T) {
	now := time.Date(2026, 12, 22, 15, 3, 45, 0, china)
	in := publication.Post{Title: "合成素材", Content: "正文"}
	for _, tc := range []struct {
		name string
		row  post
		want bool
	}{
		{"same_minute", post{Title: "合成素材", Published: "2026-12-22 15:03:01"}, true},
		{"pending", post{Title: "正文", Published: "2026-12-22 15:02", Status: "处理中"}, true},
		{"under_review", post{Title: "合成素材", Published: "2026-12-22 15:02", Status: "审核中"}, true},
		{"unparseable", post{Title: "合成素材 正文", Published: "刚刚"}, true},
		{"older", post{Title: "合成素材", Published: "2026-12-22 15:02"}, false},
		{"unrelated", post{Title: "其他素材"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasAmbiguousPriorPost(in, []post{tc.row}, now); got != tc.want {
				t.Fatalf("ambiguous = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReviewUsesSubmissionTime(t *testing.T) {
	started := time.Date(2026, 12, 22, 15, 3, 45, 0, china)
	for _, tc := range []struct {
		name, version string
		data          map[string]any
		published     time.Time
		want          bool
	}{
		{"v2_same_minute", "2.17.0", map[string]any{"started_at": started.Format(time.RFC3339)}, started, false},
		{"v2_later_minute", "2.17.0", map[string]any{"started_at": started.Format(time.RFC3339)}, started.Add(time.Minute), false},
		{"v2_no_time", "2.17.0", nil, started.Add(time.Minute), false},
		{"v3_no_click", "3.0.0", map[string]any{"started_at": started.Format(time.RFC3339)}, started.Add(time.Minute), false},
		{"v3_before_click_minute", "3.0.0", map[string]any{"started_at": started.Format(time.RFC3339), "sent_at": started.Add(time.Minute).Format(time.RFC3339)}, started, false},
		{"v3_in_click_minute", "3.0.0", map[string]any{"started_at": started.Format(time.RFC3339), "sent_at": started.Add(time.Minute).Format(time.RFC3339)}, started.Add(time.Minute).Truncate(time.Minute), true},
		{"v3_outside_window", "3.0.0", map[string]any{"started_at": started.Format(time.RFC3339), "sent_at": started.Format(time.RFC3339)}, started.Add(26 * time.Minute), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := reviewTimeMatches(social.Result{AdapterVersion: tc.version, Data: tc.data}, tc.published); got != tc.want {
				t.Fatalf("time matches = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAmbiguous(t *testing.T) {
	c := publication.Post{Title: "私密测试", Visibility: "仅自己可见"}
	now := time.Now()
	a := post{ID: "1", Title: c.Title, Published: now.In(china).Format("2006年1月2日 15:04"), Visibility: c.Visibility}
	b := a
	b.ID = "2"
	if match(c, nil, []post{a, b}, now, now) != "" || match(c, []post{a}, []post{a}, now, now) != "" {
		t.Fatal("ambiguous receipt")
	}
	for _, bad := range []post{{Visibility: "公开可见"}, {Visibility: ""}, {Status: "审核中", Visibility: c.Visibility}} {
		bad.Title = a.Title
		bad.Published = a.Published
		bad.ID = "2"
		if match(c, nil, []post{bad}, now, now) != "" {
			t.Fatal("unconfirmed visibility/status")
		}
	}
}
func TestWriteRestrictions(t *testing.T) {
	in := VideoPost{Title: "样片", Video: "sample.mp4", Visibility: "仅自己可见"}
	if (Site{}).ValidatePost(in) == nil || (Site{Private: true}).ValidatePost(in) != nil {
		t.Fatal("visibility")
	}
	in.Video = "sample.mov"
	if (Site{Private: true}).ValidatePost(in) == nil {
		t.Fatal("non-MP4")
	}
}

func TestValidVideoMultilineHashtags(t *testing.T) {
	in := VideoPost{
		Title: "Sign4 手写签名演示 ✨", Content: "第一段正文\n\n第二段体验 ✨🎉\n\n#手写签名 #签名小程序",
		Video: "/tmp/demo.mp4", Visibility: "公开可见",
	}
	if (Site{}).ValidatePost(in) != nil || (Site{Private: true}).ValidatePost(in) != nil {
		t.Fatal("expected multiline + emoji + inline hashtags content to be valid")
	}
	in.Title = "第一行\n第二行"
	if (Site{Private: true}).ValidatePost(in) == nil {
		t.Fatal("expected multiline title to be rejected")
	}
}

func TestMatchCollapsedMultilineAndReceiptState(t *testing.T) {
	now := time.Now()
	pub := now.In(china).Format("2006年1月2日 15:04")
	c := publication.Post{
		Title: "Sign4 演示", Visibility: "公开可见",
		Content: "第一段\n\n第二段 ✨\n\n#手写签名 #签名小程序",
	}
	pendingRow := post{
		ID:     "pending_123",
		Title:  "第一段 第二段 ✨ #手写签名 #签名小程序",
		Status: "处理中",
	}
	if got := match(c, nil, []post{pendingRow}, now, now); got != "" {
		t.Fatalf("pending row must not verify receipt: %q", got)
	}
	if st := receiptState(c, nil, []post{pendingRow}); st != "pending" {
		t.Fatalf("expected pending state, got %q", st)
	}
	reviewRow := post{
		ID:         "local_456",
		Title:      "第一段 第二段 ✨ #手写签名 #签名小程序",
		Published:  pub,
		Visibility: "公开可见",
		Status:     "审核中",
	}
	if st := receiptState(c, nil, []post{reviewRow}); st != "terminal" {
		t.Fatalf("expected terminal state, got %q", st)
	}
	if st := receiptState(c, nil, nil); st != "missing" {
		t.Fatalf("expected missing state, got %q", st)
	}
	pendingRow.Title = c.Title + " " + pendingRow.Title
	doneRow := post{
		ID: "stable789", Visibility: "公开可见",
		Title:     c.Title + " 第一段 第二段 ✨ #手写签名 #签名小程序",
		Published: pub,
	}
	if got := match(c, nil, []post{doneRow}, now, now); got != "stable789" {
		t.Fatalf("expected collapsed multiline receipt match, got %q", got)
	}
	if got := match(c, []post{pendingRow}, []post{doneRow}, now, now); got != "" {
		t.Fatalf("a same-title baseline row can complete processing and gain an ID: %q", got)
	}
}

func TestParsePublishedFormats(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"2026年03月02日 13:24:52", "2026-03-02 13:24:52"},
		{"2026年3月2日 13:24", "2026-03-02 13:24:00"},
		{"2026-03-02 13:24:52", "2026-03-02 13:24:52"},
		{"2026-03-02 13:24", "2026-03-02 13:24:00"},
	}
	for _, tc := range cases {
		got, err := parsePublished(tc.raw)
		if err != nil {
			t.Fatalf("parsePublished(%q) err=%v", tc.raw, err)
		}
		if got.In(china).Format("2006-01-02 15:04:05") != tc.want {
			t.Fatalf("parsePublished(%q) = %s, want %s", tc.raw, got, tc.want)
		}
	}
	if _, err := parsePublished("invalid"); err == nil {
		t.Fatal("expected error for invalid timestamp")
	}
}

func TestIncompleteReceiptEvidence(t *testing.T) {
	now := time.Now()
	in := publication.Post{Title: "one", Content: "body", Visibility: "公开可见"}
	for _, row := range []post{
		{ID: "one", Title: "one body"},
		{ID: "local_123", Title: "one body", Visibility: "公开可见"},
		{ID: "one", Title: "one", Visibility: "公开可见"},
	} {
		row.Published = now.In(china).Format("2006-01-02 15:04")
		if match(in, nil, []post{row}, now, now) != "" {
			t.Error("incomplete receipt", row)
		}
	}
}
