package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestParseOriginAndFilteredEnv(t *testing.T) {
	got, err := parseOrigin("https://example.test/creator/home")
	if err != nil || got != "https://example.test" {
		t.Fatalf("parseOrigin=%q err=%v", got, err)
	}
	for _, bad := range []string{"", "ftp://example.test", "not-a-url", "https://",
		"https://name:secret@example.test", "https://example.test/?secret", "https://example.test/#secret"} {
		if _, err := parseOrigin(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}

	t.Setenv("AI_SOCIAL_CONNECTED_WRITES", "example:work")
	t.Setenv("AI_SOCIAL_CDP", "1")
	t.Setenv("AI_SOCIAL_CHROME", "/custom/chrome")
	t.Setenv("AI_SOCIAL_DATA_DIR", t.TempDir())
	env := filteredEnv()
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "AI_SOCIAL_CONNECTED_WRITES=") || strings.Contains(joined, "AI_SOCIAL_CDP=") {
		t.Fatal("write or CDP permission leaked into verify")
	}
	for _, expected := range []string{"AI_SOCIAL_CHROME=/custom/chrome", "AI_SOCIAL_DATA_DIR=" + os.Getenv("AI_SOCIAL_DATA_DIR")} {
		if !slices.Contains(env, expected) {
			t.Errorf("expected %s to be preserved", expected)
		}
	}
}

func TestValidCDPEndpoint(t *testing.T) {
	for _, endpoint := range []string{"ws://127.0.0.1:9231/devtools/browser/test", "ws://localhost:9231", "ws://[::1]:9231"} {
		if !validCDPEndpoint(endpoint) {
			t.Errorf("rejected %q", endpoint)
		}
	}
	for _, endpoint := range []string{"", "http://127.0.0.1:9231", "ws://0.0.0.0:9231", "ws://example.test:9231", "ws://user:secret@127.0.0.1:9231", "ws://localhost", "ws://localhost:0", "ws://localhost:65536"} {
		if validCDPEndpoint(endpoint) {
			t.Errorf("accepted %q", endpoint)
		}
	}
}

func TestProbeRedactsPageStructure(t *testing.T) {
	frame := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<button>SECRET_EXTERNAL_CONTROL</button>")
	}))
	defer frame.Close()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/frame":
			fmt.Fprint(w, `<label>SECRET_INPUT_LABEL<textarea>SECRET_TEXTAREA_VALUE</textarea></label>`)
		default:
			fmt.Fprintf(w, `<!doctype html><body>
<h1 id="SECRET_ID">SECRET_NAME</h1>
<a href="/creator/SECRET_PATH?key=SECRET_URL_TOKEN">SECRET_LINK_TEXT</a>
<input type="password" value="SECRET_PASSWORD">
<button class="SECRET_CLASS" aria-label="SECRET_ARIA" data-testid="SECRET_TESTID">SECRET_BUTTON</button>
<input type="file">
<progress hidden></progress>
<div>请完成验证</div>
<iframe src="/frame"></iframe>
<iframe src="%s"></iframe>
</body>`, frame.URL)
		}
	}))
	defer site.Close()

	session := browser.New(t.TempDir(), "probe-test", os.Getenv("AI_SOCIAL_CHROME"))
	if err := session.Start(); err != nil {
		t.Fatal(err)
	}
	defer session.Stop()
	if err := session.Page.Navigate(site.URL + "/creator/SECRET_PATH"); err != nil {
		t.Fatal(err)
	}
	if err := session.Page.WaitLoad(); err != nil {
		t.Fatal(err)
	}
	snapshot, err := evalProbe(session.Page, site.URL)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "SECRET_") || strings.Contains(string(raw), "progress") {
		t.Fatalf("probe emitted sensitive or hidden content: %s", raw)
	}
	for _, want := range []string{`"verification_prompt":true`, `"unread_frames":1`, `"kind":"file_input"`, `"kind":"text_input"`, `:nth-child(`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("probe missing %s: %s", want, raw)
		}
	}
	if _, err := evalProbe(session.Page, frame.URL); err == nil {
		t.Fatal("probe accepted a page outside the registered origin")
	}
}

func TestVerifyReadOnlySurface(t *testing.T) {
	var calls []string
	server := mcp.NewServer(&mcp.Implementation{Name: "ai-social-mcp", Version: "test"}, nil)
	for _, name := range []string{"social_browser", "social_connect", "social_run", "social_task"} {
		mcp.AddTool(server, &mcp.Tool{Name: name}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			t.Errorf("verify unexpectedly called %s", name)
			return nil, nil, nil
		})
	}
	type input struct {
		Platform string `json:"platform"`
		Session  string `json:"session,omitempty"`
		Live     bool   `json:"live,omitempty"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "social_inspect"}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, map[string]any, error) {
		if in.Platform != "example:work" {
			t.Errorf("unexpected platform %q", in.Platform)
		}
		state := map[string]any{"state": "ok"}
		switch {
		case in.Session == "cdp":
			calls = append(calls, "cdp")
			state["code"] = "permission"
		case in.Session == "release":
			calls = append(calls, "release")
			state["data"] = map[string]any{"released": true}
		case in.Live:
			calls = append(calls, "identity")
			state["account"] = "synthetic-account"
			state["data"] = map[string]any{"logged_in": true}
		default:
			calls = append(calls, "discovery")
		}
		return nil, state, nil
	})
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	session, err := client.Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := verifySurface(t.Context(), session, "test"); err != nil {
		t.Fatal(err)
	}
	if err := verifyPlatform(t.Context(), session, "example:work"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"discovery", "cdp", "identity", "release"}) {
		t.Fatalf("unexpected verification calls: %v", calls)
	}
}
