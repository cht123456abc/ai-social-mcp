package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestV3Surface(t *testing.T) {
	root := t.TempDir()
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	a, b := mcp.NewInMemoryTransports()
	ss, err := server(s).Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "surface", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	ls, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range ls.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"social_browser", "social_connect", "social_inspect", "social_run", "social_task"}) {
		t.Errorf("tools: %v", names)
	}
	want := []string{"douyin", "wechat_channels", "xiaohongshu"}
	if got := s.Discover("", "").Data["platforms"].([]string); !slices.Equal(got, want) {
		t.Errorf("platforms %v", got)
	}
	for _, name := range want {
		if r := s.Discover(name, ""); !slices.Equal(r.Capabilities, []string{"post.publish"}) {
			t.Errorf("%s: %v", name, r.Capabilities)
		}
		if r := s.Discover(name, "post.publish"); r.Data["effect"] != "write" {
			t.Error(name, r)
		}
		for _, a := range []string{"post.own.list", "post.list", "post.detail", "account.profile", "post.delete", "post.like", "comment.create", "post.search", "notification.unread"} {
			if r := s.Run(ctx, social.RunArgs{Scope: social.Scope{Platform: name, Action: a}}); r.Code != "unsupported" {
				t.Error(name, a, r.Code)
			}
		}
	}
	if r := s.Run(ctx, social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.publish"}}); r.Code != "unsupported" {
		t.Error(r)
	}
}
