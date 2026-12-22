package xiaohongshu

import (
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestPublishMatching(t *testing.T) {
	c := publication.Post{Account: fixtureAccount, Video: "sample.mp4", Title: "title"}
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
	s := actionService(t, fixtureSession(t.TempDir(), "/not-a-browser", false))
	in := publishRequest("video", map[string]any{"title": "视频", "video": "sample.mp4"})
	if r := s.Run(t.Context(), in); r.Code != "permission" || r.Submission != "not_sent" || r.ID != "" {
		t.Fatal(r)
	}
}

func fixtureSession(root, chrome string, writes bool) *browser.ProfileSession {
	d := browser.NewProfile("xiaohongshu", root, chrome)
	d.AllowWrites = writes
	d.SourceName = "xhs-rod"
	return d
}

func publishRequest(key string, args map[string]any) social.RunArgs {
	return social.RunArgs{
		Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Account: fixtureAccount, Key: key, Confirm: true},
		Args:  args,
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
