package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	costAccount = "offline-account"
	costReceipt = "offline-post"
	costContent = "离线文字"
)

type costWorkload struct {
	name, platform, asset, visibility string
	review, handoff                   bool
}

func (w costWorkload) account() string {
	if w.platform == "x" {
		return "@offline"
	}
	return costAccount
}

var costWorkloads = []costWorkload{
	{name: "x_text", platform: "x"},
	{name: "x_review", platform: "x", review: true},
	{name: "x_handoff", platform: "x", handoff: true},
	{name: "xhs_image", platform: "xiaohongshu", asset: "image.png", visibility: "仅自己可见"},
	{name: "xhs_video", platform: "xiaohongshu", asset: "video.mp4", visibility: "仅自己可见"},
	{name: "wechat_video", platform: "wechat_channels", asset: "video.mp4", visibility: "公开可见"},
	{name: "douyin_video", platform: "douyin", asset: "video.mp4", visibility: "仅自己可见"},
	{name: "douyin_review", platform: "douyin", asset: "video.mp4", visibility: "仅自己可见", review: true},
	{name: "wechat_review", platform: "wechat_channels", asset: "video.mp4", visibility: "公开可见", review: true},
}

type costResult struct {
	ID                                                        string `json:"task_id"`
	Platform, Account, Submission, Next, Code, Stage, Receipt string
	Capabilities                                              []string
	Data                                                      map[string]any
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
	Task        string    `json:"task"`
	Phase       string    `json:"phase"`
	Round       int       `json:"round"`
	Version     string    `json:"version,omitempty"`
	Tools       []string  `json:"tools,omitempty"`
	Calls       int       `json:"calls"`
	Sent        int       `json:"request_bytes"`
	Received    int       `json:"response_bytes"`
	Millis      float64   `json:"elapsed_ms"`
	Failure     string    `json:"failure,omitempty"`
	Steps       []costRPC `json:"steps"`
	Submissions *int      `json:"cumulative_submissions,omitempty"`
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

func (c *costConnection) discover(s *costSample) error {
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
	slices.Sort(s.Tools)
	if !slices.Equal(s.Tools, []string{"social_browser", "social_connect", "social_inspect", "social_run", "social_task"}) {
		return fmt.Errorf("unexpected tools: %v", s.Tools)
	}
	return nil
}

func (c *costConnection) call(s *costSample, tool string, args map[string]any) (costResult, error) {
	var envelope struct {
		IsError bool       `json:"isError"`
		Result  costResult `json:"structuredContent"`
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

func (w costWorkload) inputs(root, phase string) map[string]any {
	if w.platform == "x" {
		return map[string]any{"content": costContent + " " + phase}
	}
	asset := filepath.Join(root, "media", w.asset)
	fields := map[string]any{"title": "离线发布 " + phase, "content": costContent, "visibility": w.visibility}
	if w.asset == "image.png" {
		fields["images"] = []string{asset}
	} else {
		fields["video"] = asset
	}
	return fields
}

func (c *costConnection) inspect(s *costSample, w costWorkload, fields map[string]any) error {
	contract, err := c.call(s, "social_inspect", map[string]any{"platform": w.platform, "action": "post.publish", "live": true})
	if err != nil {
		return err
	}
	if contract.Account != w.account() || contract.Data["writes_enabled"] != true || contract.Data["version"] != s.Version {
		return fmt.Errorf("incomplete runtime inspection for %s", w.platform)
	}
	schema, _ := contract.Data["args"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	for k := range fields {
		if _, ok := props[k]; !ok {
			return fmt.Errorf("post.publish discovery omitted input %s", k)
		}
	}
	return nil
}

func (c *costConnection) run(s *costSample, w costWorkload, fields map[string]any) (string, error) {
	res, err := c.call(s, "social_run", map[string]any{
		"platform": w.platform, "action": "post.publish", "account": w.account(), "confirm": true, "args": fields,
	})
	if w.handoff {
		grant, _ := res.Data["grant"].(string)
		if res.Submission != "not_sent" || res.Next != "act" || grant == "" || res.Code != "page_changed" {
			return "", fmt.Errorf("handoff not offered: %v", err)
		}
		for _, a := range []map[string]any{
			{"action": "snapshot"},
			{"action": "act", "ref": "1", "op": "type", "text": fields["content"]},
			{"action": "submit", "ref": "2", "op": "click"},
			{"action": "verify", "text": costStatus, "url": "https://x.com/offline"},
		} {
			a["platform"], a["grant"] = w.platform, grant
			res, err = c.call(s, "social_browser", a)
			if a["action"] == "submit" {
				if res.Submission != "unknown" || res.Next != "verify_first" {
					return "", fmt.Errorf("expected read-only review")
				}
			} else if err != nil {
				return "", err
			}
		}
		if res.Next != "deliver_then_repair" || res.Data["repair_path"] == nil {
			return "", fmt.Errorf("missing repair evidence")
		}
	}
	if res.ID == "" || res.Platform != w.platform {
		return "", fmt.Errorf("expected fresh %s task: %+v (%v)", s.Phase, res, err)
	}
	receipt := costReceipt
	if w.platform == "x" {
		receipt = costStatus
	}
	if !w.review {
		if w.handoff {
			receipt = "smart_96313224ccd82aec1b16c10fa840c137"
		}
		if err != nil || res.Submission != "verified" || res.Receipt != receipt || res.Account != w.account() {
			return "", fmt.Errorf("expected verified publication: %+v (%v)", res, err)
		}
		return res.ID, nil
	}
	if res.Submission != "unknown" || res.Next != "verify_first" || res.Code != "verify_first" || res.Receipt != "" {
		return "", fmt.Errorf("expected unknown publication: %+v (%v)", res, err)
	}
	old, err := c.call(s, "social_task", map[string]any{"task_id": res.ID})
	if old.Submission != "unknown" || old.Next != "verify_first" || old.Code != "verify_first" || old.ID != res.ID {
		return "", fmt.Errorf("expected unknown task: %+v (%v)", old, err)
	}
	verify := map[string]any{
		"title": fields["title"], "content": fields["content"], "video": fields["video"],
		"visibility": fields["visibility"], "published": old.Data["started_at"],
	}
	if w.platform == "x" {
		verify = map[string]any{"content": fields["content"], "id": costStatus}
	}
	got, err := c.call(s, "social_task", map[string]any{"task_id": res.ID, "verify": verify})
	if err != nil || got.Submission != "verified" || got.ID != res.ID || got.Receipt != receipt {
		return "", fmt.Errorf("review did not verify the original task: %+v (%v)", got, err)
	}
	return res.ID, nil
}

func startCostProcess(t *testing.T, exe string, w costWorkload, root string) (*costConnection, time.Time, func(int) (int, error)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestCostFixtureMCP$")
	cmd.Dir = root
	cmd.Env = []string{
		"AI_SOCIAL_COST_CHILD=1", "AI_SOCIAL_DATA_DIR=" + root, "AI_SOCIAL_COST_WORKLOAD=" + w.name,
		"AI_SOCIAL_TZ=UTC",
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
	started := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return &c, started, func(expected int) (int, error) {
		_ = in.Close()
		drained, drainErr := io.Copy(io.Discard, c.out)
		waitErr := cmd.Wait()
		raw, countErr := os.ReadFile(filepath.Join(root, "submissions"))
		count, parseErr := strconv.Atoi(string(raw))
		if drained != 0 || drainErr != nil || waitErr != nil || countErr != nil || parseErr != nil || count != expected {
			return 0, fmt.Errorf("child teardown %v / %v, trailing bytes %d, submit count %q (expected %d): %s",
				waitErr, drainErr, drained, raw, expected, stderr.String())
		}
		return count, nil
	}
}

func runCostPair(t *testing.T, exe string, w costWorkload, round int, root string) []costSample {
	t.Helper()
	makeSample := func(phase string) costSample {
		return costSample{Task: w.name, Phase: phase, Round: round}
	}
	first, known := makeSample("first"), makeSample("known")
	// Never remove files in the caller's fixture directory.
	media := filepath.Join(root, "media")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(root, "media"), os.DirFS(media)); err != nil {
		t.Fatal(err)
	}
	c, start, stop := startCostProcess(t, exe, w, root)
	firstFields, knownFields := w.inputs(root, "first"), w.inputs(root, "known")
	firstID, firstErr := func() (string, error) {
		if err := c.discover(&first); err != nil {
			return "", err
		}
		if err := c.inspect(&first, w, firstFields); err != nil {
			return "", err
		}
		return c.run(&first, w, firstFields)
	}()
	first.Millis = float64(time.Since(start)) / float64(time.Millisecond)
	known.Version = first.Version
	if firstErr != nil {
		first.Failure = firstErr.Error()
		known.Failure = "blocked by first phase"
	} else {
		start = time.Now()
		knownID, knownErr := c.run(&known, w, knownFields)
		known.Millis = float64(time.Since(start)) / float64(time.Millisecond)
		switch {
		case knownErr != nil:
			known.Failure = knownErr.Error()
		case knownID == firstID:
			known.Failure = "distinct intents returned the same task ID"
		}

	}
	if count, err := stop(2); err != nil {
		known.Failure = strings.TrimSpace(known.Failure + " " + err.Error())
	} else {
		known.Submissions = &count
	}
	return []costSample{first, known}
}

func TestPublishCostMatrix(t *testing.T) {
	root := os.Getenv("AI_SOCIAL_COST_FIXTURE")
	if root == "" {
		t.Skip("run scripts/measure_task_cost.sh")
	}
	candidate, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runs, err := strconv.Atoi(os.Getenv("AI_SOCIAL_COST_RUNS"))
	if err != nil || runs < 3 {
		t.Fatal("at least three rounds are required")
	}
	var all []costSample
	for round := range runs {
		for _, task := range costWorkloads {
			all = append(all, runCostPair(t, candidate, task, round+1, root)...)
		}
	}
	output := struct {
		Notes       []string     `json:"notes"`
		ModelTokens *int         `json:"model_billed_tokens"`
		WaitMS      int          `json:"human_wait_ms"`
		Docs        int          `json:"extra_docs_read"`
		Samples     []costSample `json:"samples"`
	}{
		Notes: []string{
			"Uses the five-tool MCP server, capability schema, task ledger, media snapshot and origin checks. Account identity, editor upload, platform click and observation are simulated. Neither Chrome nor account data is used.",
			"Media runs use the same synthetic PNG and MP4 bytes in separate directories, with the same zero artificial waiting between calls and no human waiting. Time excludes building binaries and generating media.",
			"First includes process launch, initialize, initialized notification, tools/list and capability inspection. Known measures a distinct new intent in the same process.",
			"Review workloads measure an unknown publication, task lookup and read-only review. Expected verify_first errors count as protocol traffic and do not fail a successful review.",
			"X handoff simulates page controls and a receipt. The service owns the grant, submission journal and repair path.",
			"Calls count request/response exchanges. Bytes include full newline-delimited stdio frames and notification bytes. Synthetic task inputs and outputs are stripped from the final report.",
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
	for _, sample := range all {
		if sample.Failure != "" {
			t.Errorf("%s/%s round %d: %s", sample.Task, sample.Phase, sample.Round, sample.Failure)
		}
	}
}

// Replace the stale editor in a fresh process. Only a distinct new intent
// runs through the repaired path, and the delivered task stays read-only.
func TestRepairAcrossProcesses(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	var original string
	for round, name := range []string{"x_handoff", "x_text"} {
		idx := slices.IndexFunc(costWorkloads, func(w costWorkload) bool { return w.name == name })
		w := costWorkloads[idx]
		c, start, stop := startCostProcess(t, exe, w, root)
		func() {
			defer func() {
				if _, err := stop(1); err != nil {
					t.Error(err)
				}
			}()
			sample := costSample{Phase: name}
			if err := c.discover(&sample); err != nil {
				t.Fatal(err)
			}
			if original != "" {
				r, err := c.call(&sample, "social_task", map[string]any{"task_id": original})
				if err != nil || r.ID != original || r.Next != "deliver_then_repair" || r.Submission != "verified" || r.Data["repair_path"] == nil {
					t.Fatal(r, err)
				}
			}
			id, err := c.run(&sample, w, w.inputs(root, []string{"first", "known"}[round]))
			if err != nil || id == original {
				t.Fatal(id, err)
			}
			t.Log(name, time.Since(start))
			original = id
		}()
	}
}
