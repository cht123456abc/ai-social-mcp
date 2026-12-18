package onboard

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/creator"
	sitespkg "github.com/cht123456abc/ai-social-mcp/internal/sites"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	specpkg "github.com/cht123456abc/ai-social-mcp/sites"
	"github.com/go-rod/rod"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type verifyEvidence struct {
	Platform   string `json:"platform"`
	Mode       string `json:"mode"`
	Version    string `json:"version"`
	Summary    string `json:"summary"`
	DurationMS int64  `json:"duration_ms"`
}

func runReap(args []string) error {
	fs := flag.NewFlagSet("_reap", flag.ContinueOnError)
	var wsURL string
	var after time.Duration
	fs.StringVar(&wsURL, "ws", "", "loopback ws url")
	fs.DurationVar(&after, "after", 100*time.Second, "delay before closing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if wsURL == "" || browser.ValidateLoopbackCDP(wsURL) != nil {
		return nil
	}
	time.Sleep(after)
	b := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err := b.Timeout(3 * time.Second).Connect(); err == nil {
		_ = b.Timeout(3 * time.Second).Close()
	}
	return nil
}

func closeWarmChrome(wsURL string) {
	if wsURL == "" || browser.ValidateLoopbackCDP(wsURL) != nil {
		return
	}
	b := rod.New().ControlURL(wsURL).NoDefaultDevice()
	if err := b.Timeout(3 * time.Second).Connect(); err == nil {
		_ = b.Timeout(3 * time.Second).Close()
	}
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var platform, specPath, binPath, extra, wantVersion string
	var builtinMode bool
	fs.StringVar(&platform, "platform", "", "platform slug")
	fs.StringVar(&specPath, "spec", "", "optional path to declarative site JSON")
	fs.StringVar(&binPath, "bin", "", "optional MCP binary path for full stdio verification")
	fs.BoolVar(&builtinMode, "builtin", false, "verify built-in platform via stdio binary")
	fs.StringVar(&extra, "extra", "", "optional extra Stage-1 platform slug to verify alongside")
	fs.StringVar(&wantVersion, "version", social.Version, "expected MCP server version when -bin is set")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !specpkg.ValidSlug(platform) {
		return fmt.Errorf("invalid -platform %q", platform)
	}
	if builtinMode || strings.TrimSpace(binPath) != "" {
		if binPath == "" {
			if exe, err := os.Executable(); err == nil {
				binPath = exe
			} else {
				binPath = "./bin/ai-social-mcp"
			}
		}
		return runStdioVerify(binPath, platform, extra, wantVersion)
	}
	return runHotVerify(platform, specPath)
}

// runHotVerify validates a local declarative site JSON and executes a fast live
// read-only E2E verification directly in-process (reusing warm Chrome if available).
func runHotVerify(platform, specPath string) error {
	t0 := time.Now()
	dataDir, err := ResolveDataDir()
	if err != nil {
		return err
	}
	if specPath == "" {
		specPath = filepath.Join(dataDir, "sites", platform+".json")
	}

	var spec specpkg.Spec
	if fileExists(specPath) {
		ls, err := sitespkg.LoadLocalFile(specPath, social.IsBuiltinPlatform)
		if err != nil {
			return err
		}
		spec = ls.Spec
	} else if bspec, ok := specpkg.LookupBuiltin(platform); ok {
		spec = bspec
	} else {
		return fmt.Errorf("site spec not found at %s (and %q is not a built-in declarative site)", specPath, platform)
	}

	site, err := sitespkg.Compile(spec)
	if err != nil {
		return err
	}
	social.RegisterLocalPlatform(sitespkg.MetaFromSpec(spec))

	warmWS := loadWarmWS(dataDir, platform)
	defer func() {
		if warmWS != "" {
			closeWarmChrome(warmWS)
			clearWarmWS(dataDir, platform)
		}
	}()

	d := creator.New(site, dataDir, os.Getenv("AI_SOCIAL_CHROME"), false)
	if warmWS != "" {
		d.SetExternalCDP(warmWS)
	}

	tmpDB := filepath.Join(os.TempDir(), fmt.Sprintf("aisocial-verify-%s-%d.sqlite", platform, time.Now().UnixNano()))
	defer os.Remove(tmpDB)

	s, err := social.New(tmpDB, map[string]social.Driver{platform: d})
	if err != nil {
		return err
	}
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var parts []string
	tStep := time.Now()
	ins := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: social.Inspect})
	insDur := time.Since(tStep).Round(10 * time.Millisecond)
	fmt.Printf("%s.inspect (%s): source=%s logged_in=%v writes=%v has_handle=%v caps=%d\n",
		platform, insDur, ins.Source, ins.Data["logged_in"], ins.Data["writes_enabled"], ins.Data["handle"] != "", len(ins.Capabilities))
	if ins.Code != "" || ins.Data["logged_in"] != true || ins.Data["writes_enabled"] != false || ins.Account == "" {
		return fmt.Errorf("%s inspect failed or not logged in: %+v", platform, ins)
	}
	parts = append(parts, fmt.Sprintf("`%s.inspect` %s", platform, insDur))

	tStep = time.Now()
	me := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_my_profile"})
	meDur := time.Since(tStep).Round(10 * time.Millisecond)
	fmt.Printf("%s.me (%s): state=%s\n", platform, meDur, me.State)
	if me.Code != "" {
		return fmt.Errorf("%s me failed: %+v", platform, me)
	}

	tStep = time.Now()
	lst := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "list_feeds", Limit: 5})
	lstDur := time.Since(tStep).Round(10 * time.Millisecond)
	fmt.Printf("%s.list (%s): state=%s count=%d\n", platform, lstDur, lst.State, len(lst.Items))
	if lst.Code != "" {
		return fmt.Errorf("%s list failed: %+v", platform, lst)
	}
	parts = append(parts, fmt.Sprintf("`%s.list` %s (count=%d)", platform, lstDur, len(lst.Items)))

	if len(lst.Items) > 0 {
		first := lst.Items[0]
		det := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_feed_detail", Feed: first.ID})
		if det.Code != "" {
			return fmt.Errorf("%s detail failed: %+v", platform, det)
		}
		stats := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_note_stats", Feed: first.ID})
		if stats.Code != "" {
			return fmt.Errorf("%s stats failed: %+v", platform, stats)
		}
		fmt.Printf("%s.detail+stats: state=ok\n", platform)
	}

	if slices.Contains(ins.Capabilities, "get_unread_count") {
		tStep = time.Now()
		unread := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform, Account: ins.Account}, Op: "get_unread_count"})
		uDur := time.Since(tStep).Round(10 * time.Millisecond)
		fmt.Printf("%s.unread (%s): state=%s\n", platform, uDur, unread.State)
		if unread.Code != "" {
			return fmt.Errorf("%s unread failed: %+v", platform, unread)
		}
		parts = append(parts, fmt.Sprintf("`%s.unread` %s", platform, uDur))
	}

	// Verify read-only write guard and CDP default off
	del := s.Invoke(ctx, social.Command{
		Scope: social.Scope{Platform: platform, Account: ins.Account, Confirm: true, Key: "verify-guard"},
		Op:    "delete_post",
		Feed:  "guard_id",
		Patch: &social.Edit{Title: "guard"},
	})
	if (del.Code != "permission" && del.Code != "unsupported") || del.Submission != "not_sent" {
		return fmt.Errorf("%s write guard unexpected: %+v", platform, del)
	}
	cdpOff := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "browser_cdp"})
	if cdpOff.Code != "permission" {
		return fmt.Errorf("%s expected cdp permission denial, got %+v", platform, cdpOff)
	}
	fmt.Printf("%s.guards: write_guard=%s cdp_default_off=permission\n", platform, del.Code)

	// Verify built-in smart browser open + screenshot + close
	if homeURL := spec.VerifyHomeURL(); homeURL != "" {
		opened := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "browser_open", Browser: social.Browser{URL: homeURL}})
		if opened.Code != "" {
			return fmt.Errorf("%s browser open failed: %+v", platform, opened)
		}
		shot := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "browser_screenshot"})
		if shot.Code != "" {
			return fmt.Errorf("%s browser screenshot failed: %+v", platform, shot)
		}
		closed := s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "browser_close"})
		if closed.Code != "" {
			return fmt.Errorf("%s browser close failed: %+v", platform, closed)
		}
		fmt.Printf("%s.browser: open+screenshot+close=ok\n", platform)
	}

	_ = s.Invoke(ctx, social.Command{Scope: social.Scope{Platform: platform}, Op: "release_session"})

	total := time.Since(t0).Round(10 * time.Millisecond)
	fmt.Printf("HOT_VERIFY PASS (%s): %s (total %s)\n", platform, strings.Join(parts, ", "), total)

	ev := verifyEvidence{
		Platform:   platform,
		Mode:       "hot_declarative",
		Version:    social.Version,
		Summary:    strings.Join(parts, "、"),
		DurationMS: total.Milliseconds(),
	}
	if raw, err := json.MarshalIndent(ev, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dataDir, "sites", ".verify-"+platform+".json"), raw, 0600)
	}
	return nil
}

func filteredEnv(overrides ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "AI_SOCIAL_") {
			if strings.HasPrefix(entry, "AI_SOCIAL_CHROME=") || strings.HasPrefix(entry, "AI_SOCIAL_DATA_DIR=") {
				env = append(env, entry)
			}
			continue
		}
		env = append(env, entry)
	}
	return append(env, overrides...)
}

func connectMCP(ctx context.Context, bin string, env []string) (*mcp.ClientSession, error) {
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = env
	client := mcp.NewClient(&mcp.Implementation{Name: "ai-social-onboard", Version: social.Version}, nil)
	return client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
}

func callMCPTool(ctx context.Context, sess *mcp.ClientSession, name string, args map[string]any) (map[string]any, time.Duration, error) {
	t0 := time.Now()
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	dur := time.Since(t0).Round(10 * time.Millisecond)
	if err != nil {
		return nil, dur, fmt.Errorf("%s: %w", name, err)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return nil, dur, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, dur, err
	}
	return out, dur, nil
}

// runStdioVerify verifies a built binary over real MCP stdio transport.
func runStdioVerify(bin, platform, extra, wantVersion string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if social.IsBuiltinPlatform(platform) {
		bad := exec.CommandContext(ctx, bin)
		bad.Env = filteredEnv("AI_SOCIAL_EXTRA_PLATFORMS=" + platform)
		if err := bad.Run(); err == nil {
			return fmt.Errorf("collision guard failed: %s accepted in AI_SOCIAL_EXTRA_PLATFORMS", platform)
		}
		fmt.Printf("collision_guard (%s): PASS\n", platform)
	}

	overrides := make([]string, 0, len(social.BuiltinPlatforms)+1)
	for _, meta := range social.BuiltinPlatforms {
		overrides = append(overrides, meta.EnvPrefix+"_WRITES=0")
	}
	if extra != "" {
		overrides = append(overrides, "AI_SOCIAL_EXTRA_PLATFORMS="+extra)
	}
	sess, err := connectMCP(ctx, bin, filteredEnv(overrides...))
	if err != nil {
		return fmt.Errorf("connect mcp: %w", err)
	}
	defer sess.Close()
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_, _, _ = callMCPTool(rctx, sess, "social_account", map[string]any{"platform": platform, "action": "release"})
		if extra != "" {
			_, _, _ = callMCPTool(rctx, sess, "social_account", map[string]any{"platform": extra, "action": "release"})
		}
	}()

	info := sess.InitializeResult()
	tools, err := sess.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	fmt.Printf("server: name=%s version=%s tools=%d\n", info.ServerInfo.Name, info.ServerInfo.Version, len(tools.Tools))
	if info.ServerInfo.Name != "ai-social-mcp" || (wantVersion != "" && info.ServerInfo.Version != wantVersion) || len(tools.Tools) != 10 {
		return fmt.Errorf("unexpected server metadata: name=%s version=%s tools=%d", info.ServerInfo.Name, info.ServerInfo.Version, len(tools.Tools))
	}

	if extra != "" {
		eIns, d, err := callMCPTool(ctx, sess, "social_inspect", map[string]any{"platform": extra})
		if err != nil {
			return err
		}
		eData, _ := eIns["data"].(map[string]any)
		fmt.Printf("%s.inspect (%s): source=%v mode=%v\n", extra, d, eIns["source"], eData["mode"])
		if eIns["source"] != extra+"-browser" || eData["mode"] != "browser_only" {
			return fmt.Errorf("unexpected extra inspect: %+v", eIns)
		}
	}

	ins, d, err := callMCPTool(ctx, sess, "social_inspect", map[string]any{"platform": platform})
	if err != nil {
		return err
	}
	acc, _ := ins["account"].(string)
	data, _ := ins["data"].(map[string]any)
	rawCaps, _ := ins["capabilities"].([]any)
	caps := make([]string, 0, len(rawCaps))
	for _, c := range rawCaps {
		if s, ok := c.(string); ok {
			caps = append(caps, s)
		}
	}
	fmt.Printf("%s.inspect (%s): source=%v logged_in=%v writes=%v has_handle=%v caps=%d\n",
		platform, d, ins["source"], data["logged_in"], data["writes_enabled"], data["handle"] != "", len(caps))
	if ins["code"] != nil && ins["code"] != "" {
		return fmt.Errorf("%s inspect failed: %+v", platform, ins)
	}
	if data["logged_in"] != true || data["writes_enabled"] != false || acc == "" {
		return fmt.Errorf("%s not logged in or writes enabled: %+v", platform, ins)
	}

	me, d, err := callMCPTool(ctx, sess, "social_account", map[string]any{"platform": platform, "account": acc, "action": "me"})
	if err != nil || me["state"] != "ok" {
		return fmt.Errorf("%s me failed: err=%v res=%+v", platform, err, me)
	}
	fmt.Printf("%s.me (%s): state=ok\n", platform, d)

	lst, d, err := callMCPTool(ctx, sess, "social_posts", map[string]any{"platform": platform, "account": acc, "action": "list", "limit": 5})
	if err != nil || lst["state"] != "ok" {
		return fmt.Errorf("%s list failed: err=%v res=%+v", platform, err, lst)
	}
	items, _ := lst["items"].([]any)
	fmt.Printf("%s.list (%s): state=ok count=%d\n", platform, d, len(items))

	if slices.Contains(caps, "get_unread_count") {
		unread, d, err := callMCPTool(ctx, sess, "social_notifications", map[string]any{"platform": platform, "account": acc, "action": "unread"})
		if err != nil || unread["state"] != "ok" {
			return fmt.Errorf("%s unread failed: err=%v res=%+v", platform, err, unread)
		}
		fmt.Printf("%s.unread (%s): state=ok\n", platform, d)
	}

	del, d, err := callMCPTool(ctx, sess, "social_posts", map[string]any{
		"platform": platform, "account": acc, "action": "delete",
		"feed_id": "guard_id", "title": "guard_title", "confirm": true, "key": "verify-guard",
	})
	if err != nil || (del["code"] != "permission" && del["code"] != "unsupported") || del["submission"] != "not_sent" {
		return fmt.Errorf("%s write_guard failed: err=%v res=%+v", platform, err, del)
	}
	fmt.Printf("%s.write_guard (%s): code=%v submission=%v\n", platform, d, del["code"], del["submission"])

	cdpOff, d, err := callMCPTool(ctx, sess, "social_account", map[string]any{"platform": platform, "action": "cdp"})
	if err != nil || cdpOff["code"] != "permission" {
		return fmt.Errorf("%s cdp_default_off failed: err=%v res=%+v", platform, err, cdpOff)
	}
	fmt.Printf("%s.cdp_default_off (%s): code=%v\n", platform, d, cdpOff["code"])

	if meta, ok := social.LookupPlatform(platform); ok && meta.VerifyHome != "" {
		opened, d, err := callMCPTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "open", "url": meta.VerifyHome})
		if err != nil || opened["state"] != "ok" {
			return fmt.Errorf("%s browser.open failed: err=%v res=%+v", platform, err, opened)
		}
		fmt.Printf("%s.browser.open (%s): state=ok\n", platform, d)
		shot, d, err := callMCPTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "screenshot"})
		if err != nil || shot["state"] != "ok" {
			return fmt.Errorf("%s browser.screenshot failed: err=%v res=%+v", platform, err, shot)
		}
		shotData, _ := shot["data"].(map[string]any)
		fmt.Printf("%s.browser.screenshot (%s): attached=%v bytes=%v\n", platform, d, shotData["image_attached"], shotData["image_bytes"])
		_, _, _ = callMCPTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "close"})
	}

	_, _, _ = callMCPTool(ctx, sess, "social_account", map[string]any{"platform": platform, "action": "release"})

	// Verify AI_SOCIAL_CDP=1 opt-in
	cdpSess, err := connectMCP(ctx, bin, filteredEnv(append(slices.Clone(overrides), "AI_SOCIAL_CDP=1")...))
	if err != nil {
		return err
	}
	defer cdpSess.Close()
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_, _, _ = callMCPTool(rctx, cdpSess, "social_account", map[string]any{"platform": platform, "action": "release"})
	}()
	cdp, d, err := callMCPTool(ctx, cdpSess, "social_account", map[string]any{"platform": platform, "action": "cdp"})
	if err != nil {
		return err
	}
	cdpData, _ := cdp["data"].(map[string]any)
	cdpURL, _ := cdpData["cdp_url"].(string)
	if !strings.HasPrefix(cdpURL, "http://127.0.0.1:") {
		return errors.New("non-loopback cdp_url")
	}
	resp, err := http.Get(cdpURL + "/json/version")
	if err != nil || resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cdp /json/version failed: %v", err)
	}
	resp.Body.Close()
	fmt.Printf("%s.cdp_opt_in (%s): state=ok loopback=true\n", platform, d)
	return nil
}
