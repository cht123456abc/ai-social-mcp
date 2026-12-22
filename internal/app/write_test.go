package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// A new write on a connected profile. No network or page clicks.
func TestConnectedWrite(t *testing.T) {
	offline := rod.New().Context(t.Context()).ControlURL(startCostChrome(t)).NoDefaultDevice()
	if err := offline.Connect(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	type input struct {
		Target string `json:"target"`
		Body   string `json:"body"`
	}
	const home = "https://" + costHost + "/"
	calls := 0
	var expired social.Submit
	capability := social.Write("community.post", "Offline post", func(i input) error {
		if i.Body == "" {
			return errors.New("missing text")
		}
		return nil
	}, func(_ context.Context, v social.View, i input) (social.Intent, social.Result) {
		if v.Account != costReadAccount {
			t.Fatal("wrong account")
		}
		return social.Intent{Target: i.Target, Parameters: i.Body, Execute: func(_ context.Context, submit social.Submit) social.Result {
			expired = submit
			if i.Target == "fake" {
				return social.Verified(v.Account, "fabricated")
			}
			click := func() error { calls++; return nil }
			if err := submit(click); err != nil {
				return social.Uncertain("")
			}
			if submit(click) == nil {
				t.Fatal("grant reused")
			}
			if i.Target == "lost" {
				panic("lost response")
			}
			return social.Verified(v.Account, "proof")
		}}, social.Success()
	})
	p := social.Platform{Name: "demo", Home: home, Capabilities: []social.Capability{capability}}
	open := func(writes bool) (*social.Service, *browser.Session) {
		d := browser.NewProfile("demo", root, filepath.Join(root, "no-fallback"))
		page, err := offline.Page(proto.TargetCreateTarget{})
		if err != nil {
			t.Fatal(err)
		}
		d.Page = page
		d.AllowWrites = writes
		s, err := social.New(filepath.Join(root, "ledger.sqlite"), map[string]social.Session{"demo": d})
		if err != nil {
			t.Fatal(err)
		}
		return s, d
	}
	s, d := open(false)
	if s.Install([]social.Platform{p}) == nil {
		t.Fatal("write without identity")
	}
	p.Identify = func(ctx context.Context, page *rod.Page) social.Result {
		if page.Navigate(home+"explore") != nil || page.WaitLoad() != nil {
			return social.PageError()
		}
		id, err := page.Eval("() => document.body.dataset.owner")
		if err != nil || id.Value.Str() != costReadAccount {
			return social.PageError()
		}
		return social.DataResult(id.Value.Str(), nil)
	}
	if err := s.Install([]social.Platform{p}); err != nil {
		t.Fatal(err)
	}
	if s.Discover("demo", "community.post").Data["effect"] != "write" {
		t.Fatal("wrong effect")
	}
	in := social.RunArgs{Scope: social.Scope{Platform: "demo", Action: "community.post", Confirm: true, Key: "first", Account: costReadAccount}, Args: map[string]any{"body": "example", "target": "one"}}
	run := func() social.Result { return s.Run(t.Context(), in) }
	reject := func(code string) {
		t.Helper()
		if r := run(); r.Code != code || r.Submission != "not_sent" || calls != 0 {
			t.Fatalf("expected %s, got %+v calls=%d", code, r, calls)
		}
	}
	reject("permission")
	d.AllowWrites = true
	in.Confirm = false
	reject("confirmation_required")
	in.Confirm = true
	in.Key = ""
	reject("confirmation_required")
	in.Key = "first"
	in.Account = "other"
	reject("account_mismatch")
	in.Account = costReadAccount
	in.Args["extra"] = true
	reject("invalid_input")
	delete(in.Args, "extra")
	in.Args["target"] = ""
	reject("invalid_input")
	in.Args["target"] = "one"
	first := run()
	if first.Submission != "verified" || first.Receipt != "proof" || calls != 1 {
		t.Fatalf("first %+v", first)
	}
	if expired(func() error { calls++; return nil }) == nil {
		t.Fatal("late grant")
	}
	in.Args["target"] = "two"
	if r := run(); r.Code != "key_conflict" || calls != 1 {
		t.Fatalf("changed target %+v", r)
	}
	in.Key = "second"
	if r := run(); r.Submission != "verified" || r.ID == first.ID || calls != 2 {
		t.Fatalf("new intent %+v", r)
	}
	in.Key = "third"
	in.Args["target"] = "one"
	if r := run(); !r.Reused || r.ID != first.ID || calls != 2 {
		t.Fatalf("replay %+v", r)
	}
	in.Args["target"] = "fake"
	if r := run(); r.Code != "key_conflict" || calls != 2 {
		t.Fatal("reused key escaped", r)
	}
	in.Key = "fabricated"
	if r := run(); r.Submission != "unknown" || calls != 2 {
		t.Fatalf("fake %+v", r)
	}
	in.Key = "fourth"
	in.Args["target"] = "lost"
	lost := run()
	if lost.Submission != "unknown" || lost.ID == "" || calls != 3 {
		t.Fatalf("crash %+v", lost)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, _ = open(true)
	defer s.Close()
	if err := s.Install([]social.Platform{p}); err != nil {
		t.Fatal(err)
	}
	in.Key = "fifth"
	if r := run(); !r.Reused || r.ID != lost.ID || r.Submission != "unknown" || calls != 3 {
		t.Fatalf("restart %+v", r)
	}
}
