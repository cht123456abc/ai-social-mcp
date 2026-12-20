package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	profileFixtureAccount = "test-xhs"
	profileFixtureOrigin  = "www.xiaohongshu.com"
)

type profileFixture struct {
	nickname     string
	loginName    string
	owner        string
	interactions string
	loadDelay    time.Duration
	loggedOut    bool
}

type profileFixtureSite struct {
	mu           sync.Mutex
	fixture      profileFixture
	profileLoads int
}

func (s *profileFixtureSite) set(f profileFixture) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fixture = f
	s.profileLoads = 0
}

func (s *profileFixtureSite) loads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profileLoads
}

func (s *profileFixtureSite) document(req *proto.FetchRequestPaused) string {
	u, err := url.Parse(req.Request.URL)
	if err != nil || u.Scheme != "https" || u.Host != profileFixtureOrigin ||
		req.Request.Method != "GET" || req.ResourceType != proto.NetworkResourceTypeDocument {
		return ""
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	const html = `<!doctype html><meta charset="utf-8">
		<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; form-action 'none'; base-uri 'none'">`
	f := s.fixture
	login, _ := json.Marshal(map[string]string{"userId": profileFixtureAccount, "nickname": f.loginName})
	account := `userInfo:{value:` + string(login) + `}`
	switch u.Path {
	case "/explore":
		if f.loggedOut {
			return html + `<div id="app"><div class="login-container">请登录</div></div>
				<script>window.__INITIAL_STATE__={user:{userInfo:{value:{guest:true}}}}</script>`
		}
		return html + `<div id="app" class="main-container"><ul><li class="user side-bar-component">
			<a class="link-wrapper" href="/user/profile/test-xhs"><span class="channel">我</span></a>
			</li></ul></div><script>window.__INITIAL_STATE__={user:{` + account + `}}</script>`
	case "/user/profile/" + profileFixtureAccount:
		s.profileLoads++
		basic, _ := json.Marshal(map[string]string{"userId": f.owner, "nickname": f.nickname})
		delay, _ := json.Marshal(f.loadDelay.Milliseconds())
		return html + `<div id="app"></div><script>
			const user = {` + account + `};
			window.__INITIAL_STATE__ = {user};
			const hydrate = () => {
				user.userPageData = {value:{basicInfo:` + string(basic) + `,interactions:` + f.interactions + `}};
				user.notes = {value:[[{id:"fixture-note",modelType:"note",noteCard:{displayTitle:"离线笔记"}}]]};
			};
			const delay = ` + string(delay) + `;
			if (delay > 0) setTimeout(hydrate, delay); else hydrate();
			</script>`
	default:
		return ""
	}
}

func startProfileFixtureChrome(t *testing.T, ctx context.Context, site *profileFixtureSite) (string, func()) {
	t.Helper()
	chrome := os.Getenv("AI_SOCIAL_CHROME")
	if chrome == "" {
		var ok bool
		chrome, ok = launcher.LookPath()
		if !ok {
			t.Skip("Chrome is required for the isolated MCP profile test")
		}
	}

	root := t.TempDir()
	var browserLog bytes.Buffer
	l := launcher.New().Context(ctx).Bin(chrome).HeadlessNew(true).Leakless(false).
		UserDataDir(filepath.Join(root, "profile")).
		Set("remote-debugging-address", "127.0.0.1").Set("remote-debugging-port", "0").
		Set("disable-extensions").Set("disable-component-update").Set("disable-quic").
		Set("host-resolver-rules", "MAP * ~NOTFOUND").
		Set("proxy-server", "http://127.0.0.1:1").Set("proxy-bypass-list", "<-loopback>").
		Env("HOME="+root, "TMPDIR="+root, "PATH=/usr/bin:/bin").Logger(&browserLog)
	endpoint, err := l.Launch()
	if err != nil {
		t.Fatalf("launch isolated Chrome: %v\n%s", err, browserLog.String())
	}
	browserCtx, cancel := context.WithCancel(ctx)
	b := rod.New().Context(browserCtx).ControlURL(endpoint).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		cancel()
		l.Kill()
		l.Cleanup()
		t.Fatalf("connect isolated Chrome: %v", err)
	}
	listenerDone := make(chan struct{})
	stop := sync.OnceFunc(func() {
		if err := b.Context(context.Background()).Timeout(2 * time.Second).Close(); err != nil {
			l.Kill()
		}
		cancel()
		<-listenerDone
		l.Cleanup()
	})
	t.Cleanup(stop)

	// Pause each newly created tab until Fetch is enabled. Test and MCP have
	// separate CDP connections. The unusable proxy also denies background traffic.
	listen := b.EachEvent(
		func(e *proto.TargetAttachedToTarget) {
			enable := proto.FetchEnable{}
			if _, err := b.Call(ctx, string(e.SessionID), enable.ProtoReq(), enable); err != nil {
				t.Errorf("enable fixture interception: %v", err)
				return
			}
			resume := proto.RuntimeRunIfWaitingForDebugger{}
			if _, err := b.Call(ctx, string(e.SessionID), resume.ProtoReq(), resume); err != nil {
				t.Errorf("resume fixture tab: %v", err)
			}
		},
		func(e *proto.FetchRequestPaused, session proto.TargetSessionID) {
			var response proto.Request
			if doc := site.document(e); doc != "" {
				response = proto.FetchFulfillRequest{
					RequestID:    e.RequestID,
					ResponseCode: 200,
					ResponseHeaders: []*proto.FetchHeaderEntry{
						{Name: "Content-Type", Value: "text/html; charset=utf-8"},
						{Name: "Cache-Control", Value: "no-store"},
					},
					Body: []byte(doc),
				}
			} else {
				response = proto.FetchFailRequest{RequestID: e.RequestID, ErrorReason: proto.NetworkErrorReasonBlockedByClient}
			}
			if _, err := b.Call(ctx, string(session), response.ProtoReq(), response); err != nil {
				t.Errorf("respond to fixture request: %v", err)
			}
		},
	)
	go func() {
		defer close(listenerDone)
		listen()
	}()
	if err := (proto.TargetSetAutoAttach{
		AutoAttach:             true,
		WaitForDebuggerOnStart: true,
		Flatten:                true,
		Filter:                 proto.TargetTargetFilter{{Type: "page"}, {Exclude: true}},
	}).Call(b); err != nil {
		t.Fatalf("intercept new Chrome tabs: %v", err)
	}
	return endpoint, stop
}

func startProfileFixtureMCP(t *testing.T, ctx context.Context, bin, dataDir, endpoint, tools string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = []string{
		"AI_SOCIAL_DATA_DIR=" + dataDir,
		"AI_SOCIAL_FULL_TEXT=0",
		"AI_SOCIAL_CHROME=" + filepath.Join(dataDir, "no-uncontrolled-chrome"),
		"AI_SOCIAL_XHS_CDP_URL=" + endpoint,
		"AI_SOCIAL_TOOLS=" + tools,
	}
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "xhs-profile-offline", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("start MCP stdio: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP stdio: %v", err)
		}
	})
	return session
}

func callProfileFixtureMCP(t *testing.T, session *mcp.ClientSession, tool, action, account string) social.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	args := map[string]string{"platform": "xiaohongshu", "action": action}
	if account != "" {
		args["account"] = account
	}
	r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s/%s: %v", tool, action, err)
	}
	raw, err := json.Marshal(r.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var result social.Result
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("%s/%s: %s: %v", tool, action, raw, err)
	}
	if result.State == "" || r.IsError != (result.Code != "") {
		t.Fatalf("%s/%s: %s (MCP isError=%t)", tool, action, raw, r.IsError)
	}
	return result
}

func TestXHSProfileMCPStdioOffline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	t.Cleanup(cancel)
	var site profileFixtureSite
	endpoint, stopChrome := startProfileFixtureChrome(t, ctx, &site)
	root := t.TempDir()
	bin := filepath.Join(root, "ai-social-mcp")
	dataDir := filepath.Join(root, "data")
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build candidate: %v\n%s", err, out)
	}

	zero := profileFixture{
		nickname: "离线初始名称", loginName: "离线初始名称", owner: profileFixtureAccount,
		interactions: `[{"type":"fans","name":"粉丝","count":"0"}]`,
	}
	updated := profileFixture{
		nickname: "离线更新名称", loginName: "离线初始名称", owner: profileFixtureAccount,
		interactions: `[{"type":"fans","name":"粉丝","count":"147"}]`,
	}
	read := func(t *testing.T, session *mcp.ClientSession, account string) social.Result {
		return callProfileFixtureMCP(t, session, "social_run", "account.profile", account)
	}
	requireProfile := func(t *testing.T, r social.Result, nickname, followers string) {
		t.Helper()
		if r.State != "ok" || r.Code != "" || r.Account != profileFixtureAccount ||
			r.Platform != "xiaohongshu" || r.Action != "account.profile" ||
			r.Data["nickname"] != nickname || r.Data["followers"] != followers {
			t.Fatalf("want account.profile %q/%q, got %+v", nickname, followers, r)
		}
	}
	requireFailure := func(t *testing.T, r social.Result, code string) {
		t.Helper()
		if r.State != "failed" || r.Code == "" || (code != "" && r.Code != code) || r.Stage == "" ||
			r.Advice == "" || r.Data["nickname"] != nil || r.Data["followers"] != nil || r.Data["profile"] != nil {
			t.Fatalf("want profile failure %q with no profile data, got %+v", code, r)
		}
	}

	t.Run("five_tools_single_call_zero", func(t *testing.T) {
		site.set(zero)
		session := startProfileFixtureMCP(t, ctx, bin, dataDir, endpoint, "5")
		list, err := session.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range list.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		want := []string{"social_browser", "social_connect", "social_inspect", "social_run", "social_task"}
		if !slices.Equal(names, want) {
			t.Fatalf("candidate tools: %v, want %v", names, want)
		}
		requireProfile(t, read(t, session, ""), zero.nickname, "0")
		if site.loads() != 1 {
			t.Fatalf("wanted one synthetic profile request, got %d", site.loads())
		}
	})

	t.Run("restart_reads_changed_values", func(t *testing.T) {
		site.set(updated)
		session := startProfileFixtureMCP(t, ctx, bin, dataDir, endpoint, "5")
		requireProfile(t, read(t, session, profileFixtureAccount), updated.nickname, "147")
		if site.loads() != 1 {
			t.Fatalf("wanted one fresh synthetic profile request, got %d", site.loads())
		}
	})

	t.Run("legacy_profile_shape", func(t *testing.T) {
		site.set(updated)
		session := startProfileFixtureMCP(t, ctx, bin, dataDir, endpoint, "")
		list, err := session.ListTools(t.Context(), nil)
		if err != nil || len(list.Tools) != 11 {
			t.Fatalf("legacy tools: %v %v", list, err)
		}
		r := callProfileFixtureMCP(t, session, "social_account", "me", profileFixtureAccount)
		profile, profileOK := r.Data["profile"].(map[string]any)
		interactions, interactionsOK := r.Data["interactions"].([]any)
		if r.State != "ok" || r.Code != "" || r.Action != "get_my_profile" || r.Account != profileFixtureAccount ||
			r.Data["user_id"] != profileFixtureAccount || !profileOK || profile["nickname"] != updated.nickname ||
			!interactionsOK || len(interactions) != 1 || len(r.Items) != 1 || r.Items[0].ID != "fixture-note" {
			t.Fatalf("unexpected legacy profile: %+v", r)
		}
		fans, ok := interactions[0].(map[string]any)
		if !ok || fans["type"] != "fans" || fans["name"] != "粉丝" || fans["count"] != "147" {
			t.Fatalf("unexpected legacy interactions: %v", interactions)
		}
	})

	t.Run("identity_and_field_evidence", func(t *testing.T) {
		session := startProfileFixtureMCP(t, ctx, bin, dataDir, endpoint, "5")
		t.Run("wrong_requested_account", func(t *testing.T) {
			site.set(updated)
			requireFailure(t, read(t, session, "wrong-account"), "account_mismatch")
			if site.loads() != 0 {
				t.Fatal("loaded a profile after detecting the wrong logged-in account")
			}
		})
		t.Run("same_name_other_profile", func(t *testing.T) {
			f := updated
			f.owner = "other-account"
			f.loginName = f.nickname
			site.set(f)
			requireFailure(t, read(t, session, profileFixtureAccount), "")
		})
		t.Run("duplicate_follower_fields", func(t *testing.T) {
			f := updated
			f.interactions = `[{"type":"fans","name":"粉丝","count":"0"},{"type":"fans","name":"粉丝","count":"147"}]`
			site.set(f)
			requireFailure(t, read(t, session, ""), "")
		})
		t.Run("missing_follower_label", func(t *testing.T) {
			f := updated
			f.interactions = `[{"type":"follows","name":"关注","count":"0"}]`
			site.set(f)
			requireFailure(t, read(t, session, ""), "")
		})
		t.Run("expired_login", func(t *testing.T) {
			site.set(profileFixture{loggedOut: true})
			requireFailure(t, read(t, session, profileFixtureAccount), "login_required")
			if site.loads() != 0 {
				t.Fatal("loaded a profile after detecting the expired login")
			}
		})
		t.Run("delayed_profile_state", func(t *testing.T) {
			f := updated
			f.loadDelay = 750 * time.Millisecond
			site.set(f)
			requireProfile(t, read(t, session, ""), f.nickname, "147")
		})
		t.Run("browser_disconnected", func(t *testing.T) {
			stopChrome()
			requireFailure(t, read(t, session, profileFixtureAccount), "browser_unavailable")
		})
	})
}
