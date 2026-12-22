// Package testutil provides offline fixtures for internal tests.
package testutil

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/go-rod/rod/lib/proto"
)

// RodTarget backs a Rod Page with a synthetic Target.getTargetInfo response.
// It cannot navigate, execute JavaScript, or open a browser or network connection.
type RodTarget struct {
	Page *rod.Page
	mu   sync.Mutex
	url  string
}

func NewRodTarget(ctx context.Context, url string) *RodTarget {
	target := &RodTarget{url: url}
	remote := rod.New().Context(ctx).Client(target).ControlURL("").NoDefaultDevice()
	if err := remote.Connect(); err != nil {
		panic(err)
	}
	page, err := remote.PageFromTarget("offline-target")
	if err != nil {
		panic(err)
	}
	target.Page = page
	return target
}

func (t *RodTarget) SetURL(url string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.url = url
}

func (*RodTarget) Event() <-chan *cdp.Event {
	events := make(chan *cdp.Event)
	close(events)
	return events
}

func (t *RodTarget) Call(ctx context.Context, _, method string, _ any) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch method {
	case "Target.setDiscoverTargets", "Page.enable":
		return []byte("{}"), nil
	case "Target.attachToTarget":
		return []byte(`{"sessionId":"offline-session"}`), nil
	case "Target.getTargetInfo":
		t.mu.Lock()
		defer t.mu.Unlock()
		return json.Marshal(proto.TargetGetTargetInfoResult{
			TargetInfo: &proto.TargetTargetInfo{TargetID: "offline-target", Type: "page", URL: t.url},
		})
	default:
		return nil, fmt.Errorf("offline Rod target does not support %s", method)
	}
}
