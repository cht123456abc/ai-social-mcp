package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestUnlistedBusinessLifecycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "tasks.sqlite")
	const slot = "demo"
	const action = "community.rules"
	d := &fixtureDriver{}
	open := func(installed bool) *social.Service {
		s, err := social.New(file, map[string]social.Session{slot: d})
		if err != nil {
			t.Fatal(err)
		}
		p := social.Platform{Name: slot, Home: "https://demo.example/"}
		if installed {
			p.Capabilities = []social.Capability{social.Read(action, "test", social.Public, func(struct{}) error { return nil }, func(context.Context, social.View, struct{}) social.Result {
				t.Fatal("discovery opened a browser")
				return social.Result{}
			})}
		}
		if err := s.Install([]social.Platform{p}); err != nil {
			t.Fatal(err)
		}
		return s
	}
	closeTab := func(s *social.Service, name, key string, want bool) {
		t.Helper()
		r := s.RunBrowser(t.Context(), social.BrowserArgs{Platform: slot, Key: key, Action: "close", Business: name})
		if r.Code != "" || (r.Data["evolution"] != nil) != want {
			t.Fatalf("%s: %+v", key, r)
		}
	}
	s := open(false)
	for _, bad := range []string{"one", "private message", "a.b.c.d.e", "name.123", "@account", "https://test.example", "a..b", "one.TWO"} {
		if r := s.RunBrowser(t.Context(), social.BrowserArgs{Platform: slot, Action: "close", Key: "key", Business: bad}); r.Code != "invalid_input" {
			t.Fatal(bad, r)
		}
	}
	for _, r := range []social.Result{
		{State: "partial", Data: map[string]any{"closed": true}},
		{State: "failed", Code: "cancelled", Data: map[string]any{"closed": true}},
		social.DataResult("", map[string]any{"closed": false}),
	} {
		d.response = &r
		got := s.RunBrowser(t.Context(), social.BrowserArgs{Platform: slot, Action: "close", Business: action, Key: "failed-" + r.State})
		if got.Data["evolution"] != nil {
			t.Fatal(got)
		}
	}
	d.response = nil
	if r := s.RunBrowser(t.Context(), social.BrowserArgs{Platform: slot, Action: "close", Business: action}); r.Code != "invalid_input" {
		t.Fatal("missing key", r)
	}
	closeTab(s, "", "no-report", false)
	closeTab(s, action, "one", false)
	closeTab(s, action, "one", false)
	closeTab(s, action, "two", false)
	s.Close()
	s = open(false)
	closeTab(s, action, "three", true)
	closeTab(s, action, "four", false)
	if r := s.DeclineSuggestion(slot, action); r.Code != "" {
		t.Fatal(r)
	}
	s.Close()
	s = open(true)
	closeTab(s, action, "covered", false)
	for _, k := range []string{"one", "two", "three"} {
		closeTab(s, action+".local", k, k == "three")
	}
	s.Close()
	s = open(false)
	closeTab(s, action, "removed", false)
	s.Close()
	s = open(true)
	defer s.Close()
	closeTab(s, action, "restored", false)
	var n, m int
	err := testDB(t, file).QueryRow("SELECT count(*),count(declined) FROM browser_usage WHERE business=? AND length(task_key)=64", action).Scan(&n, &m)
	if err != nil || n != 5 || m != 1 {
		t.Fatal(n, m, err)
	}
}
