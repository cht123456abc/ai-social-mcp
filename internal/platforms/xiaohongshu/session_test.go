package xiaohongshu

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestPublishMatching(t *testing.T) {
	c := social.Command{Scope: social.Scope{Account: fixtureAccount}, Op: "publish_with_video", Media: social.Video{Title: "title"}}
	n := feed{ID: "new", NoteCard: noteCard{Type: "video", DisplayTitle: "title", User: xhsUser{UserID: fixtureAccount}}}
	one := []feed{n}
	if newPostID(nil, one, c) != "new" || newPostID(one, one, c) != "" {
		t.Fatal("existing note")
	}
	n.ID = "other"
	if newPostID(nil, append(one, n), c) != "" {
		t.Fatal("ambiguous")
	}
	n.NoteCard.User.UserID = "another"
	if newPostID(nil, []feed{n}, c) != "" {
		t.Fatal("wrong author")
	}
}
func TestRodRestrictions(t *testing.T) {
	c := social.Command{Scope: social.Scope{Platform: "xiaohongshu", Account: fixtureAccount, Confirm: true, Key: "v"},
		Op: "publish_with_video", Media: social.Video{Video: "fixture://sample.mp4", Title: "视频"}}
	d := newRodSession(t.TempDir(), "/not-a-browser", false)
	s := actionService(t, d)
	if r := s.Invoke(t.Context(), c); r.Code != "permission" || r.Next != "user" {
		t.Fatal(r)
	}
	dir := filepath.Join(d.Root, "media")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(d.Root, "test.mp4")
	if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	shortcut := filepath.Join(dir, "link.mp4")
	if err := os.Symlink(file, shortcut); err != nil {
		t.Fatal(err)
	}
	if d.asset(shortcut) || d.asset(file) {
		t.Fatal("allowed outside root")
	}
}

func actionService(t *testing.T, d social.Session) *social.Service {
	t.Helper()
	s, err := social.New(filepath.Join(t.TempDir(), "test.sqlite"), map[string]social.Session{"xiaohongshu": d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Install([]social.Platform{Platform()}); err != nil {
		t.Fatal(err)
	}
	return s
}

const fixtureAccount = "test-xhs"

func TestHistoricalProfilePath(t *testing.T) {
	d := newRodSession(t.TempDir(), "unused", false)
	if d.Profile != "xhs-profile" || d.writes || d.Browser != nil {
		t.Fatal("default profile changed")
	}
	d.SetProfile("work")
	if d.Profile != "xhs-profile-work" || d.Source() != "xhs-rod" {
		t.Fatal("alias or source changed")
	}
}
