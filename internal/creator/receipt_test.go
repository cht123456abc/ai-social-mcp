package creator

import (
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"testing"
	"time"
)

var china = time.FixedZone("CST", 8*3600)

func TestAmbiguous(t *testing.T) {
	c := social.Command{Media: social.Video{Title: "私密测试"}, Options: social.Options{Visibility: "仅自己可见"}}
	now := time.Now()
	a := post{ID: "1", Title: c.Media.Title, Published: now.In(china).Format("2006年1月2日 15:04"), Visibility: c.Visibility}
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
	d := New(Site{Platform: "douyin"}, t.TempDir(), "missing", false)
	c := social.Command{Op: "publish_with_video", Media: social.Video{Video: "sample.mp4"}}
	r := d.Prepare(t.Context(), c)
	d.Release()
	if r.Code != "permission" || validVideo(c, true) {
		t.Fatal(r)
	}
	c.Visibility = "仅自己可见"
	if validVideo(c, false) || !validVideo(c, true) {
		t.Fatal("visibility")
	}
	c.AI = true
	if validVideo(c, true) {
		t.Fatal("ignored option")
	}
}

func TestValidVideoMultilineHashtags(t *testing.T) {
	c := social.Command{
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Title:   "Sign4 手写签名演示 ✨",
			Content: "第一段正文\n\n第二段体验 ✨🎉\n\n#手写签名 #签名小程序",
			Video:   "/tmp/demo.mp4",
		},
	}
	if !validVideo(c, false) || !validVideo(c, true) {
		t.Fatal("expected multiline + emoji + inline hashtags content to be valid")
	}
	c.Media.Tags = []string{"手写签名"}
	if validVideo(c, true) {
		t.Fatal("expected explicit Tags slice to be rejected")
	}
	c.Media.Tags = nil
	c.Media.Title = "第一行\n第二行"
	if validVideo(c, true) {
		t.Fatal("expected multiline title to be rejected")
	}
}

func TestMatchCollapsedMultilineAndReceiptState(t *testing.T) {
	now := time.Now()
	pub := now.In(china).Format("2006年1月2日 15:04")
	c := social.Command{
		Options: social.Options{Visibility: "公开可见"},
		Media: social.Video{
			Title:   "Sign4 演示",
			Content: "第一段\n\n第二段 ✨\n\n#手写签名 #签名小程序",
		},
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
	doneRow := post{
		ID:        "local_789",
		Title:     "第一段 第二段 ✨ #手写签名 #签名小程序",
		Published: pub,
	}
	if got := match(c, nil, []post{doneRow}, now, now); got != "local_789" {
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
