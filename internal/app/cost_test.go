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
	review                            bool
}

var costWorkloads = []costWorkload{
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
	Reused                                                    bool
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
	Mode        string    `json:"mode"`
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
	listed, err := c.call(s, "social_inspect", map[string]any{"platform": w.platform})
	if err != nil {
		return err
	}
	if !slices.Contains(listed.Capabilities, "post.publish") {
		return fmt.Errorf("post.publish is absent from %s discovery", w.platform)
	}
	contract, err := c.call(s, "social_inspect", map[string]any{"platform": w.platform, "action": "post.publish"})
	if err != nil {
		return err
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

func (c *costConnection) publish(s *costSample, w costWorkload, fields map[string]any, key string) (costResult, error) {
	return c.call(s, "social_run", map[string]any{
		"platform": w.platform, "action": "post.publish", "account": costAccount, "confirm": true,
		"key": key, "args": fields,
	})
}

func (c *costConnection) run(s *costSample, w costWorkload, fields map[string]any) (string, error) {
	res, err := c.publish(s, w, fields, s.Phase)
	if res.ID == "" || res.Platform != w.platform || res.Reused {
		return "", fmt.Errorf("expected fresh %s task: %+v (%v)", s.Phase, res, err)
	}
	if !w.review {
		if err != nil || res.Submission != "verified" || res.Receipt != costReceipt || res.Account != costAccount {
			return "", fmt.Errorf("expected verified publication: %+v (%v)", res, err)
		}
		return res.ID, nil
	}
	if res.Submission != "unknown" || res.Next != "verify_first" || res.Code != "verify_first" || res.Receipt != "" {
		return "", fmt.Errorf("expected unknown publication: %+v (%v)", res, err)
	}
	old, err := c.call(s, "social_task", map[string]any{"task_id": res.ID})
	if old.Submission != "unknown" || old.Next != "verify_first" || old.Code != "verify_first" || old.ID != res.ID {
		return "", fmt.Errorf("expected frozen unknown task: %+v (%v)", old, err)
	}
	got, err := c.call(s, "social_task", map[string]any{"task_id": res.ID, "verify": map[string]any{
		"title": fields["title"], "content": fields["content"], "video": fields["video"],
		"visibility": fields["visibility"], "published": old.Data["started_at"],
	}})
	if err != nil || got.Submission != "verified" || got.ID != res.ID || got.Receipt != costReceipt {
		return "", fmt.Errorf("review did not verify the original task: %+v (%v)", got, err)
	}
	return res.ID, nil
}

type costMode struct {
	name, exe string
}

func runCostPair(t *testing.T, mode costMode, w costWorkload, round int, root string) []costSample {
	t.Helper()
	makeSample := func(phase string) costSample {
		return costSample{Mode: mode.name, Task: w.name, Phase: phase, Round: round}
	}
	first, known, replay := makeSample("first"), makeSample("known"), makeSample("replay")
	// Each process uses an empty ledger and identical media paths. Preserve the
	// media while removing the prior process's ledger and counters.
	for _, path := range []string{"tasks.sqlite", "tasks.sqlite-wal", "tasks.sqlite-shm", "submissions"} {
		if err := os.Remove(filepath.Join(root, path)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, mode.exe, "-test.run=^TestCostFixtureMCP$")
	cmd.Dir = root
	cmd.Env = []string{
		"AI_SOCIAL_COST_CHILD=1", "AI_SOCIAL_DATA_DIR=" + root, "AI_SOCIAL_COST_WORKLOAD=" + w.name,
		"AI_SOCIAL_FULL_TEXT=0", "AI_SOCIAL_TZ=UTC", "AI_SOCIAL_TOOLS=5",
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
	firstFields, knownFields := w.inputs(root, "first"), w.inputs(root, "known")
	firstID, firstErr := func() (string, error) {
		if err := c.discover(&first); err != nil {
			return "", err
		}
		if mode.name == "v2.17.0" && first.Version != "2.17.0" {
			return "", fmt.Errorf("expected baseline 2.17.0, got %s", first.Version)
		}
		if err := c.inspect(&first, w, firstFields); err != nil {
			return "", err
		}
		return c.run(&first, w, firstFields)
	}()
	first.Millis = float64(time.Since(start)) / float64(time.Millisecond)
	known.Version, replay.Version = first.Version, first.Version
	if firstErr != nil {
		first.Failure = firstErr.Error()
		known.Failure, replay.Failure = "blocked by first phase", "blocked by first phase"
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
		if known.Failure != "" {
			replay.Failure = "blocked by known phase"
		} else {
			start = time.Now()
			r, err := c.publish(&replay, w, knownFields, "known")
			replay.Millis = float64(time.Since(start)) / float64(time.Millisecond)
			if r.ID != knownID || !r.Reused || (!w.review && (err != nil || r.Submission != "verified" || r.Receipt != costReceipt)) ||
				(w.review && r.Submission != "unknown" && (r.Submission != "verified" || r.Receipt != costReceipt)) {
				replay.Failure = fmt.Sprintf("replay did not reuse original task: %+v (%v)", r, err)
			}
		}
	}
	_ = in.Close()
	drained, drainErr := io.Copy(io.Discard, c.out)
	waitErr := cmd.Wait()
	raw, countErr := os.ReadFile(filepath.Join(root, "submissions"))
	count, parseErr := strconv.Atoi(string(raw))
	if drained != 0 || drainErr != nil || waitErr != nil || countErr != nil || parseErr != nil || count != 2 {
		replay.Failure = strings.TrimSpace(fmt.Sprintf("%s child teardown %v / %v, trailing bytes %d, submit count %q (expected 2): %s",
			replay.Failure, waitErr, drainErr, drained, raw, stderr.String()))
	} else {
		replay.Submissions = &count
	}
	return []costSample{first, known, replay}
}

func TestPublishCostMatrix(t *testing.T) {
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
	root := os.Getenv("AI_SOCIAL_COST_FIXTURE")
	modes := []costMode{{"v2.17.0", baseline}, {"candidate", candidate}}
	var all []costSample
	for round := range runs {
		for _, task := range costWorkloads {
			for i := range modes {
				mode := modes[(round+i)%len(modes)]
				all = append(all, runCostPair(t, mode, task, round+1, root)...)
			}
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
			"Both versions use the actual five-tool MCP server, capability schema and task ledger. The candidate also uses the real media snapshot and origin checks. Account identity, editor upload, platform click and observation are simulated. Neither Chrome nor account data is used.",
			"Both versions use the same synthetic PNG and MP4 bytes and paths, with the same zero artificial waiting between calls and no human waiting. Time excludes building binaries and generating media.",
			"First includes process launch, initialize, initialized notification, tools/list and capability inspection. Known measures a distinct new intent in the same process. Replay sends the same known intent and key, with two simulated clicks expected cumulatively.",
			"Review workloads measure an unknown publication, task lookup and read-only review. Expected verify_first errors count as protocol traffic and do not fail a successful review.",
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
			t.Errorf("%s/%s/%s round %d: %s", sample.Mode, sample.Task, sample.Phase, sample.Round, sample.Failure)
		}
	}
}
