package social

import (
	"context"
	"net/url"
	"testing"
)

func TestDiscoveryRoutes(t *testing.T) {
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Read("item.read", "read", Public, func(struct{}) error { return nil }, func(context.Context, View, struct{}) Result { t.Fatal("unexpected execution"); return Result{} })
	if err = s.Install([]Platform{{Name: "demo", Home: "https://demo.example/", Capabilities: []Capability{c}}}); err != nil {
		t.Fatal(err)
	}
	if r := s.Discover("demo", "item.read"); r.Data["tool"] != "social_run" || r.Data["verify"] != nil || r.Data["effect"] != "read" {
		t.Error(r)
	}
	if r := s.Discover("demo", "item.edit"); r.Code != "unsupported" {
		t.Error(r)
	}
	if r := s.Discover("demo", ""); r.Data["browser_actions"] != nil || r.Data["args"] != nil {
		t.Fatal("unexpected extra context", r)
	}
}

func TestBrowserDiscoveryRegistration(t *testing.T) {
	s, err := New(":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const page = "https://demo.example/manage"
	action := BrowserAction{Business: "item.remove", Summary: "remove item", URL: page, Values: []string{"item_id"}, Verify: "compare inventories"}
	action.PagePolicy = func(string, Authorization) PageCheck { return nil }
	action.PageRequest = func(*url.URL, string, bool) bool { return false }
	p := Platform{Name: "demo", Home: "https://demo.example/", ReadPages: []string{page},
		Capabilities: []Capability{Read("item.list", "read", Public, func(struct{}) error { return nil }, func(context.Context, View, struct{}) Result { return Success() })}}
	for _, bad := range []BrowserAction{
		{Business: "item.list", Summary: "conflict", URL: page, Verify: "verify"},
		{Business: "item.update", Summary: "foreign", URL: page + "?other", Verify: "verify"},
		{Business: "item.update", Summary: "ambiguous", URL: page, Values: []string{"id", "id"}, Verify: "verify"},
		action,
	} {
		bad.PagePolicy, bad.PageRequest = action.PagePolicy, action.PageRequest
		p.BrowserActions = []BrowserAction{action, bad}
		if s.Install([]Platform{p}) == nil {
			t.Errorf("accepted invalid declaration %+v", bad)
		}
	}
	p.BrowserActions = []BrowserAction{action}
	if err = s.Install([]Platform{p}); err != nil {
		t.Fatal(err)
	}
	p.BrowserActions[0].Values[0] = "changed"
	values := func() []string {
		return s.Discover("demo", action.Business).Data["authorize"].(map[string]any)["values"].([]string)
	}
	if values()[0] != "item_id" {
		t.Fatal("caller changed installed declaration")
	}
	values()[0] = "another"
	if values()[0] != "item_id" {
		t.Fatal("discovery mutated installed policy")
	}
}
