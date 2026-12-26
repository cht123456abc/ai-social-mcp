package app

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/cht123456abc/ai-social-mcp/internal/testutil"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestGenericToolSurface(t *testing.T) {
	for _, registry := range [][]social.Platform{nil, platforms.Registry()} {
		checkToolSurface(t, registry)
	}
}
func checkToolSurface(t *testing.T, registry []social.Platform) {
	root := t.TempDir()
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(registry); err != nil {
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
	var namesFromRegistry []string
	for _, p := range registry {
		namesFromRegistry = append(namesFromRegistry, p.Name)
	}
	slices.Sort(namesFromRegistry)
	if got := s.Discover("", "").Data["platforms"].([]string); !slices.Equal(got, namesFromRegistry) {
		t.Errorf("registered %v, discovered %v", namesFromRegistry, got)
	}
}

func TestV3Surface(t *testing.T) {
	s, err := social.New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	// Preserve the shipped contracts while allowing platform packages to
	// register additional sites and actions without editing core tests.
	for _, name := range []string{"douyin", "wechat_channels", "x", "xiaohongshu"} {
		overview := s.Discover(name, "")
		if !slices.Contains(overview.Capabilities, "post.publish") {
			t.Errorf("%s: %v", name, overview.Capabilities)
		}
		if r := s.Discover(name, "post.publish"); r.Data["effect"] != "write" {
			t.Error(name, r)
		}
		for _, a := range []string{"post.own.list", "post.list", "post.detail", "account.profile", "post.delete", "post.like", "comment.create", "post.search", "notification.unread"} {
			if slices.Contains(overview.Capabilities, a) {
				continue
			}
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
		srv := toolServer{autoConfirm: enabled}
		for _, test := range []struct {
			run, begin string
			want       bool
		}{
			{`{}`, `{"authorize":{"account":"demo"}}`, enabled},
			{`{"confirm":false}`, `{"authorize":{"confirm":false}}`, false},
		} {
			in := social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.publish"}}
			begin := social.BrowserArgs{Action: "begin", Authorize: &social.Authorization{}}
			srv.defaults(s, &in, []byte(test.run))
			srv.defaults(s, &begin, []byte(test.begin))
			if in.Confirm != test.want || begin.Authorize.Confirm != test.want {
				t.Fatal("confirmation default")
			}
		}
		read := social.RunArgs{Scope: social.Scope{Platform: "x", Action: "post.list"}}
		srv.defaults(s, &read, []byte("{}"))
		if read.Confirm {
			t.Fatal("unexpected read confirmation")
		}
	}
}

func TestDiscoveryMatchesValidation(t *testing.T) {
	s, err := social.New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	c := publicationClient(t, s)
	for _, tc := range []struct {
		name     string
		required []string
		fields   int
	}{
		{"x", []string{"content", "id"}, 2},
		{"xiaohongshu", nil, 0},
		{"douyin", []string{"title", "video", "visibility", "published"}, 5},
		{"wechat_channels", []string{"title", "video", "visibility"}, 5},
	} {
		r := callLegacy(t, c, "social_inspect", map[string]any{"platform": tc.name, "action": "post.publish"})
		verify, _ := r.Data["verify"].(map[string]any)
		schema, _ := verify["args"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		if r.Code != "" || r.Data["tool"] != "social_run" || verify["tool"] != "social_task" || verify["note"] == nil || schema["type"] != "object" || len(props) != tc.fields || len(required) != len(tc.required) {
			t.Errorf("%s: missing review contract: %v", tc.name, verify)
			continue
		}
		for _, k := range tc.required {
			if !slices.Contains(required, any(k)) || props[k] == nil {
				t.Errorf("missing %s.%s", tc.name, k)
			}
		}
	}
}

func TestBrowserPolicyDoesNotAuthorizeRun(t *testing.T) {
	s, err := social.New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	c := publicationClient(t, s)
	const slot = "xiaohongshu:work"
	const business = "video.delete"
	overview := callLegacy(t, c, "social_inspect", map[string]any{"platform": slot})
	actions, _ := overview.Data["browser_actions"].([]any)
	if !slices.Contains(overview.Capabilities, "post.publish") || slices.Contains(overview.Capabilities, business) || !slices.Contains(actions, any(business)) || overview.Data["verify"] != nil {
		t.Errorf("overview: %+v", overview)
	}
	r := callLegacy(t, c, "social_inspect", map[string]any{"platform": slot, "action": business})
	auth, _ := r.Data["authorize"].(map[string]any)
	values, _ := auth["values"].([]any)
	if r.Data["tool"] != "social_browser" || r.Data["url"] != overview.Data["write_page"] || r.Data["business"] != business || !slices.Equal(values, []any{"video_id", "title", "published", "owner_id"}) || r.Data["verify"] == nil || r.Data["resume"] == nil {
		t.Errorf("missing browser policy: %+v", r)
	}
	in := social.RunArgs{Scope: social.Scope{Platform: slot, Action: business}}
	toolServer{autoConfirm: true}.defaults(s, &in, []byte("{}"))
	if in.Confirm || s.Run(t.Context(), in).Code != "unsupported" {
		t.Fatal("browser action became a runnable write")
	}
}

func TestLiveDiscoveryRoutes(t *testing.T) {
	p := xiaohongshu.Platform()
	d := browser.NewProfile(p.Name, t.TempDir(), "unused")
	d.Page = testutil.NewRodTarget(t.Context(), p.Home).Page
	p.Identify = func(context.Context, *rod.Page) social.Result { return social.DataResult("owner", nil) }
	s, err := social.New(":memory:", map[string]social.Session{p.Name: d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.SetRiskGuard(social.NewRiskGuard(social.RiskPolicy{}))
	if err = s.Install([]social.Platform{p}); err != nil {
		t.Fatal(err)
	}
	client := publicationClient(t, s)
	for _, action := range []string{"", "post.publish", "video.delete"} {
		args := map[string]any{"platform": p.Name, "action": action}
		static := callLegacy(t, client, "social_inspect", args)
		args["live"] = true
		live := callLegacy(t, client, "social_inspect", args)
		if live.Account != "owner" || live.Data["writes_enabled"] != false || !slices.Equal(live.Capabilities, static.Capabilities) {
			t.Errorf("%s: lost account or capabilities", action)
		}
		for k, v := range static.Data {
			if !reflect.DeepEqual(v, live.Data[k]) {
				t.Errorf("%s: lost %s", action, k)
			}
		}
	}
}
