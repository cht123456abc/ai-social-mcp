package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type connectFixture struct {
	*browser.ProfileSession
	run func(context.Context, string, bool) social.Result
}

func (f *connectFixture) Connect(ctx context.Context, home string, allowReuse bool) social.Result {
	return f.run(ctx, home, allowReuse)
}

func TestConnectMCP(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run("full="+mode, func(t *testing.T) {
			t.Setenv("AI_SOCIAL_FULL_TEXT", mode)
			testConnectMCP(t, mode == "1")
		})
	}
}

func testConnectMCP(t *testing.T, full bool) {
	root := t.TempDir()
	path := filepath.Join(root, "tasks.sqlite")
	var calls atomic.Int32
	entered, finish := make(chan struct{}), make(chan struct{})
	newService := func() *social.Service {
		s, err := social.New(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		s.SetBrowserFactory(func(name string) social.Connector {
			return &connectFixture{browser.NewProfile(name, root, ""), func(ctx context.Context, home string, allowReuse bool) social.Result {
				if home != "https://test.example/" {
					t.Errorf("wrong home %s", home)
				}
				switch name {
				case "demo":
					n := calls.Add(1)
					first := n == 1
					if (n == 2 || n == 4) != allowReuse {
						t.Errorf("first=%v allowReuse=%v", first, allowReuse)
					}
					if n == 3 {
						return social.Fail("cancelled", "connect", "")
					}
					if first {
						close(entered)
						select {
						case <-finish:
						case <-ctx.Done():
						}
					}
				case "inconclusive":
					return social.Success()
				case "cancelled":
					return social.Fail("cancelled", "connect", "")
				case "timeout":
					<-ctx.Done()
				}
				data := map[string]any{"connected": true, "mode": "browser_only"}
				if allowReuse {
					data["reused"] = true
				}
				return social.DataResult("", data)
			}}
		})
		return s
	}
	s, other := newService(), newService()
	a, b := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ss, err := server(s).Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	instructions := client.InitializeResult().Instructions
	for _, rule := range []string{"social_connect", "已知官网免搜索", "不验登", "social_browser"} {
		if !strings.Contains(instructions, rule) {
			t.Fatalf("missing %q in instructions: %s", rule, instructions)
		}
	}
	checkHint := func(want bool) {
		t.Helper()
		list, err := client.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if tool.Name != "social_connect" {
				continue
			}
			var schema struct {
				Properties map[string]*struct{ Description string } `json:"properties"`
				Required   []string                                 `json:"required"`
			}
			rawSchema, _ := json.Marshal(tool.InputSchema)
			if json.Unmarshal(rawSchema, &schema) != nil || len(schema.Properties) != 2 || schema.Properties["url"] == nil || schema.Properties["platform"] == nil || len(schema.Required) != 1 || schema.Required[0] != "platform" {
				t.Fatalf("unexpected connect input: %s", rawSchema)
			}
			if !strings.Contains(schema.Properties["platform"].Description, "小写") || !strings.Contains(schema.Properties["url"].Description, "官方 HTTPS 首页") {
				t.Fatal(string(rawSchema))
			}
			for _, rule := range []string{"适配", "添加", "接入", "已登记只传 platform", "已知官网免搜索", "connected=true", "不验登"} {
				if !strings.Contains(tool.Description, rule) {
					t.Fatalf("missing %q in %s", rule, tool.Description)
				}
			}
			if want && !strings.Contains(tool.Description, "最多列12个") {
				t.Fatal(tool.Description)
			}
			if !full && !want {
				raw, _ := json.Marshal(tool)
				t.Logf("social_connect discovery (no registrations): %d bytes", len(raw))
				if len(raw) > 600 {
					t.Errorf("discovery budget exceeded: %d bytes", len(raw))
				}
			}
			if strings.Contains(tool.Description, "demo") != want || strings.Contains(tool.Description, "test.example") || strings.Contains(tool.Description, "cancelled") || strings.Count(tool.Description, "demo") > 1 {
				t.Fatal(tool.Description)
			}
			return
		}
		t.Fatal("social_connect missing")
	}
	checkHint(false)
	request := func(name, url, action string, relogin bool) social.Result {
		tool := "social_connect"
		args := map[string]any{"platform": name}
		if action != "" {
			tool = "social_account"
			args["action"], args["relogin"] = action, relogin
		}
		if url != "" {
			args["url"] = url
		}
		r, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Error(err)
			return social.Result{}
		}
		data, _ := json.Marshal(r.StructuredContent)
		var out social.Result
		if err := json.Unmarshal(data, &out); err != nil {
			t.Error(err)
		}
		text := r.Content[0].(*mcp.TextContent).Text
		if out.State == "ok" {
			if full {
				if !json.Valid([]byte(text)) || out.Data["elapsed_ms"] == nil || out.Data["elapsed_ms"] != out.Data["active_ms"] || out.Platform != name {
					t.Errorf("missing full receipt: %s", text)
				}
			} else {
				want := "ok connected=true"
				if out.Data["reused"] == true {
					want += " reused=true"
				}
				// Count the two model-facing fields independently of SDK metadata.
				raw, _ := json.Marshal(map[string]any{"content": r.Content, "structuredContent": r.StructuredContent})
				t.Logf("%s: %d bytes", text, len(raw))
				if text != want || len(raw) > 180 || out.Data["connected"] != true || out.Data["active_ms"] != nil {
					t.Errorf("unexpected receipt: %s", raw)
				}
			}
		} else if strings.Contains(text, "connected=true") {
			t.Errorf("false positive %q", text)
		}
		return out
	}
	call := func(name, url string) social.Result { return request(name, url, "", false) }
	inspect := func(s *social.Service, name string) social.Result {
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: name}, Op: social.Inspect})
	}
	for _, p := range []string{"bilibili", "xhs", "demo:work", "../bad", "A"} {
		if r := call(p, "https://test.example"); r.Code != "invalid_input" {
			t.Fatal(r)
		}
	}
	for _, u := range []string{"", "https://localhost", "https://test.example/?private"} {
		if r := call("demo", u); r.Code != "invalid_input" {
			t.Fatal(r)
		}
	}
	done := make(chan social.Result, 1)
	go func() { done <- call("demo", "https://test.example") }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("connect not reached")
	}
	if r := other.Connect(ctx, "demo", "https://test.example/", false); r.Code != "busy" {
		t.Fatal(r)
	}
	if r := inspect(other, "demo"); r.Code == "" {
		t.Fatal("published before confirmation")
	}
	checkHint(false)
	close(finish)
	if r := <-done; r.State != "ok" || r.Data["connected"] != true || calls.Load() != 1 {
		t.Fatal(r)
	}
	for _, service := range []*social.Service{s, other, newService()} {
		if r := inspect(service, "demo"); r.Code != "" || r.Data["mode"] != "browser_only" {
			t.Fatal(r)
		}
	}
	checkHint(true)
	if r := call("demo", "https://different.example"); r.Code != "platform_conflict" || !strings.Contains(r.Advice, "停止并核对") {
		t.Fatal(r)
	}
	if r := request("demo", "", "connect", false); r.State != "ok" || r.Data["reused"] != true {
		t.Fatal(r)
	}
	for _, bad := range []social.Result{request("demo", "", "status", true), request("demo", "https://test.example", "connect", true), request("fresh", "", "connect", true)} {
		if bad.Code != "invalid_input" {
			t.Fatal(bad)
		}
	}
	if r := request("demo", "", "connect", true); r.Code != "cancelled" || r.Data["connected"] != nil {
		t.Fatal(r)
	}
	if r := call("demo", ""); r.State != "ok" || r.Data["reused"] != true {
		t.Fatal(r)
	}
	if r := request("demo", "", "connect", true); r.State != "ok" || r.Data["reused"] != nil || calls.Load() != 5 {
		t.Fatal(r)
	}
	if r := call("cancelled", "https://test.example"); r.Code != "cancelled" || inspect(s, "cancelled").Code == "" {
		t.Fatal(r)
	}
	if r := call("inconclusive", "https://test.example"); r.Code != "unconfirmed" || inspect(s, "inconclusive").Code == "" {
		t.Fatal(r)
	}
	checkHint(true)
	short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if r := other.Connect(short, "timeout", "https://test.example/", false); r.Code != "timeout" || inspect(s, "timeout").Code == "" {
		t.Fatal(r)
	}
}

func TestCandidateSessionTools(t *testing.T) {
	root := t.TempDir()
	var logins int
	d := &connectFixture{browser.NewProfile("x", root, "unused"), func(_ context.Context, home string, reuse bool) social.Result {
		if reuse || home != "https://x.com/" {
			t.Error("unexpected login destination")
		}
		logins++
		return social.DataResult("", map[string]any{"connected": true})
	}}
	s, err := social.New(filepath.Join(root, "test.sqlite"), map[string]social.Session{"x:work": d})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Install(platforms.Registry()); err != nil {
		t.Fatal(err)
	}
	client := publicationClient(t, s, "5")
	instructions := client.InitializeResult().Instructions
	if strings.Contains(instructions, "未覆盖操作用 social_browser") || !strings.Contains(instructions, "只读查询") ||
		!strings.Contains(instructions, "清未读") || !strings.Contains(instructions, "禁止用浏览器替代") {
		t.Fatal(instructions)
	}
	call := func(tool string, args map[string]any) social.Result {
		t.Helper()
		res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "social_" + tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out social.Result
		if json.Unmarshal(raw, &out) != nil || out.State == "" {
			t.Fatal(string(raw))
		}
		return out
	}
	const slot = "x:work"
	for _, v := range []struct {
		tool   string
		fields map[string]any
		want   string
	}{
		{"inspect", map[string]any{"platform": slot, "session": "release"}, ""},
		{"inspect", map[string]any{"platform": slot, "session": "cdp", "headed": true}, "permission"},
		{"inspect", map[string]any{"platform": slot, "live": true, "session": "release"}, "invalid_input"},
		{"inspect", map[string]any{"platform": "github", "live": true}, "unsupported"},
		{"inspect", map[string]any{"platform": slot, "headed": true}, "invalid_input"},
		{"connect", map[string]any{"platform": slot, "relogin": true, "url": "https://example.com/"}, "invalid_input"},
		{"connect", map[string]any{"platform": slot, "relogin": true}, ""},
	} {
		if out := call(v.tool, v.fields); out.Code != v.want {
			t.Fatal(v, out)
		}
	}
	if logins != 1 {
		t.Fatal(logins)
	}
}

type loginAdviceFixture struct {
	*browser.ProfileSession
	status social.Result
}

func (f *loginAdviceFixture) Prepare(context.Context, social.Command) social.Result {
	f.Acquire(0)
	return f.status
}

func TestLoginAdviceMatchesToolset(t *testing.T) {
	const qr = "使用 social_account 的 qr 动作在当前会话扫码。"
	const other = "使用 social_browser 打开登录页。"
	loggedOut := social.DataResult("", map[string]any{"logged_in": false})
	loggedOut.Advice = qr
	for _, tc := range []struct {
		mode, platform string
		status         social.Result
		want           string
	}{
		{"11", "bilibili", loggedOut, qr},
		{"5", "bilibili", loggedOut, "social_inspect(session=\"qr\")"},
		{"5", "bilibili", social.Fail("login_required", "account", qr), "social_inspect(session=\"qr\")"},
		{"5", "x", social.Fail("login_required", "account", other), other},
	} {
		root := t.TempDir()
		d := &loginAdviceFixture{browser.NewProfile(tc.platform, root, "unused"), tc.status}
		s, err := social.New(filepath.Join(root, "test.sqlite"), map[string]social.Session{tc.platform: d})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err := s.Install(platforms.Registry()); err != nil {
			t.Fatal(err)
		}
		client := publicationClient(t, s, tc.mode)
		args := map[string]any{"platform": tc.platform}
		if tc.mode == "5" {
			args["live"] = true
		}
		res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "social_inspect", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out social.Result
		if json.Unmarshal(raw, &out) != nil || out.Code != tc.status.Code || !strings.Contains(out.Advice, tc.want) ||
			tc.mode == "5" && strings.Contains(out.Advice, "social_account") {
			t.Errorf("%s %s: %s", tc.mode, tc.platform, raw)
		}
	}
}
