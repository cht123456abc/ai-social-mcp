package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod/lib/proto"
)

func protoTargetURL(raw string) proto.TargetCreateTarget {
	return proto.TargetCreateTarget{URL: raw}
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var bin, platform, extra, wantVersion string
	var checkCollision bool
	fs.StringVar(&bin, "bin", "./bin/ai-social-mcp", "path to ai-social-mcp binary")
	fs.StringVar(&platform, "platform", "", "built-in platform to verify read-only (e.g. bilibili)")
	fs.StringVar(&extra, "extra", "", "optional Stage-1 extra CDP platform slug to verify alongside")
	fs.StringVar(&wantVersion, "version", social.Version, "expected MCP server version")
	fs.BoolVar(&checkCollision, "check-collision", true, "verify built-in platform is rejected in AI_SOCIAL_EXTRA_PLATFORMS")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(platform) == "" {
		return errors.New("-platform is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 1. Verify built-in collision guard in AI_SOCIAL_EXTRA_PLATFORMS.
	if checkCollision && slices.Contains(social.Platforms, platform) {
		bad := exec.CommandContext(ctx, bin)
		bad.Env = filteredEnv("AI_SOCIAL_EXTRA_PLATFORMS=" + platform)
		if err := bad.Run(); err == nil {
			return fmt.Errorf("collision guard failed: %s accepted in AI_SOCIAL_EXTRA_PLATFORMS", platform)
		}
		fmt.Printf("collision_guard (%s): PASS\n", platform)
	}

	// 2. Start binary in strict read-only mode across all built-in platforms.
	overrides := []string{
		"AI_SOCIAL_XHS_WRITES=0",
		"AI_SOCIAL_DOUYIN_WRITES=0",
		"AI_SOCIAL_CHANNELS_WRITES=0",
		"AI_SOCIAL_BILIBILI_WRITES=0",
		"AI_SOCIAL_X_WRITES=0",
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
		rctx, rcancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer rcancel()
		_, _, _ = callTool(rctx, sess, "social_account", map[string]any{"platform": platform, "action": "release"})
		if extra != "" {
			_, _, _ = callTool(rctx, sess, "social_account", map[string]any{"platform": extra, "action": "release"})
		}
	}()

	info := sess.InitializeResult()
	tools, err := sess.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	fmt.Printf("server: name=%s version=%s tools=%d\n", info.ServerInfo.Name, info.ServerInfo.Version, len(tools.Tools))
	if info.ServerInfo.Name != "ai-social-mcp" || info.ServerInfo.Version != wantVersion || len(tools.Tools) != 10 {
		return fmt.Errorf("unexpected server metadata: name=%s version=%s tools=%d", info.ServerInfo.Name, info.ServerInfo.Version, len(tools.Tools))
	}

	// 3. Optional Stage-1 extra platform zero-code verification.
	if extra != "" {
		eIns, d, err := callTool(ctx, sess, "social_inspect", map[string]any{"platform": extra})
		if err != nil {
			return err
		}
		eData, _ := eIns["data"].(map[string]any)
		fmt.Printf("%s.inspect (%s): source=%v mode=%v\n", extra, d, eIns["source"], eData["mode"])
		if eIns["source"] != extra+"-browser" || eData["mode"] != "browser_only" {
			return fmt.Errorf("unexpected extra inspect: %+v", eIns)
		}
		eLst, _, err := callTool(ctx, sess, "social_posts", map[string]any{"platform": extra, "account": "u1", "action": "list"})
		if err != nil {
			return err
		}
		if eLst["code"] != "unsupported" {
			return fmt.Errorf("expected unsupported on extra platform, got %+v", eLst)
		}
	}

	// 4. Built-in platform strictly read-only verification.
	ins, d, err := callTool(ctx, sess, "social_inspect", map[string]any{"platform": platform})
	if err != nil {
		return err
	}
	if code, _ := ins["code"].(string); code != "" {
		return fmt.Errorf("%s inspect failed: %+v", platform, ins)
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
	fmt.Printf("%s.inspect (%s): source=%v logged_in=%v writes=%v has_handle=%v has_nickname=%v caps=%d\n",
		platform, d, ins["source"], data["logged_in"], data["writes_enabled"], data["handle"] != "", data["nickname"] != "", len(caps))
	if data["logged_in"] != true || data["writes_enabled"] != false || acc == "" {
		return fmt.Errorf("%s not logged in or writes unexpectedly enabled: %+v", platform, ins)
	}

	me, d, err := callTool(ctx, sess, "social_account", map[string]any{"platform": platform, "account": acc, "action": "me"})
	if err != nil {
		return err
	}
	fmt.Printf("%s.me (%s): state=%v\n", platform, d, me["state"])
	if me["state"] != "ok" {
		return fmt.Errorf("%s me failed: %+v", platform, me)
	}

	lst, d, err := callTool(ctx, sess, "social_posts", map[string]any{"platform": platform, "account": acc, "action": "list", "limit": 5})
	if err != nil {
		return err
	}
	items, _ := lst["items"].([]any)
	fmt.Printf("%s.list (%s): state=%v count=%d\n", platform, d, lst["state"], len(items))
	if lst["state"] != "ok" {
		return fmt.Errorf("%s list failed: %+v", platform, lst)
	}

	if len(items) > 0 {
		first, _ := items[0].(map[string]any)
		feedID, _ := first["id"].(string)
		title, _ := first["title"].(string)
		detArgs := map[string]any{"platform": platform, "account": acc, "action": "detail", "feed_id": feedID}
		if platform == "xiaohongshu" {
			detArgs["brief"] = true
		}
		det, d, err := callTool(ctx, sess, "social_posts", detArgs)
		if err != nil {
			return err
		}
		detData, _ := det["data"].(map[string]any)
		fmt.Printf("%s.detail (%s): state=%v has_title=%v has_published=%v\n", platform, d, det["state"], detData["title"] != "", detData["published"] != "")
		if det["state"] != "ok" {
			return fmt.Errorf("%s detail failed: %+v", platform, det)
		}

		if platform != "xiaohongshu" && slices.Contains(caps, "get_note_stats") {
			stats, d, err := callTool(ctx, sess, "social_analytics", map[string]any{"platform": platform, "account": acc, "action": "note", "note_id": feedID})
			if err != nil {
				return err
			}
			statsData, _ := stats["data"].(map[string]any)
			metrics, _ := statsData["metrics"].(map[string]any)
			keys := make([]string, 0, len(metrics))
			for k := range metrics {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			fmt.Printf("%s.analytics.note (%s): state=%v metrics=%d keys=%v\n", platform, d, stats["state"], len(keys), keys)
			if stats["state"] != "ok" {
				return fmt.Errorf("%s analytics.note failed: %+v", platform, stats)
			}
		}

		if runes := []rune(title); len(runes) > 0 && slices.Contains(caps, "search_feeds") {
			kw := string(runes[:min(2, len(runes))])
			srch, d, err := callTool(ctx, sess, "social_search", map[string]any{"platform": platform, "account": acc, "keyword": kw})
			if err != nil {
				return err
			}
			sItems, _ := srch["items"].([]any)
			fmt.Printf("%s.search (%s): state=%v count=%d\n", platform, d, srch["state"], len(sItems))
			if srch["state"] != "ok" {
				return fmt.Errorf("%s search failed: %+v", platform, srch)
			}
		}
	}

	if slices.Contains(caps, "get_unread_count") {
		unread, d, err := callTool(ctx, sess, "social_notifications", map[string]any{"platform": platform, "account": acc, "action": "unread"})
		if err != nil {
			return err
		}
		fmt.Printf("%s.unread (%s): state=%v\n", platform, d, unread["state"])
		if unread["state"] != "ok" {
			return fmt.Errorf("%s unread failed: %+v", platform, unread)
		}
	}

	// Verify read-only write guard (never mutates).
	del, d, err := callTool(ctx, sess, "social_posts", map[string]any{
		"platform": platform, "account": acc, "action": "delete",
		"feed_id": "probe_guard_id", "title": "probe_guard_title", "confirm": true, "key": "verify-guard",
	})
	if err != nil {
		return err
	}
	fmt.Printf("%s.write_guard (%s): code=%v submission=%v\n", platform, d, del["code"], del["submission"])
	if (del["code"] != "permission" && del["code"] != "unsupported") || del["submission"] != "not_sent" {
		return fmt.Errorf("%s write guard unexpected: %+v", platform, del)
	}

	// Verify CDP is disabled by default and built-in smart browser capabilities are advertised.
	if slices.Contains(caps, "browser_cdp") {
		return fmt.Errorf("%s unexpectedly advertised browser_cdp when AI_SOCIAL_CDP is unset", platform)
	}
	if !slices.Contains(caps, "browser_open") || !slices.Contains(caps, "browser_snapshot") || !slices.Contains(caps, "browser_act") {
		return fmt.Errorf("%s missing built-in social_browser capabilities: %v", platform, caps)
	}
	cdpOff, d, err := callTool(ctx, sess, "social_account", map[string]any{"platform": platform, "action": "cdp"})
	if err != nil {
		return err
	}
	fmt.Printf("%s.cdp_default_off (%s): code=%v\n", platform, d, cdpOff["code"])
	if cdpOff["code"] != "permission" {
		return fmt.Errorf("%s expected permission denial when AI_SOCIAL_CDP is off, got %+v", platform, cdpOff)
	}

	// Verify built-in smart browser read-only open/snapshot/screenshot/close on the platform's official domain.
	if homeURL := platformVerifyHome(platform); homeURL != "" {
		opened, d, err := callTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "open", "url": homeURL})
		if err != nil {
			return err
		}
		fmt.Printf("%s.browser.open (%s): state=%v\n", platform, d, opened["state"])
		if opened["state"] != "ok" {
			return fmt.Errorf("%s browser open failed: %+v", platform, opened)
		}
		shot, d, err := callTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "screenshot"})
		if err != nil {
			return err
		}
		shotData, _ := shot["data"].(map[string]any)
		fmt.Printf("%s.browser.screenshot (%s): state=%v attached=%v bytes=%v\n", platform, d, shot["state"], shotData["image_attached"], shotData["image_bytes"])
		if shot["state"] != "ok" || shotData["image"] != nil || shotData["image_attached"] != true {
			return fmt.Errorf("%s browser screenshot failed or leaked base64: %+v", platform, shot)
		}
		closed, d, err := callTool(ctx, sess, "social_browser", map[string]any{"platform": platform, "action": "close"})
		if err != nil {
			return err
		}
		fmt.Printf("%s.browser.close (%s): state=%v\n", platform, d, closed["state"])
		if closed["state"] != "ok" {
			return fmt.Errorf("%s browser close failed: %+v", platform, closed)
		}
	}

	rel, d, err := callTool(ctx, sess, "social_account", map[string]any{"platform": platform, "action": "release"})
	if err != nil {
		return err
	}
	fmt.Printf("%s.release (%s): state=%v\n", platform, d, rel["state"])
	if rel["state"] != "ok" {
		return fmt.Errorf("%s release failed: %+v", platform, rel)
	}

	// Verify opt-in AI_SOCIAL_CDP=1 switch hands off 127.0.0.1 CDP and releases cleanly.
	cdpSess, err := connectMCP(ctx, bin, filteredEnv(append(slices.Clone(overrides), "AI_SOCIAL_CDP=1")...))
	if err != nil {
		return fmt.Errorf("connect mcp (cdp opt-in): %w", err)
	}
	defer cdpSess.Close()
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer rcancel()
		_, _, _ = callTool(rctx, cdpSess, "social_account", map[string]any{"platform": platform, "action": "release"})
	}()
	cdp, d, err := callTool(ctx, cdpSess, "social_account", map[string]any{"platform": platform, "action": "cdp"})
	if err != nil {
		return err
	}
	cdpData, _ := cdp["data"].(map[string]any)
	cdpURL, _ := cdpData["cdp_url"].(string)
	if !strings.HasPrefix(cdpURL, "http://127.0.0.1:") {
		return fmt.Errorf("%s non-loopback cdp_url: %q", platform, cdpURL)
	}
	resp, err := http.Get(cdpURL + "/json/version")
	if err != nil || resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s cdp /json/version failed: %v", platform, err)
	}
	resp.Body.Close()
	fmt.Printf("%s.cdp_opt_in (%s): state=%v loopback=true\n", platform, d, cdp["state"])
	return nil
}

func platformVerifyHome(platform string) string {
	switch platform {
	case "xiaohongshu":
		return "https://www.xiaohongshu.com/explore"
	case "douyin":
		return "https://creator.douyin.com/"
	case "wechat_channels":
		return "https://channels.weixin.qq.com/platform"
	case "bilibili":
		return "https://member.bilibili.com/platform/home"
	case "x":
		return "https://x.com/home"
	default:
		return ""
	}
}
