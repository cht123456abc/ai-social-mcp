package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func verifySurface(ctx context.Context, sess *mcp.ClientSession, wantVersion string) error {
	info := sess.InitializeResult()
	if info.ServerInfo == nil || info.ServerInfo.Name != "ai-social-mcp" || info.ServerInfo.Version != wantVersion {
		return fmt.Errorf("expected ai-social-mcp version %s", wantVersion)
	}
	var names []string
	seen := map[string]bool{}
	for cursor := ""; ; {
		page, err := sess.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return fmt.Errorf("list MCP tools: %w", err)
		}
		for _, tool := range page.Tools {
			names = append(names, tool.Name)
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if seen[cursor] {
			return errors.New("tools/list repeated a cursor")
		}
		seen[cursor] = true
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"social_browser", "social_connect", "social_inspect", "social_run", "social_task"}) {
		return errors.New("unexpected MCP tool set")
	}
	return nil
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var bin, platform, wantVersion string
	fs.StringVar(&bin, "bin", "./bin/ai-social-mcp", "path to ai-social-mcp binary")
	fs.StringVar(&platform, "platform", "", "registered platform or platform:profile")
	fs.StringVar(&wantVersion, "version", social.Version, "expected MCP server version")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(platform) == "" || fs.NArg() != 0 {
		return errors.New("-platform is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sess, err := connectMCP(ctx, bin, filteredEnv())
	if err != nil {
		return fmt.Errorf("connect MCP: %w", err)
	}
	defer sess.Close()
	if err := verifySurface(ctx, sess, wantVersion); err != nil {
		return err
	}
	return verifyPlatform(ctx, sess, platform)
}

func verifyPlatform(ctx context.Context, sess *mcp.ClientSession, platform string) (err error) {
	discovery, err := inspect(ctx, sess, map[string]any{"platform": platform})
	if err != nil {
		return err
	}
	if err := discovery.check("discover platform"); err != nil {
		return err
	}
	defer releaseSession(sess, platform, &err)
	fmt.Printf("server: name=ai-social-mcp version=%s tools=5\n", sess.InitializeResult().ServerInfo.Version)
	fmt.Printf("discovery: state=ok capabilities=%d\n", len(discovery.Capabilities))

	cdp, err := inspect(ctx, sess, map[string]any{"platform": platform, "session": "cdp"})
	if err != nil {
		return err
	}
	if cdp.Code != "permission" || cdp.Data["ws_url"] != nil {
		return errors.New("expected CDP to be disabled")
	}
	fmt.Println("cdp_default_off: PASS")

	identity, err := inspect(ctx, sess, map[string]any{"platform": platform, "live": true})
	if err != nil {
		return err
	}
	if err := identity.check("verify identity"); err != nil {
		return err
	}
	if identity.Account == "" || identity.Data["logged_in"] != true || identity.Data["writes_enabled"] == true {
		return errors.New("read-only identity could not be verified")
	}
	fmt.Println("identity: verified")
	return nil
}
