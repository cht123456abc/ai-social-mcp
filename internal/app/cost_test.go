package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms" // cost: candidate only
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	costReadAccount  = "cost-read"
	costWriteAccount = "cost-write"
	costNickname     = "离线账号"
	costVisibility   = "仅自己可见"
	costVideo        = "fixture://cost.mp4"
	costReceipt      = "offline-post"
	costHost         = "www.xiaohongshu.com"
)

// Only the platform side of publication/review is simulated. Both versions use
// their own MCP handlers, validation, task reservations, and review persistence.
type costPublicationFixture struct {
	observations map[string]string
	submissions  atomic.Int32
}

func (*costPublicationFixture) Source() string { return "douyin-rod" }
func (*costPublicationFixture) Close()         {}
func (*costPublicationFixture) Release()       {}
func (*costPublicationFixture) Supports(op string) bool {
	return op == "publish_with_video"
}
func (*costPublicationFixture) Prepare(_ context.Context, c social.Command) social.Result {
	if c.Platform != "douyin" || !c.Confirm || c.Account != costWriteAccount || c.Media.Video != costVideo ||
		c.Visibility != costVisibility || len(c.Images) != 0 || c.Original || c.AI {
		return social.Fail("fixture_scope", "preflight", "Fixture requires a private video from the known account.")
	}
	return social.DataResult(costWriteAccount, nil)
}
func (*costPublicationFixture) Fingerprint(_ context.Context, c *social.Command) error {
	c.Media.Video = social.Digest("offline-video")
	return nil
}
func (f *costPublicationFixture) submit(c social.Command) social.Result {
	f.submissions.Add(1)
	f.observations[c.Media.Title] = costReceipt
	if strings.HasPrefix(c.Media.Title, "未知回执") {
		return social.Uncertain("")
	}
	return social.Receipt(c, costReceipt, "verified")
}
func (f *costPublicationFixture) Perform(_ context.Context, c social.Command) social.Result {
	return f.submit(c)
}
func (f *costPublicationFixture) Publish(ctx context.Context, c social.Command) social.Result {
	var res social.Result
	commit := func() error {
		res = f.submit(c)
		return nil
	}
	if err := c.Submit(ctx, commit); err != nil { // cost: candidate submit
		return social.Uncertain("")
	}
	return res
}
func (f *costPublicationFixture) Review(_ context.Context, _ string, q social.PublicationReview) string {
	if q.Video != costVideo || q.Visibility != costVisibility || q.Content != "离线文字" {
		return ""
	}
	return f.observations[q.Title]
}

type costSeed struct {
	ID     string                   `json:"id"`
	Verify social.PublicationReview `json:"verify"`
}

func costPublication(title, key string) social.Command {
	return social.Command{
		Op:      "publish_with_video",
		Scope:   social.Scope{Platform: "douyin", Account: costWriteAccount, Confirm: true, Key: key},
		Media:   social.Video{Platform: "douyin", Account: costWriteAccount, Key: key, Video: costVideo, Title: title, Content: "离线文字"},
		Options: social.Options{Visibility: costVisibility},
	}
}

// TestCostFixtureMCP is a subprocess entry point. Its stdout is reserved for MCP.
func TestCostFixtureMCP(t *testing.T) {
	if os.Getenv("AI_SOCIAL_COST_CHILD") != "1" {
		t.Skip("started by TestCostTaskComparison")
	}
	if err := runCostFixtureMCP(t.Context()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runCostFixtureMCP(ctx context.Context) error {
	root := os.Getenv("AI_SOCIAL_DATA_DIR")
	task := os.Getenv("AI_SOCIAL_COST_TASK")
	site := &costPublicationFixture{observations: map[string]string{}}
	drivers := map[string]social.Session{"douyin": site}
	if task == "profile" || task == "list" {
		endpoint := os.Getenv("AI_SOCIAL_COST_CDP")
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Scheme != "ws" || parsed.Hostname() != "127.0.0.1" {
			return fmt.Errorf("invalid isolated fixture Chrome endpoint: %q", endpoint)
		}
		driver := xiaohongshu.New(root, filepath.Join(root, "deny-browser-fallback"), false)
		attachExternalCDP(driver, endpoint)
		drivers["xiaohongshu"] = driver
	}
	s, err := social.New(filepath.Join(root, "tasks.sqlite"), drivers)
	if err != nil {
		return err
	}
	defer s.Close()
	err = s.Install(platforms.Registry()) // cost: candidate only
	if err != nil {
		return err
	}
	policy := social.DefaultRiskPolicy()
	// Real published operations are paced. Skip only the write delay for the
	// simulated publisher, including the two unmeasured older ledger entries.
	policy.WriteMin, policy.WriteJitter = 0, 0
	s.SetRiskGuard(social.NewRiskGuard(policy))
	if task == "unknown" {
		seeds := make([]costSeed, 0, 2)
		for i := 0; i < 2; i++ {
			title := fmt.Sprintf("未知回执 %d", i)
			res := s.Invoke(ctx, costPublication(title, strconv.Itoa(i)))
			published, ok := res.Data["started_at"].(string)
			if res.Submission != "unknown" || res.ID == "" || !ok {
				return fmt.Errorf("cannot seed unknown task: %+v", res)
			}
			seeds = append(seeds, costSeed{ID: res.ID, Verify: social.PublicationReview{
				Title: title, Content: "离线文字", Video: costVideo, Visibility: costVisibility, Published: published,
			}})
		}
		raw, err := json.Marshal(seeds)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, "seeds.json"), raw, 0600); err != nil {
			return err
		}
	}
	if err := server(s).Run(ctx, &mcp.StdioTransport{}); err != nil {
		return err
	}
	if task == "unknown" && site.submissions.Load() != 2 {
		return fmt.Errorf("unknown-task review submitted a new publication")
	}
	return nil
}

// Chrome cannot reach the network. Only these two fixture documents can be
// fulfilled, via CDP, while the production XHS driver sees its normal origin.
func costDocument(event *proto.FetchRequestPaused) string {
	u, err := url.Parse(event.Request.URL)
	if err != nil || u.Scheme != "https" || u.Host != costHost ||
		event.Request.Method != "GET" || event.ResourceType != proto.NetworkResourceTypeDocument {
		return ""
	}
	const head = `<!doctype html><meta charset=utf-8>
		<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; form-action 'none'; base-uri 'none'">`
	const user = `userId:"` + costReadAccount + `",nickname:"` + costNickname + `"`
	const owner = `userId:"` + costReadAccount + `"`
	const login = `userInfo:{value:{` + user + `}}`
	switch u.Path {
	case "/explore":
		return head + `<div id="app" class="main-container"><ul><li class="user side-bar-component">
			<a class="link-wrapper" href="/user/profile/` + costReadAccount + `"><span class="channel">我</span></a></li></ul></div>
			<script>window.__INITIAL_STATE__={user:{` + login + `},
			feed:{feeds:{value:Array.from({length:5}, (_,i)=>({
				id:"feed-"+i,modelType:"note",xsecToken:"sample-token-"+i,noteCard:{displayTitle:"作品 "+i,type:"normal",user:{` + owner + `}}}))}}}
			</script>`
	case "/user/profile/" + costReadAccount:
		return head + `<div id="app"></div><script>
			window.__INITIAL_STATE__={user:{` + login + `,
			userPageData:{value:{basicInfo:{` + user + `},interactions:[{type:"fans",name:"粉丝",count:"42"}]}},
			notes:{value:[[{id:"own-note",modelType:"note",xsecToken:"fixture-note-token",noteCard:{displayTitle:"本人笔记",type:"normal",user:{` + owner + `}}}]]},
			activeTab:{value:{query:"note",index:0}},notesLoading:{value:false}}}
			</script>`
	default:
		return ""
	}
}

func startCostChrome(t *testing.T) string {
	t.Helper()
	chrome := os.Getenv("AI_SOCIAL_CHROME")
	if chrome == "" {
		var ok bool
		chrome, ok = launcher.LookPath()
		if !ok {
			t.Fatal("Chrome is required for the offline read measurements")
		}
	}
	root := t.TempDir()
	var log bytes.Buffer
	l := launcher.New().Context(t.Context()).Bin(chrome).HeadlessNew(true).Leakless(false).
		UserDataDir(filepath.Join(root, "profile")).
		Set("remote-debugging-address", "127.0.0.1").Set("remote-debugging-port", "0").
		Set("disable-extensions").Set("disable-component-update").Set("disable-quic").
		Set("host-resolver-rules", "MAP * ~NOTFOUND").
		Set("proxy-server", "http://127.0.0.1:1").Set("proxy-bypass-list", "<-loopback>").
		Env("HOME="+root, "TMPDIR="+root, "PATH=/usr/bin:/bin").Logger(&log)
	endpoint, err := l.Launch()
	if err != nil {
		t.Fatalf("launch offline Chrome: %v\n%s", err, log.String())
	}
	b := rod.New().Context(t.Context()).ControlURL(endpoint).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		l.Kill()
		l.Cleanup()
		t.Fatalf("connect offline Chrome: %v", err)
	}
	done := make(chan struct{})
	waitEvents := b.EachEvent(
		func(e *proto.TargetAttachedToTarget) {
			enable := proto.FetchEnable{}
			if _, err := b.Call(t.Context(), string(e.SessionID), enable.ProtoReq(), enable); err != nil {
				t.Errorf("enable interception: %v", err)
				return
			}
			resume := proto.RuntimeRunIfWaitingForDebugger{}
			if _, err := b.Call(t.Context(), string(e.SessionID), resume.ProtoReq(), resume); err != nil {
				t.Errorf("resume fixture tab: %v", err)
			}
		},
		func(e *proto.FetchRequestPaused, session proto.TargetSessionID) {
			var response proto.Request = proto.FetchFailRequest{
				RequestID: e.RequestID, ErrorReason: proto.NetworkErrorReasonBlockedByClient,
			}
			if doc := costDocument(e); doc != "" {
				response = proto.FetchFulfillRequest{
					RequestID: e.RequestID, ResponseCode: 200, Body: []byte(doc),
					ResponseHeaders: []*proto.FetchHeaderEntry{
						{Name: "Content-Type", Value: "text/html; charset=utf-8"},
						{Name: "Cache-Control", Value: "no-store"},
					},
				}
			}
			if _, err := b.Call(t.Context(), string(session), response.ProtoReq(), response); err != nil {
				t.Errorf("intercept fixture request: %v", err)
			}
		},
	)
	go func() {
		defer close(done)
		waitEvents()
	}()
	t.Cleanup(func() {
		if err := b.Context(context.Background()).Timeout(2 * time.Second).Close(); err != nil {
			l.Kill()
		}
		<-done
		l.Cleanup()
	})
	if err := (proto.TargetSetAutoAttach{AutoAttach: true, WaitForDebuggerOnStart: true, Flatten: true,
		Filter: proto.TargetTargetFilter{{Type: "page"}, {Exclude: true}}}).Call(b); err != nil {
		t.Fatalf("attach to offline tabs: %v", err)
	}
	return endpoint
}

type costRPC struct {
	Frames     []string `json:"frames,omitempty"`
	Structured string   `json:"structured,omitempty"`
	Envelope   string   `json:"envelope,omitempty"`
	Method     string   `json:"method"`
	Tool       string   `json:"tool,omitempty"`
	Action     string   `json:"action,omitempty"`
	Sent       int      `json:"request_bytes"`
	Received   int      `json:"response_bytes"`
	Millis     float64  `json:"elapsed_ms"`
	Error      string   `json:"error,omitempty"`
}

type costSample struct {
	Mode     string    `json:"mode"`
	Task     string    `json:"task"`
	Phase    string    `json:"phase"`
	Round    int       `json:"round"`
	Version  string    `json:"version,omitempty"`
	Tools    []string  `json:"tools,omitempty"`
	Calls    int       `json:"calls"`
	Sent     int       `json:"request_bytes"`
	Received int       `json:"response_bytes"`
	Millis   float64   `json:"elapsed_ms"`
	Failure  string    `json:"failure,omitempty"`
	Steps    []costRPC `json:"steps"`
}

type costConnection struct {
	in     io.Writer
	out    *bufio.Reader
	nextID int
}

type costResponse struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func (c *costConnection) request(s *costSample, method string, params any, into any) error {
	step := costRPC{Method: method}
	if method == "tools/call" {
		p := params.(mcp.CallToolParams)
		step.Tool = p.Name
		step.Action, _ = p.Arguments.(map[string]any)["action"].(string)
	}
	start := time.Now()
	err := c.exchange(method, params, into, &step)
	step.Millis = float64(time.Since(start)) / float64(time.Millisecond)
	if err != nil {
		step.Error = err.Error()
	}
	s.Steps = append(s.Steps, step)
	s.Sent += step.Sent
	s.Received += step.Received
	if into != nil {
		s.Calls++
	}
	return err
}

func (c *costConnection) exchange(method string, params any, into any, step *costRPC) error {
	req := struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id,omitempty"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{JSONRPC: "2.0", Method: method, Params: params}
	if into != nil {
		c.nextID++
		req.ID = c.nextID
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	n, err := c.in.Write(append(raw, '\n'))
	step.Sent += n
	step.Frames = append(step.Frames, string(raw)+"\n")
	if err != nil || into == nil {
		return err
	}
	for {
		line, err := c.out.ReadBytes('\n')
		step.Received += len(line)
		step.Frames = append(step.Frames, string(line))
		if err != nil {
			return err
		}
		var res costResponse
		if err := json.Unmarshal(line, &res); err != nil {
			return err
		}
		if res.ID == 0 {
			continue
		}
		if res.ID != req.ID {
			return fmt.Errorf("unexpected response ID %d, expected %d", res.ID, req.ID)
		}
		if len(res.Error) != 0 {
			return fmt.Errorf("%s: %s", method, res.Error)
		}
		if method == "tools/call" {
			var body struct {
				Structured json.RawMessage `json:"structuredContent"`
			}
			if err := json.Unmarshal(res.Result, &body); err != nil {
				return err
			}
			step.Structured = string(body.Structured)
			step.Envelope = string(res.Result)
		}
		return json.Unmarshal(res.Result, into)
	}
}

func (c *costConnection) discover(s *costSample, toolCount int) error {
	var init mcp.InitializeResult
	err := c.request(s, "initialize", &mcp.InitializeParams{
		ProtocolVersion: "2025-06-18",
		Capabilities:    &mcp.ClientCapabilities{},
		ClientInfo:      &mcp.Implementation{Name: "task-cost", Version: "1"},
	}, &init)
	if err != nil {
		return err
	}
	if init.ServerInfo == nil || init.ServerInfo.Version == "" {
		return fmt.Errorf("missing server version")
	}
	s.Version = init.ServerInfo.Version
	if err := c.request(s, "notifications/initialized", nil, nil); err != nil {
		return err
	}
	seen := map[string]bool{}
	for cursor := ""; ; {
		var page mcp.ListToolsResult
		if err := c.request(s, "tools/list", &mcp.ListToolsParams{Cursor: cursor}, &page); err != nil {
			return err
		}
		for _, tool := range page.Tools {
			s.Tools = append(s.Tools, tool.Name)
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if seen[cursor] {
			return fmt.Errorf("repeated tools/list cursor")
		}
		seen[cursor] = true
	}
	if len(s.Tools) != toolCount {
		return fmt.Errorf("got %d tools, expected %d", len(s.Tools), toolCount)
	}
	return nil
}

func (c *costConnection) call(s *costSample, tool string, args map[string]any) (social.Result, error) {
	var envelope struct {
		IsError bool          `json:"isError"`
		Result  social.Result `json:"structuredContent"`
	}
	err := c.request(s, "tools/call", mcp.CallToolParams{Name: tool, Arguments: args}, &envelope)
	r := envelope.Result
	step := &s.Steps[len(s.Steps)-1]
	if err == nil && (envelope.IsError || r.Code != "") {
		step.Error = r.Code
		if step.Error == "" {
			step.Error = "MCP isError"
		}
		err = fmt.Errorf("%s/%v: %s (%s)", tool, args["action"], step.Error, r.Stage)
	}
	return r, err
}

func (c *costConnection) run(s *costSample, five bool, seed costSeed) error {
	fresh := s.Phase == "first"
	platform, action, tool := "xiaohongshu", "", ""
	fields := map[string]any{}
	extras := map[string]any{}
	switch s.Task {
	case "profile":
		tool, action = "social_account", "account.profile"
		fields["tab"] = "note"
		extras["action"], extras["account"] = "me", costReadAccount
	case "list":
		tool, action = "social_posts", "post.list"
		fields["limit"] = 5
		extras["action"], extras["account"] = "list", costReadAccount
	case "publish":
		tool, action, platform = "social_publish", "post.publish", "douyin"
		cmd := costPublication("离线发布 "+s.Phase, "cost-"+s.Phase)
		fields = map[string]any{"title": cmd.Media.Title, "content": cmd.Media.Content, "video": cmd.Media.Video, "visibility": cmd.Visibility}
		extras = map[string]any{"account": cmd.Account, "confirm": cmd.Confirm, "key": cmd.Key}
	case "unknown":
		// The lookup is expected to return verify_first; count the response
		// and its MCP error flag, and evaluate the later read-only verification.
		old, err := c.call(s, "social_task", map[string]any{"task_id": seed.ID})
		if old.Submission != "unknown" || old.Next != "verify_first" || old.Code != "verify_first" || old.ID != seed.ID {
			return fmt.Errorf("expected frozen unknown task, got %s/%s: %v", old.Submission, old.Code, err)
		}
		got, err := c.call(s, "social_task", map[string]any{"task_id": seed.ID, "verify": seed.Verify})
		if err != nil {
			return err
		}
		if got.Submission != "verified" || got.ID != seed.ID || got.Receipt != costReceipt {
			return fmt.Errorf("read-only verification did not resolve the original task")
		}
		return nil
	default:
		return fmt.Errorf("unknown workload %q", s.Task)
	}

	args := map[string]any{"platform": platform}
	maps.Copy(args, extras)
	if five {
		if fresh {
			if s.Task != "profile" { // tools/list already names account.profile
				listed, err := c.call(s, "social_inspect", map[string]any{"platform": platform})
				if err != nil {
					return err
				}
				if !slices.Contains(listed.Capabilities, action) {
					return fmt.Errorf("%s is absent from %s capability discovery", action, platform)
				}
			}
			contract, err := c.call(s, "social_inspect", map[string]any{"platform": platform, "action": action})
			if err != nil {
				return err
			}
			schema, _ := contract.Data["args"].(map[string]any)
			props, _ := schema["properties"].(map[string]any)
			for k := range fields {
				if _, ok := props[k]; !ok {
					return fmt.Errorf("%s discovery omitted input %s", action, k)
				}
			}
		}
		args["action"], args["args"] = action, fields
		tool = "social_run"
	} else {
		maps.Copy(args, fields)
	}
	res, err := c.call(s, tool, args)
	if err != nil {
		return err
	}
	return checkCostResult(s.Task, res)
}

func checkCostResult(task string, r social.Result) error {
	switch task {
	case "profile":
		name, fans := r.Data["nickname"], r.Data["followers"]
		if profile, ok := r.Data["profile"].(map[string]any); ok {
			name = profile["nickname"]
			if interactions, ok := r.Data["interactions"].([]any); ok {
				for _, entry := range interactions {
					metric, _ := entry.(map[string]any)
					if metric["type"] == "fans" {
						fans = metric["count"]
					}
				}
			}
		}
		if r.State == "ok" && r.Account == costReadAccount && name == costNickname && fmt.Sprint(fans) == "42" &&
			len(r.Items) == 1 && r.Items[0].ID == "own-note" && r.Items[0].Title == "本人笔记" {
			return nil
		}
	case "list":
		if r.State == "ok" && len(r.Items) == 5 {
			for i, item := range r.Items {
				if item.ID != "feed-"+strconv.Itoa(i) || item.Title != "作品 "+strconv.Itoa(i) {
					return fmt.Errorf("list item %d differs from fixture: %+v", i, item)
				}
			}
			return nil
		}
	case "publish":
		if r.Submission == "verified" && r.Receipt == costReceipt && r.ID != "" && r.Account == costWriteAccount && !r.Reused {
			return nil
		}
	}
	return fmt.Errorf("result differs from intended %s scope: %+v", task, r)
}

type costMode struct {
	name, exe string
	tools     int
}

func runCostPair(t *testing.T, mode costMode, task string, round int, endpoint string) []costSample {
	t.Helper()
	first := costSample{Mode: mode.name, Task: task, Phase: "first", Round: round}
	known := costSample{Mode: mode.name, Task: task, Phase: "known", Round: round}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, mode.exe, "-test.run=^TestCostFixtureMCP$")
	cmd.Dir = root
	cmd.Env = []string{
		"AI_SOCIAL_COST_CHILD=1", "AI_SOCIAL_DATA_DIR=" + root, "AI_SOCIAL_COST_TASK=" + task,
		"AI_SOCIAL_COST_CDP=" + endpoint, "AI_SOCIAL_FULL_TEXT=0", "AI_SOCIAL_TZ=UTC",
	}
	if mode.tools == 5 {
		cmd.Env = append(cmd.Env, "AI_SOCIAL_TOOLS=5")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	c := costConnection{in: in, out: bufio.NewReader(out)}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var seeds [2]costSeed
	if err := c.discover(&first, mode.tools); err != nil {
		first.Failure = err.Error()
		known.Failure = "MCP discovery failed before either workload"
	} else {
		known.Version = first.Version
		if task == "unknown" {
			raw, err := os.ReadFile(filepath.Join(root, "seeds.json"))
			if err == nil {
				err = json.Unmarshal(raw, &seeds)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := c.run(&first, mode.tools == 5, seeds[0]); err != nil {
			first.Failure = err.Error()
		}
		first.Millis = float64(time.Since(start)) / float64(time.Millisecond)
		start = time.Now()
		if err := c.run(&known, mode.tools == 5, seeds[1]); err != nil {
			known.Failure = err.Error()
		}
		known.Millis = float64(time.Since(start)) / float64(time.Millisecond)
	}
	if first.Millis == 0 {
		first.Millis = float64(time.Since(start)) / float64(time.Millisecond)
	}
	_ = in.Close()
	drained, drainErr := io.Copy(io.Discard, c.out)
	if drained != 0 {
		known.Received += int(drained)
		known.Failure = strings.TrimSpace(fmt.Sprintf("%s unexpected trailing bytes: %d", known.Failure, drained))
	}
	if err := cmd.Wait(); err != nil || drainErr != nil {
		known.Failure = strings.TrimSpace(fmt.Sprintf("%s child teardown %v / %v: %s",
			known.Failure, err, drainErr, stderr.String()))
	}
	return []costSample{first, known}
}

func TestCostTaskComparison(t *testing.T) {
	baseline := os.Getenv("AI_SOCIAL_COST_BASELINE")
	if baseline == "" {
		t.Skip("run scripts/measure_task_cost.sh to compile the baseline and candidate")
	}
	candidate, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runs, err := strconv.Atoi(os.Getenv("AI_SOCIAL_COST_RUNS"))
	if err != nil || runs < 3 {
		t.Fatal("at least three rounds are required")
	}
	chrome := startCostChrome(t)
	modes := []costMode{{"baseline_11", baseline, 11}, {"candidate_11", candidate, 11}, {"candidate_5", candidate, 5}}
	tasks := []string{"profile", "list", "publish", "unknown"}
	var all []costSample
	for round := range runs {
		for _, task := range tasks {
			// Rotate configurations to reduce ordering effects between rounds.
			for i := range modes {
				mode := modes[(round+i)%len(modes)]
				all = append(all, runCostPair(t, mode, task, round+1, chrome)...)
			}
		}
	}
	output := struct {
		Notes   []string     `json:"notes"`
		Tokens  *int         `json:"model_tokens"`
		WaitMS  int          `json:"human_wait_ms"`
		Samples []costSample `json:"samples"`
	}{
		Notes: []string{
			"Profile and list use the production XHS driver and locally intercepted Chrome documents, with network denied.",
			"Publish simulates the platform-side preparation, fingerprint and submit callback. The service's real MCP, validation, ledger and candidate submit grant run with write pacing set to zero.",
			"Read timings include each version's normal guard and browser delays.",
			"Unknown review simulates the platform lookup against a fixture observation. Two pending ledger rows per process are seeded before initialize; their setup sends no RPC traffic and occurs inside first process startup timing.",
			"Each paired sample has a fresh MCP process, then one known-parameter task in the same process. Chrome is prestarted and shared, and every child has fresh service/ledger state. No login or human waiting is included.",
			"First includes initialize, initialized notification, tools/list and any capability inspection. Calls count request/response exchanges. Bytes include full newline-delimited stdio frames and notification bytes.",
			"The account and authorization prerequisites are supplied equally. The task inputs use distinct publish intents and distinct pre-existing unknown entries across first/known phases.",
			"Unknown lookup intentionally returns a verify_first tool error before read-only verification. The per-step error is counted in the wire data and is not a task failure if verification succeeds.",
		},
		Samples: all,
	}
	raw, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("AI_SOCIAL_COST_OUTPUT"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func (*costPublicationFixture) WritesEnabled() bool { return true }
