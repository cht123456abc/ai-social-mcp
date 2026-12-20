package social

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestReadContract(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}
	check := func(v input) error {
		if v.Name == "" {
			return errors.New("name")
		}
		return nil
	}
	read := func(context.Context, View, input) Result { t.Fatal("unexpected browser"); return Result{} }
	valid := Read("demo.lookup", "summary", Public, check, read)
	base := Platform{Name: "demo", Home: "https://demo.example/", Capabilities: []Capability{valid}}
	s, err := New(filepath.Join(t.TempDir(), "test.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, cs := range [][]Capability{
		{valid, valid}, {Read("other.read", "summary", Self, check, read)},
		{Read("other.read", "summary", Access("other"), check, read)},
		{Read("other.read", "summary", Public, nil, read)}, {{}},
	} {
		p := base
		p.Capabilities = cs
		if s.Install([]Platform{p}) == nil {
			t.Fatal("unsafe registration")
		}
	}
	if s.Install([]Platform{base, base}) == nil {
		t.Fatal("duplicate platform")
	}
	if err := s.Install([]Platform{base, {Name: "empty", Home: "https://empty.example/"}}); err != nil {
		t.Fatal(err)
	}
	if r := s.Discover("empty", ""); r.State != "ok" || len(r.Capabilities) > 0 {
		t.Fatal(r)
	}
	if r := s.Discover("demo", "demo.lookup"); r.Data["args"] == nil || r.Data["access"] != Public {
		t.Fatal(r)
	}
	in := RunArgs{Scope: Scope{Platform: "demo", Action: "demo.lookup"}}
	for _, args := range []map[string]any{nil, {"name": ""}, {"name": true}, {"name": "ok", "extra": 1}, {"Name": "ok"}, {"name": nil}} {
		in.Args = args
		if r := s.Run(t.Context(), in); r.Code != "invalid_input" {
			t.Fatal(args, r)
		}
	}
	in.Args = map[string]any{"name": "ok"}
	if r := s.Run(t.Context(), in); r.Code != "offline" {
		t.Fatal(r)
	}
	in.Account = "test"
	if r := s.Run(t.Context(), in); r.Code != "invalid_input" {
		t.Fatal(r)
	}
	in.Account = ""
	_, err = s.store.Exec("INSERT INTO connected_platforms(platform,home,ready,busy_until) VALUES('demo','https://other.example/',1,0)")
	if err != nil {
		t.Fatal(err)
	}
	if r := s.Run(t.Context(), in); r.Code != "platform_conflict" {
		t.Fatal(r)
	}
}
