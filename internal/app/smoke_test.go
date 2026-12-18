package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func cleanEnv(overrides ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "AI_SOCIAL_XHS_") ||
			strings.HasPrefix(entry, "AI_SOCIAL_DOUYIN_") ||
			strings.HasPrefix(entry, "AI_SOCIAL_CHANNELS_") ||
			strings.HasPrefix(entry, "AI_SOCIAL_BILIBILI_") ||
			strings.HasPrefix(entry, "AI_SOCIAL_X_") ||
			strings.HasPrefix(entry, "AI_SOCIAL_EXTRA_PLATFORMS=") ||
			strings.HasPrefix(entry, "AI_SOCIAL_CDP=") ||
			strings.HasPrefix(entry, "AI_SOCIAL_DATA_DIR=") ||
			strings.HasPrefix(entry, "AI_SOCIAL_TZ=") ||
			strings.HasPrefix(entry, "AI_SOCIAL_FULL_TEXT=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, overrides...)
}

func TestStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	bin := filepath.Join(root, "bin", "ai-social-mcp")
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	// Isolate the smoke database from the local operator's ledger via AI_SOCIAL_DATA_DIR.
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR="+dataDir, "AI_SOCIAL_FULL_TEXT=0", "AI_SOCIAL_DOUYIN_MODE=off", "AI_SOCIAL_CHANNELS_MODE=off", "AI_SOCIAL_XHS_MODE=off", "AI_SOCIAL_BILIBILI_MODE=off", "AI_SOCIAL_X_MODE=off")
	cmd.Stderr = os.Stderr
	checkTools(t, ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if _, err := os.Stat(filepath.Join(dataDir, "tasks.sqlite")); err != nil {
		t.Fatalf("expected ledger inside AI_SOCIAL_DATA_DIR %q: %v", dataDir, err)
	}

	t.Run("default_read_only", func(t *testing.T) {
		defaultCmd := exec.CommandContext(ctx, bin)
		defaultCmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR="+dataDir, "AI_SOCIAL_FULL_TEXT=0")
		defaultCmd.Stderr = os.Stderr
		checkDefaultModes(t, ctx, &mcp.CommandTransport{Command: defaultCmd}, map[string]string{
			"xiaohongshu":     "xhs-rod",
			"douyin":          "douyin-rod",
			"wechat_channels": "wechat_channels-rod",
			"bilibili":        "bilibili-rod",
			"x":               "x-rod",
		})
	})

	t.Run("xhs_rod_compat", func(t *testing.T) {
		compatCmd := exec.CommandContext(ctx, bin)
		compatCmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR="+dataDir, "AI_SOCIAL_FULL_TEXT=0", "AI_SOCIAL_XHS_MODE=rod")
		compatCmd.Stderr = os.Stderr
		checkDefaultModes(t, ctx, &mcp.CommandTransport{Command: compatCmd}, map[string]string{
			"xiaohongshu": "xhs-rod",
		})
	})

	t.Run("extra_cdp_platform", func(t *testing.T) {
		extraCmd := exec.CommandContext(ctx, bin)
		extraCmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR="+dataDir, "AI_SOCIAL_FULL_TEXT=0", "AI_SOCIAL_XHS_MODE=off", "AI_SOCIAL_DOUYIN_MODE=off", "AI_SOCIAL_CHANNELS_MODE=off", "AI_SOCIAL_BILIBILI_MODE=off", "AI_SOCIAL_X_MODE=off", "AI_SOCIAL_EXTRA_PLATFORMS=weibo")
		extraCmd.Stderr = os.Stderr
		client := mcp.NewClient(&mcp.Implementation{Name: "extra-cdp-smoke", Version: "1"}, nil)
		cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: extraCmd}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer cs.Close()
		call := func(name string, in any) social.Result {
			t.Helper()
			r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(r.StructuredContent)
			var v social.Result
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}
			return v
		}
		ins := call("social_inspect", social.Target{Platform: "weibo"})
		if ins.Code != "" || ins.Source != "weibo-browser" || ins.Data["mode"] != "browser_only" {
			t.Fatalf("unexpected extra inspect: %+v", ins)
		}
		rel := call("social_account", map[string]any{"platform": "weibo", "action": "release"})
		if rel.Code != "" || rel.Source != "weibo-browser" || rel.Data["released"] != true {
			t.Fatalf("unexpected extra release: %+v", rel)
		}
		cdpOff := call("social_account", map[string]any{"platform": "weibo", "action": "cdp"})
		if cdpOff.Code != "permission" {
			t.Fatalf("expected cdp permission denial by default, got %+v", cdpOff)
		}
		lst := call("social_posts", map[string]any{"platform": "weibo", "account": "u1", "action": "list"})
		if lst.Code != "unsupported" {
			t.Fatalf("expected unsupported, got %+v", lst)
		}
	})

	t.Run("invalid_mode_fails", func(t *testing.T) {
		for _, envKey := range []string{"AI_SOCIAL_XHS_MODE", "AI_SOCIAL_DOUYIN_MODE", "AI_SOCIAL_CHANNELS_MODE", "AI_SOCIAL_BILIBILI_MODE", "AI_SOCIAL_X_MODE"} {
			badCmd := exec.CommandContext(ctx, bin)
			badCmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR="+dataDir, envKey+"=invalid")
			if err := badCmd.Run(); err == nil {
				t.Fatalf("%s=invalid unexpectedly succeeded", envKey)
			}
		}
	})
}
func TestOfflineActions(t *testing.T) {
	t.Setenv("AI_SOCIAL_FULL_TEXT", "0")
	a, b := mcp.NewInMemoryTransports()
	fx := newFixture()
	svc := actionService(t, fx)
	svc.SetCDPEnabled(true)
	session, err := server(svc).Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	checkTools(t, t.Context(), b, fx)
}

func TestFullTextPreservesImageDataURI(t *testing.T) {
	t.Setenv("AI_SOCIAL_FULL_TEXT", "1")
	a, b := mcp.NewInMemoryTransports()
	fx := newFixture()
	svc := actionService(t, fx)
	session, err := server(svc).Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "full-text-test", Version: "1"}, nil)
	cs, err := client.Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	r, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "social_browser",
		Arguments: map[string]any{"platform": "xiaohongshu", "action": "screenshot"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Content) != 2 {
		t.Fatalf("expected text + image content, got %d", len(r.Content))
	}
	txt, ok := r.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(txt.Text, "data:image/jpeg;base64,AA==") {
		t.Fatalf("expected full text mode to preserve data URI, got %+v", r.Content[0])
	}
}
func checkTools(t *testing.T, ctx context.Context, transport mcp.Transport, fx *fixtureDriver) {
	client := mcp.NewClient(&mcp.Implementation{Name: "offline-smoke", Version: "1"}, nil)
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	info := cs.InitializeResult()
	if info.ServerInfo.Name != "ai-social-mcp" || info.ServerInfo.Version != social.Version {
		t.Fatal(info)
	}
	list, err := cs.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 10 {
		t.Fatalf("tools: %v %v", list, err)
	}
	t.Logf("MCP %s, %s, %d tools", info.ProtocolVersion, info.ServerInfo.Name, len(list.Tools))
	call := func(name string, in any) social.Result {
		t.Helper()
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		if err != nil {
			t.Fatal(err)
		}
		if r.StructuredContent == nil {
			b, _ := json.Marshal(r)
			t.Fatalf("invalid response: %s", b)
		}
		b, _ := json.Marshal(r.StructuredContent)
		var v social.Result
		if json.Unmarshal(b, &v) != nil || v.State == "" || r.IsError != (v.Code != "") {
			t.Fatalf("%s: %+v %s", name, r, b)
		}
		if v.Action == "get_login_qrcode" || v.Action == "browser_screenshot" {
			if len(r.Content) != 2 {
				t.Fatalf("missing image attachment for %s", v.Action)
			}
			img, ok := r.Content[1].(*mcp.ImageContent)
			wantMIME := "image/png"
			if v.Action == "browser_screenshot" {
				wantMIME = "image/jpeg"
			}
			if !ok || img.MIMEType != wantMIME || len(img.Data) != 1 {
				t.Fatalf("invalid image attachment for %s: %+v", v.Action, r.Content[1])
			}
		} else if len(r.Content) != 1 {
			t.Fatal("expected a single summary")
		}
		summary, ok := r.Content[0].(*mcp.TextContent)
		if !ok || summary.Text == "" || json.Valid([]byte(summary.Text)) {
			t.Fatal("missing summary or duplicate JSON")
		}
		t.Logf("%s %s %s %s", name, v.Platform, v.State, v.Code)
		return v
	}
	if fx != nil {
		checkIndependent(t, fx, call)
		return
	}
	for _, tool := range list.Tools {
		if tool.Name == "social_draft" {
			t.Fatal("unexpected draft tool")
		}
	}
	for _, platform := range social.Platforms {
		if r := call("social_inspect", social.Target{Platform: platform}); r.Code != "offline" || r.Submission != "not_sent" {
			t.Fatal(r)
		}
	}
	if r := call("social_publish", social.PublishRequest{VideoInput: input()}); r.Code != "confirmation_required" {
		t.Fatal(r)
	}
	if r := call("social_task", social.Task{ID: "missing"}); r.Code != "not_found" {
		t.Fatal(r)
	}
}

func checkDefaultModes(t *testing.T, ctx context.Context, transport mcp.Transport, sources map[string]string) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "default-mode-smoke", Version: "1"}, nil)
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if info := cs.InitializeResult(); info.ServerInfo.Version != social.Version {
		t.Fatalf("unexpected version: %+v", info.ServerInfo)
	}
	call := func(name string, in any) social.Result {
		t.Helper()
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(r.StructuredContent)
		var v social.Result
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for platform, wantSource := range sources {
		rel := call("social_account", map[string]any{"platform": platform, "action": "release"})
		if rel.Code != "" || rel.Source != wantSource || rel.Data["released"] != true {
			t.Fatalf("%s release failed: %+v", platform, rel)
		}
		del := call("social_posts", map[string]any{
			"platform": platform,
			"account":  "test_acc",
			"action":   "delete",
			"feed_id":  "1",
			"title":    "t",
			"confirm":  true,
			"key":      "k-" + platform,
		})
		if platform == "bilibili" || platform == "x" {
			if del.Code != "unsupported" || del.Stage != "capability" || del.Submission != "not_sent" {
				t.Fatalf("%s expected unsupported delete, got %+v", platform, del)
			}
			continue
		}
		if del.Code != "permission" || del.Stage != "preflight" || del.Submission != "not_sent" || del.Source != wantSource {
			t.Fatalf("%s expected read-only permission denial, got %+v", platform, del)
		}
	}
}
