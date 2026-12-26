package xiaohongshu

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestPublishMatching(t *testing.T) {
	c := Post{Account: fixtureAccount, Video: "sample.mp4", Title: "title"}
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
	in := publishRequest(map[string]any{"title": "视频", "video": "sample.mp4"})
	if r := s.Run(t.Context(), in); r.Code != "permission" || r.Submission != "not_sent" || r.ID != "" {
		t.Fatal(r)
	}
}

func fixtureSession(root, chrome string, writes bool) *browser.Session {
	d := browser.NewProfile("xiaohongshu", root, chrome)
	d.AllowWrites = writes
	return d
}

func publishRequest(args map[string]any) social.RunArgs {
	return social.RunArgs{
		Scope: social.Scope{Platform: "xiaohongshu", Action: "post.publish", Account: fixtureAccount, Confirm: true},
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

func TestLegacyManagedNoteEvidence(t *testing.T) {
	rows := map[string]managedNote{"n1": {ID: "n1", Title: "sample", Visibility: "公开可见"}}
	if id, state := matchManaged(rows, "4788d7d1c49ec2dd3e9fa1f561f90280705744f940c393a3a5ae55fa7f38ed8e"); id != "n1" || state != "verified" {
		t.Fatal("legacy note proof no longer matches", id, state)
	}
}

func TestPlatformPostBoundaries(t *testing.T) {
	for _, count := range []int{0, 1, 18, 19} {
		in := Post{Title: "note", Images: slices.Repeat([]string{"/image"}, count)}
		if (validatePost(in) == nil) != (count > 0 && count <= 18) {
			t.Fatalf("unexpected image limit at %d", count)
		}
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "image")
	if err = os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	in := Post{Title: "note", Content: "a\r\nb\rc", Images: []string{path}, Tags: []string{" ##one ", "#two"}, AI: true, Original: true}
	plan, r := prepare(t.Context(), social.View{Root: root, Account: "owner"}, in)
	if r.Code != "" {
		t.Fatal(r)
	}
	defer plan.Cleanup()
	if !slices.Equal(plan.Values, []string{"note", "a\nb\nc", "公开可见", "one", "two"}) || len(plan.Files) != 1 || plan.Files[0] == path || in.Tags[0] != " ##one " || in.Images[0] != path {
		t.Fatal("authorization values or originals changed", plan.Values)
	}
}
