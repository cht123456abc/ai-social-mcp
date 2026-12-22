package app

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/browser"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/douyin"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/wechat_channels"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestEmptyRegistry(t *testing.T) {
	ds, err := openSessions(nil, t.TempDir(), "unused", mapEnv(nil))
	if err != nil || len(ds) != 0 {
		t.Fatal(ds, err)
	}
}

func TestConnectedProfileSurvivesCapabilityRemoval(t *testing.T) {
	root := t.TempDir()
	ctx := t.Context()
	const home = "https://demo.example/"
	const slot = "demo:work"
	const action = "community.rules"
	c := social.Read(action, "Read public rules.", social.Public, func(struct{}) error { return nil },
		func(context.Context, social.View, struct{}) social.Result {
			t.Fatal("unexpected page operation")
			return social.Result{}
		})
	p := social.Platform{Name: "demo", Home: home, Capabilities: []social.Capability{c}}
	open := func(compiled []social.Platform) *social.Service {
		t.Helper()
		s, err := newService(root, "unused", compiled, mapEnv(nil))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open([]social.Platform{p})
	in := social.RunArgs{Scope: social.Scope{Platform: slot, Action: action}}
	if r := s.Run(ctx, in); r.Code != "offline" {
		t.Fatal(r)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "tasks.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO connected_platforms(platform,home,ready,busy_until) VALUES(?,?,1,0)", slot, home)
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "demo-profile-work")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Local State"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, installed := range []bool{true, false, true} {
		var registry []social.Platform
		if installed {
			registry = []social.Platform{p}
		}
		s := open(registry)
		if r := s.Discover(slot, action); (r.Code == "") != installed {
			t.Fatal(installed, r)
		}
		if r := s.Connect(ctx, slot, "", false); r.Code != "" || r.Data["reused"] != true {
			t.Fatal(installed, r)
		}
		if r := s.SessionAction(ctx, slot, "release", false); r.Code != "" {
			t.Fatal(installed, r)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRetiredProfileOrigin(t *testing.T) {
	for _, name := range []string{"x", "bilibili", "youtube"} {
		t.Run(name, func(t *testing.T) {
			old := platforms.V2Profiles[name]
			p := social.Platform{Name: name, Home: "https://different.example/"}
			env := mapEnv(map[string]string{old.Prefix + "_WRITES": "1"})
			if _, err := profile(t.TempDir(), "unused", p, "work", env); err == nil {
				t.Fatal("historical Chrome directory accepted an unrelated origin")
			}
			p.Home = old.Home
			d, err := profile(t.TempDir(), "unused", p, "work", env)
			if err != nil || d.Profile != old.Directory+"-work" || d.WritesEnabled() {
				t.Fatal(d, err)
			}
		})
	}
}

func TestUnboundLegacyExtraProfile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "extra-profile"), 0700); err != nil {
		t.Fatal(err)
	}
	s, err := newService(root, "unused", nil, mapEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, home := range []string{"https://new.example/", "https://new.example/", "https://other.example/"} {
		if r := s.Connect(t.Context(), "extra", home, false); r.Code != "unsupported" {
			t.Fatal(r)
		}
	}
	var rows int
	if err := testDB(t, filepath.Join(root, "tasks.sqlite")).QueryRow("SELECT count(*) FROM connected_platforms").Scan(&rows); err != nil || rows != 0 {
		t.Fatal(rows, err)
	}
}
func TestProfileUpgrade(t *testing.T) {
	env := map[string]string{"AI_SOCIAL_XHS_PROFILES": "work", "AI_SOCIAL_DOUYIN_PROFILES": "work", "AI_SOCIAL_CHANNELS_PROFILES": "work", "AI_SOCIAL_XHS_WRITES": "1", "AI_SOCIAL_CHANNELS_WORK_WRITES": "1", "AI_SOCIAL_CONNECTED_WRITES": "douyin_work"}
	legacy := []social.Platform{douyin.Platform(), wechat_channels.Platform(), xiaohongshu.Platform()}
	ds, err := openSessions(legacy, t.TempDir(), "unused", mapEnv(env))
	if err != nil {
		t.Fatal(err)
	}
	for n, dir := range map[string]string{"xiaohongshu": "xhs-profile", "wechat_channels": "wechat_channels-profile", "douyin": "douyin-profile"} {
		for _, alias := range []string{"", "work"} {
			slot, want := n, dir
			if alias != "" {
				slot += ":" + alias
				want += "-" + alias
			}
			d, ok := ds[slot].(*browser.Session)
			if !ok || d.Profile != want || d.WritesEnabled() != (slot == "xiaohongshu" || slot == "wechat_channels:work") {
				t.Errorf("profile %s want %s, got %T", slot, want, ds[slot])
			}
		}
	}
}

func TestUniformFirstConnection(t *testing.T) {
	compiled := append(platforms.Registry(), social.Platform{Name: "demo", Home: "https://demo.example/"})
	s, err := newService(t.TempDir(), "unused", compiled, mapEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range compiled {
		if r := s.RunBrowser(t.Context(), social.BrowserArgs{Action: "close", Platform: p.Name}); r.Code != "unsupported" {
			t.Errorf("profile before connection %s %+v", p.Name, r)
		}
		if got := s.Discover(p.Name, ""); got.Data["home"] != p.Home {
			t.Fatal(got)
		}
	}
}

func TestProfileOriginBeforeSessionUse(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "xhs-profile-work")
	if os.Mkdir(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, "Local State"), nil, 0600) != nil {
		t.Fatal("profile")
	}
	s, err := newService(root, "unused", platforms.Registry(), mapEnv(map[string]string{"AI_SOCIAL_XHS_PROFILES": "work"}))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := sql.Open("sqlite", filepath.Join(root, "tasks.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("INSERT INTO connected_platforms VALUES ('xiaohongshu:work','https://other.example/',0,0)"); err != nil {
		t.Fatal(err)
	}
	if r := s.InspectAccount(t.Context(), "xiaohongshu:work"); r.Code != "platform_conflict" {
		t.Fatal(r)
	}
	if r := s.Connect(t.Context(), "xiaohongshu:work", "", false); r.Code != "platform_conflict" {
		t.Fatal(r)
	}
}
