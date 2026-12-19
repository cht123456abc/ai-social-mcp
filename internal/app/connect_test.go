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
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type connectFixture struct {
	*browser.CDPDriver
	run func(context.Context, string, bool) social.Result
}

func (f *connectFixture) Connect(ctx context.Context, home string, allowReuse bool) social.Result {
	return f.run(ctx, home, allowReuse)
}

func TestConnectMCP(t *testing.T) {
	t.Setenv("AI_SOCIAL_FULL_TEXT", "0")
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
		s.SetBrowserFactory(func(name string) social.ConnectDriver {
			return &connectFixture{browser.NewCDPDriver(name, root, ""), func(ctx context.Context, home string, allowReuse bool) social.Result {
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
				return social.DataResult("", map[string]any{"connected": true})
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
	checkHint := func(want bool) {
		t.Helper()
		list, err := client.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if tool.Name != "social_account" {
				continue
			}
			if strings.Contains(tool.Description, "demo") != want || strings.Contains(tool.Description, "test.example") || strings.Contains(tool.Description, "cancelled") || strings.Count(tool.Description, "demo") > 1 {
				t.Fatal(tool.Description)
			}
			return
		}
		t.Fatal("social_account missing")
	}
	checkHint(false)
	request := func(name, url, action string, relogin bool) social.Result {
		args := map[string]any{"platform": name, "action": action, "relogin": relogin}
		if url != "" {
			args["url"] = url
		}
		r, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "social_account", Arguments: args})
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
			if !strings.HasPrefix(text, "ok connected=true platform="+name+" elapsed_ms=") || !strings.Contains(text, " wait_ms=0 active_ms=") || strings.Contains(text, "<nil>") {
				t.Errorf("incomplete receipt %q", text)
			}
			if out.Data["elapsed_ms"] != out.Data["active_ms"] {
				t.Error(out.Data)
			}
		} else if strings.Contains(text, "connected=true") {
			t.Errorf("false positive %q", text)
		}
		return out
	}
	call := func(name, url string) social.Result { return request(name, url, "connect", false) }
	inspect := func(s *social.Service, name string) social.Result {
		return s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: name}, Op: social.Inspect})
	}
	for _, p := range []string{"youtube", "demo:work", "../bad", "A"} {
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
	if r := call("demo", "https://different.example"); r.Code != "platform_conflict" {
		t.Fatal(r)
	}
	if r := call("demo", ""); r.State != "ok" {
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
	if r := call("demo", ""); r.State != "ok" {
		t.Fatal(r)
	}
	if r := request("demo", "", "connect", true); r.State != "ok" || calls.Load() != 5 {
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
