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
	want := []string{"douyin", "wechat_channels", "x", "xiaohongshu"}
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
	if r := s.Run(ctx, social.RunArgs{Scope: social.Scope{Platform: "unregistered", Action: "post.publish"}}); r.Code != "unsupported" {
		t.Error(r)
	}
}

func TestStandingAuthorization(t *testing.T) {
	s, err := social.New(filepath.Join(t.TempDir(), "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	env := mapEnv(map[string]string{"AI_SOCIAL_CONNECTED_WRITES": "*"})
	if !connectedWrites(env, "x") || !connectedWrites(env, "future:work") || connectedWrites(env, "../bad") || connectedWrites(mapEnv(nil), "x") || connectedWrites(mapEnv(map[string]string{"AI_SOCIAL_CONNECTED_WRITES": "x,*"}), "future") {
		t.Fatal("wildcard profile boundary")
	}
	for _, enabled := range []bool{false, true} {
		srv := toolServer{service: s, autoConfirm: enabled}
		for _, test := range []struct {
			run, begin string
			want       bool
		}{
			{`{}`, `{"authorize":{"account":"demo"}}`, enabled},
			{`{"confirm":false}`, `{"authorize":{"confirm":false}}`, false},
		} {
			in := social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.publish"}}
			begin := social.BrowserArgs{Action: "begin", Authorize: &social.Authorization{}}
			srv.defaults(&in, []byte(test.run))
			srv.defaults(&begin, []byte(test.begin))
			if in.Confirm != test.want || begin.Authorize.Confirm != test.want {
				t.Fatal("confirmation default")
			}
		}
		read := social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.list"}}
		srv.defaults(&read, []byte("{}"))
		if read.Confirm {
			t.Fatal("unexpected read confirmation")
		}
	}
}
