package app

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const (
	costReadAccount = "cost-read"
	costHost        = "demo.example"
)

// The isolated Chrome can load only the synthetic account document.
func costDocument(event *proto.FetchRequestPaused) string {
	u, err := url.Parse(event.Request.URL)
	if err != nil || u.Scheme != "https" || u.Host != costHost || u.Path != "/explore" ||
		event.Request.Method != "GET" || event.ResourceType != proto.NetworkResourceTypeDocument {
		return ""
	}
	return "<!doctype html><body data-owner='" + costReadAccount + "'></body>"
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
	endpoint, err := browser.Launch(l)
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
