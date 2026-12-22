package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed probe.js
var probeLib string

func parseOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("expected an HTTP(S) URL without credentials, query, or fragment")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func validCDPEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "ws" || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
		port, err := strconv.Atoi(u.Port())
		return err == nil && port > 0 && port <= 65535
	default:
		return false
	}
}

func evalProbe(page *rod.Page, origin string) (map[string]any, error) {
	v, err := page.Timeout(15*time.Second).Eval(probeLib, origin)
	if err != nil {
		return nil, errors.New("could not inspect page structure")
	}
	var out map[string]any
	if err := v.Value.Unmarshal(&out); err != nil {
		return nil, errors.New("could not decode page structure")
	}
	if out["same_origin"] != true {
		return nil, errors.New("page left the registered origin")
	}
	return out, nil
}

func runProbe(args []string) (err error) {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	var bin, platform, target string
	var settle time.Duration
	fs.StringVar(&bin, "bin", "./bin/ai-social-mcp", "path to ai-social-mcp binary")
	fs.StringVar(&platform, "platform", "", "registered platform or platform:profile")
	fs.StringVar(&target, "home", "", "optional same-origin page URL")
	fs.DurationVar(&settle, "settle", 2*time.Second, "time for the page to settle")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(platform) == "" || fs.NArg() != 0 {
		return errors.New("-platform is required")
	}
	if settle < 0 || settle > 30*time.Second {
		return errors.New("-settle must be between 0 and 30s")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sess, err := connectMCP(ctx, bin, filteredEnv("AI_SOCIAL_CDP=1"))
	if err != nil {
		return fmt.Errorf("connect MCP: %w", err)
	}
	defer sess.Close()
	discovery, err := inspect(ctx, sess, map[string]any{"platform": platform})
	if err != nil {
		return err
	}
	if err := discovery.check("discover platform"); err != nil {
		return err
	}
	home, _ := discovery.Data["home"].(string)
	origin, err := parseOrigin(home)
	if err != nil {
		return errors.New("platform discovery did not provide an official home")
	}
	if target == "" {
		target = home
	}
	targetOrigin, err := parseOrigin(target)
	if err != nil {
		return err
	}
	if targetOrigin != origin {
		return errors.New("-home must use the registered origin")
	}

	defer releaseSession(sess, platform, &err)
	cdp, err := inspect(ctx, sess, map[string]any{"platform": platform, "session": "cdp"})
	if err != nil {
		return err
	}
	if err := cdp.check("open CDP"); err != nil {
		return err
	}
	wsURL, _ := cdp.Data["ws_url"].(string)
	if !validCDPEndpoint(wsURL) {
		return errors.New("expected a loopback WebSocket endpoint")
	}
	remote := rod.New().Context(ctx).ControlURL(wsURL).NoDefaultDevice()
	if err := remote.Connect(); err != nil {
		return errors.New("could not connect to loopback CDP")
	}
	page, err := remote.Page(proto.TargetCreateTarget{})
	if err != nil {
		return errors.New("could not create probe tab")
	}
	defer page.Close()
	if err := page.Timeout(30 * time.Second).Navigate(target); err != nil {
		return errors.New("could not open probe page")
	}
	timer := time.NewTimer(settle)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	snapshot, err := evalProbe(page, origin)
	if err != nil {
		return err
	}
	snapshot["platform"] = platform
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(snapshot)
}
