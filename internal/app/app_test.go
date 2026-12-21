package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/legacyconfig"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func mapEnv(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func checkWriteGate(t *testing.T, d social.Session, platform string, wantWrites bool) {
	t.Helper()
	if social.LegacyOperations(d)["delete_post"] == nil {
		if _, ok := d.(social.Publisher); ok {
			t.Fatalf("%s unexpectedly supports publish_with_video without delete_post", platform)
		}
		return
	}
	cmd := social.Command{
		Scope: social.Scope{Platform: platform, Account: "test_acc", Confirm: true, Key: "k"},
		Op:    "delete_post",
		Feed:  "1",
		Patch: &social.Edit{Title: "t"},
	}
	r := d.(social.Preparer).Prepare(t.Context(), cmd)
	d.Release()
	if !wantWrites {
		if r.Code != "permission" || r.Stage != "preflight" || r.Submission != "not_sent" {
			t.Fatalf("%s expected read-only permission denial, got %+v", platform, r)
		}
		return
	}
	if r.Code != "browser_unavailable" {
		t.Fatalf("%s expected writes enabled (failing only on browser_unavailable), got %+v", platform, r)
	}
}

func TestLoadSessionsModesAndWrites(t *testing.T) {
	expectedSources := make(map[string]string, len(legacyconfig.BuiltinPlatforms))
	explicitRodEnv := make(map[string]string, len(legacyconfig.BuiltinPlatforms))
	for _, meta := range legacyconfig.BuiltinPlatforms {
		expectedSources[meta.Name] = meta.Source
		explicitRodEnv[meta.EnvPrefix+"_MODE"] = "rod"
	}

	t.Run("default_all_enabled_read_only", func(t *testing.T) {
		drivers, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(nil))
		if err != nil {
			t.Fatal(err)
		}
		if len(drivers) != len(expectedSources) {
			t.Fatalf("expected %d drivers, got %d", len(expectedSources), len(drivers))
		}
		for platform, wantSource := range expectedSources {
			d := drivers[platform]
			if d == nil || d.Source() != wantSource {
				t.Fatalf("%s: got driver=%v", platform, d)
			}
			meta, _ := legacyconfig.LookupPlatform(platform)
			if (social.LegacyOperations(d)["delete_post"] != nil) != meta.HasWrites {
				t.Fatalf("%s: Supports(delete_post)=%v != meta.HasWrites=%v", platform, (social.LegacyOperations(d)["delete_post"] != nil), meta.HasWrites)
			}
			checkWriteGate(t, d, platform, false)
		}
	})

	t.Run("explicit_rod_backward_compatible", func(t *testing.T) {
		drivers, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(explicitRodEnv))
		if err != nil {
			t.Fatal(err)
		}
		if len(drivers) != len(expectedSources) {
			t.Fatalf("expected %d drivers, got %d", len(expectedSources), len(drivers))
		}
		for platform, wantSource := range expectedSources {
			d := drivers[platform]
			if d == nil || d.Source() != wantSource {
				t.Fatalf("%s: got driver=%v", platform, d)
			}
			checkWriteGate(t, d, platform, false)
		}
	})

	t.Run("selective_off_and_writes_ignored_when_off", func(t *testing.T) {
		for _, meta := range legacyconfig.BuiltinPlatforms {
			env := map[string]string{
				meta.EnvPrefix + "_MODE":   "off",
				meta.EnvPrefix + "_WRITES": "1",
			}
			drivers, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(env))
			if err != nil {
				t.Fatal(err)
			}
			if drivers[meta.Name] != nil {
				t.Fatalf("%s should be disabled when *_MODE=off", meta.Name)
			}
			if len(drivers) != len(legacyconfig.BuiltinPlatforms)-1 {
				t.Fatalf("expected %d remaining drivers, got %d", len(legacyconfig.BuiltinPlatforms)-1, len(drivers))
			}
		}

		allOffEnv := make(map[string]string, len(legacyconfig.BuiltinPlatforms))
		for _, meta := range legacyconfig.BuiltinPlatforms {
			allOffEnv[meta.EnvPrefix+"_MODE"] = "off"
		}
		allOff, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(allOffEnv))
		if err != nil || len(allOff) != 0 {
			t.Fatalf("expected 0 drivers, err=%v len=%d", err, len(allOff))
		}
	})

	t.Run("writes_require_1", func(t *testing.T) {
		for _, meta := range legacyconfig.BuiltinPlatforms {
			for _, raw := range []string{"", "0", "true", "yes"} {
				drivers, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(map[string]string{
					meta.EnvPrefix + "_WRITES": raw,
				}))
				if err != nil {
					t.Fatal(err)
				}
				checkWriteGate(t, drivers[meta.Name], meta.Name, false)
			}
			drivers, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(map[string]string{
				meta.EnvPrefix + "_WRITES": "1",
			}))
			if err != nil {
				t.Fatal(err)
			}
			checkWriteGate(t, drivers[meta.Name], meta.Name, true)
		}
	})

	t.Run("invalid_mode_rejected_uniformly", func(t *testing.T) {
		for _, meta := range legacyconfig.BuiltinPlatforms {
			modeEnv := meta.EnvPrefix + "_MODE"
			for _, bad := range []string{"fixture", "mock", "on", "1", "ROD", "OFF", "invalid"} {
				_, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(map[string]string{modeEnv: bad}))
				want := "unsupported " + modeEnv + ": use rod or off"
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("%s=%q: expected error %q, got %v", modeEnv, bad, want, err)
				}
			}
		}
	})

	t.Run("os_getenv_integration", func(t *testing.T) {
		for _, meta := range legacyconfig.BuiltinPlatforms {
			t.Setenv(meta.EnvPrefix+"_MODE", "")
			t.Setenv(meta.EnvPrefix+"_WRITES", "")
		}
		t.Setenv("AI_SOCIAL_DOUYIN_MODE", "off")
		t.Setenv("AI_SOCIAL_XHS_MODE", "rod")
		t.Setenv("AI_SOCIAL_XHS_WRITES", "1")
		drivers, err := loadSessions(t.TempDir(), "/not-a-browser", os.Getenv)
		if err != nil {
			t.Fatal(err)
		}
		if drivers["douyin"] != nil || drivers["xiaohongshu"] == nil || drivers["wechat_channels"] == nil {
			t.Fatalf("unexpected drivers: %+v", drivers)
		}
		checkWriteGate(t, drivers["xiaohongshu"], "xiaohongshu", true)
		checkWriteGate(t, drivers["wechat_channels"], "wechat_channels", false)
	})

	t.Run("cdp_url_loopback_validation", func(t *testing.T) {
		for _, meta := range legacyconfig.BuiltinPlatforms {
			cdpEnv := meta.EnvPrefix + "_CDP_URL"
			if _, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(map[string]string{
				cdpEnv: "http://127.0.0.1:9222",
			})); err != nil {
				t.Fatalf("%s valid loopback rejected: %v", cdpEnv, err)
			}
			if _, err := loadSessions(t.TempDir(), "/not-a-browser", mapEnv(map[string]string{
				cdpEnv: "http://192.168.1.2:9222",
			})); err == nil || !strings.Contains(err.Error(), "invalid "+cdpEnv) {
				t.Fatalf("%s non-loopback expected error, got %v", cdpEnv, err)
			}
		}
	})

	t.Run("platform_registry_and_unified_cdp_error", func(t *testing.T) {
		platformOpeners := sessionOpeners(platforms.Registry())
		if len(platformOpeners) != len(legacyconfig.BuiltinPlatforms) {
			t.Fatalf("platformOpeners (%d) diverged from BuiltinPlatforms (%d)", len(platformOpeners), len(legacyconfig.BuiltinPlatforms))
		}
		var configured []string
		for _, meta := range legacyconfig.BuiltinPlatforms {
			if platformOpeners[meta.Name] == nil {
				t.Fatalf("missing driver opener for %s", meta.Name)
			}
			if len(meta.AllowedDomains) == 0 || meta.VerifyHome == "" {
				t.Fatalf("incomplete BuiltinPlatforms metadata for %s: %+v", meta.Name, meta)
			}
			configured = append(configured, meta.Name)
		}
		if !slices.Equal(configured, legacyconfig.Platforms) {
			t.Fatalf("BuiltinPlatforms %v diverged from legacyconfig.Platforms %v", configured, legacyconfig.Platforms)
		}
		root := t.TempDir()
		drivers, err := loadSessions(root, "/not-a-browser", mapEnv(nil))
		if err != nil {
			t.Fatal(err)
		}
		svc, err := social.New(filepath.Join(root, "tasks.sqlite"), drivers)
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		// By default AI_SOCIAL_CDP is off, so external CDP handoff is denied.
		for _, platform := range legacyconfig.Platforms {
			r := svc.Invoke(t.Context(), social.Command{
				Scope: social.Scope{Platform: platform},
				Op:    "browser_cdp",
			})
			if r.Code != "permission" || r.Stage != "preflight" {
				t.Fatalf("%s expected default permission denial for CDP, got %+v", platform, r)
			}
		}
		// Enabling the opt-in CDP switch routes to browser.Session uniformly.
		svc.SetCDPEnabled(true)
		for _, platform := range legacyconfig.Platforms {
			r := svc.Invoke(t.Context(), social.Command{
				Scope: social.Scope{Platform: platform},
				Op:    "browser_cdp",
			})
			if r.Code != "browser_unavailable" || r.Stage != "browser" {
				t.Fatalf("%s expected unified browser_unavailable from CDP, got %+v", platform, r)
			}
		}
	})

	t.Run("extra_cdp_platforms", func(t *testing.T) {
		root := t.TempDir()
		drivers, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
			"AI_SOCIAL_EXTRA_PLATFORMS": " weibo , x_2 , weibo ",
			"AI_SOCIAL_WEIBO_CDP_URL":   "http://127.0.0.1:9333",
		}))
		if err != nil {
			t.Fatal(err)
		}
		if len(drivers) != len(legacyconfig.BuiltinPlatforms)+2 || drivers["weibo"] == nil || drivers["x_2"] == nil {
			t.Fatalf("unexpected drivers: %+v", drivers)
		}
		if drivers["weibo"].Source() != "weibo-browser" || drivers["x_2"].Source() != "x_2-browser" {
			t.Fatalf("unexpected sources: %s %s", drivers["weibo"].Source(), drivers["x_2"].Source())
		}
		svc, err := social.New(filepath.Join(root, "tasks.sqlite"), drivers)
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()

		// Inspect must succeed without launching Chrome, advertising built-in smart browser (without browser_cdp when off).
		ins := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "x_2"}, Op: social.Inspect})
		wantCaps := append([]string{"release_session"}, social.BrowserOps()...)
		slices.Sort(wantCaps)
		if ins.Code != "" || ins.Source != "x_2-browser" || ins.Data["mode"] != "browser_only" || !slices.Equal(ins.Capabilities, wantCaps) {
			t.Fatalf("unexpected extra inspect: %+v wantCaps=%v", ins, wantCaps)
		}
		// Release succeeds cleanly.
		rel := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "x_2"}, Op: "release_session"})
		if rel.Code != "" || rel.Data["released"] != true {
			t.Fatalf("unexpected extra release: %+v", rel)
		}
		// Non-browser actions are cleanly reported as unsupported.
		lst := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "x_2", Account: "u1"}, Op: "list_feeds"})
		if lst.Code != "unsupported" {
			t.Fatalf("expected unsupported for list_feeds on browser-only platform, got %+v", lst)
		}
		// Built-in social_browser routes through browser.Session and validates URLs before launch.
		badOpen := svc.Invoke(t.Context(), social.Command{
			Scope:   social.Scope{Platform: "x_2"},
			Op:      "browser_open",
			Browser: social.Browser{URL: "http://127.0.0.1:8080/secret"},
		})
		if badOpen.Code != "invalid_input" {
			t.Fatalf("expected SSRF block on extra platform, got %+v", badOpen)
		}
		okOpen := svc.Invoke(t.Context(), social.Command{
			Scope:   social.Scope{Platform: "x_2"},
			Op:      "browser_open",
			Browser: social.Browser{URL: "https://example.com"},
		})
		if okOpen.Code != "browser_unavailable" || okOpen.Stage != "browser" {
			t.Fatalf("expected browser_unavailable for fake chrome on open, got %+v", okOpen)
		}
		// External CDP handoff is off by default and works once enabled.
		cdpOff := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "x_2"}, Op: "browser_cdp"})
		if cdpOff.Code != "permission" {
			t.Fatalf("expected permission denial when CDP off, got %+v", cdpOff)
		}
		svc.SetCDPEnabled(true)
		cdp := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "x_2"}, Op: "browser_cdp"})
		if cdp.Code != "browser_unavailable" || cdp.Stage != "browser" {
			t.Fatalf("expected browser_unavailable for fake chrome, got %+v", cdp)
		}

		// Invalid names, built-in collisions (including graduated bilibili), and non-loopback CDP URLs fail startup.
		for _, bad := range []string{"../evil", "Weibo", "1abc", "a-b", strings.Repeat("a", 33)} {
			if _, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
				"AI_SOCIAL_EXTRA_PLATFORMS": bad,
			})); err == nil {
				t.Fatalf("expected error for invalid extra platform %q", bad)
			}
		}
		for _, builtin := range legacyconfig.Platforms {
			if _, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
				"AI_SOCIAL_EXTRA_PLATFORMS": builtin,
			})); err == nil {
				t.Fatalf("expected error for built-in collision %q", builtin)
			}
		}
		if _, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
			"AI_SOCIAL_EXTRA_PLATFORMS": "weibo",
			"AI_SOCIAL_WEIBO_CDP_URL":   "http://192.168.1.9:9222",
		})); err == nil || !strings.Contains(err.Error(), "invalid AI_SOCIAL_WEIBO_CDP_URL") {
			t.Fatalf("expected loopback error for extra CDP URL, got %v", err)
		}
	})

	t.Run("multi_account_profiles", func(t *testing.T) {
		root := t.TempDir()
		drivers, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
			"AI_SOCIAL_XHS_WRITES":         "1",
			"AI_SOCIAL_XHS_PROFILES":       " work , brand , work ",
			"AI_SOCIAL_XHS_BRAND_WRITES":   "1",
			"AI_SOCIAL_DOUYIN_PROFILES":    "alt",
			"AI_SOCIAL_DOUYIN_ALT_CDP_URL": "http://127.0.0.1:9444",
			"AI_SOCIAL_EXTRA_PLATFORMS":    "weibo",
			"AI_SOCIAL_WEIBO_PROFILES":     "team",
			"AI_SOCIAL_WEIBO_TEAM_CDP_URL": "http://127.0.0.1:9555",
			"AI_SOCIAL_CHANNELS_MODE":      "off",
			"AI_SOCIAL_CHANNELS_PROFILES":  "ignored_when_off",
		}))
		if err != nil {
			t.Fatal(err)
		}
		if drivers["xiaohongshu:work"] == nil || drivers["xiaohongshu:brand"] == nil || drivers["douyin:alt"] == nil || drivers["weibo:team"] == nil {
			t.Fatalf("missing expected profile drivers: %+v", drivers)
		}
		if drivers["wechat_channels:ignored_when_off"] != nil {
			t.Fatalf("profiles must not load when base platform mode is off")
		}
		// Primary xiaohongshu has WRITES=1, secondary work stays read-only, brand opted into WRITES=1.
		checkWriteGate(t, drivers["xiaohongshu"], "xiaohongshu", true)
		checkWriteGate(t, drivers["xiaohongshu:work"], "xiaohongshu:work", false)
		checkWriteGate(t, drivers["xiaohongshu:brand"], "xiaohongshu:brand", true)
		checkWriteGate(t, drivers["douyin:alt"], "douyin:alt", false)

		// Extra platform base inspect advertises configured sibling profiles, and profile inspect reports profile metadata.
		svc, err := social.New(filepath.Join(root, "tasks.sqlite"), drivers)
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()

		baseIns := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "weibo"}, Op: social.Inspect})
		profiles, _ := baseIns.Data["profiles"].([]string)
		if baseIns.Code != "" || !slices.Equal(profiles, []string{"weibo:team"}) {
			t.Fatalf("expected sibling profiles on base inspect, got %+v", baseIns)
		}
		teamIns := svc.Invoke(t.Context(), social.Command{Scope: social.Scope{Platform: "weibo:team"}, Op: social.Inspect})
		if teamIns.Code != "" || teamIns.Platform != "weibo:team" || teamIns.Data["profile"] != "team" {
			t.Fatalf("unexpected profile inspect: %+v", teamIns)
		}

		// Built-in profile inherits official domain allowlist in social_browser.
		blocked := svc.Invoke(t.Context(), social.Command{
			Scope:   social.Scope{Platform: "xiaohongshu:work"},
			Op:      "browser_open",
			Browser: social.Browser{URL: "https://example.com"},
		})
		if blocked.Code != "invalid_input" {
			t.Fatalf("expected domain allowlist block on xiaohongshu:work, got %+v", blocked)
		}

		// Invalid profile names and non-loopback profile CDP URLs fail startup.
		for _, bad := range []string{"default", "../evil", "Work", "1sub", "a-b", "a:b"} {
			if _, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
				"AI_SOCIAL_XHS_PROFILES": bad,
			})); err == nil {
				t.Fatalf("expected error for invalid profile %q", bad)
			}
		}
		if _, err := loadSessions(root, "/not-a-browser", mapEnv(map[string]string{
			"AI_SOCIAL_XHS_PROFILES":     "work",
			"AI_SOCIAL_XHS_WORK_CDP_URL": "http://10.0.0.5:9222",
		})); err == nil || !strings.Contains(err.Error(), "invalid AI_SOCIAL_XHS_WORK_CDP_URL") {
			t.Fatalf("expected loopback error for profile CDP URL, got %v", err)
		}
	})
}

func TestResolveDataDir(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "Users", "alice")
	homeFn := func() (string, error) { return home, nil }
	none := func(string) bool { return false }

	t.Run("explicit_env_abs", func(t *testing.T) {
		custom := filepath.Join(string(filepath.Separator), "var", "lib", "ai-social")
		got, err := resolveDataDir("/usr/local/bin/ai-social-mcp", mapEnv(map[string]string{
			"AI_SOCIAL_DATA_DIR": custom,
		}), homeFn, none)
		if err != nil || got != custom {
			t.Fatalf("got=%q err=%v want=%q", got, err, custom)
		}
	})

	t.Run("explicit_env_tilde", func(t *testing.T) {
		got, err := resolveDataDir("/usr/local/bin/ai-social-mcp", mapEnv(map[string]string{
			"AI_SOCIAL_DATA_DIR": "~/my-social-data",
		}), homeFn, none)
		want := filepath.Join(home, "my-social-data")
		if err != nil || got != want {
			t.Fatalf("got=%q err=%v want=%q", got, err, want)
		}
	})

	t.Run("repo_bin_uses_local_data", func(t *testing.T) {
		repo := filepath.Join(string(filepath.Separator), "work", "ai-social-mcp")
		exe := filepath.Join(repo, "bin", "ai-social-mcp")
		hasGoMod := func(p string) bool { return p == filepath.Join(repo, "go.mod") }
		got, err := resolveDataDir(exe, mapEnv(nil), homeFn, hasGoMod)
		want := filepath.Join(repo, ".local", "data")
		if err != nil || got != want {
			t.Fatalf("got=%q err=%v want=%q", got, err, want)
		}
	})

	t.Run("standalone_binary_falls_back_to_home", func(t *testing.T) {
		for _, exe := range []string{
			filepath.Join(string(filepath.Separator), "usr", "local", "bin", "ai-social-mcp"),
			filepath.Join(home, "Downloads", "ai-social-mcp"),
		} {
			got, err := resolveDataDir(exe, mapEnv(nil), homeFn, none)
			want := filepath.Join(home, ".ai-social-mcp")
			if err != nil || got != want {
				t.Fatalf("exe=%q got=%q err=%v want=%q", exe, got, err, want)
			}
		}
	})
}

func TestExtraProfileIsolation(t *testing.T) {
	if _, err := loadSessions(t.TempDir(), "unused", mapEnv(map[string]string{
		"AI_SOCIAL_XHS_MODE": "off", "AI_SOCIAL_EXTRA_PLATFORMS": "xhs",
	})); err == nil {
		t.Fatal("reserved profile reused")
	}
	sessions, err := loadSessions(t.TempDir(), "unused", mapEnv(map[string]string{
		"AI_SOCIAL_EXTRA_PLATFORMS": "demo,demo_work", "AI_SOCIAL_DEMO_PROFILES": "work",
		"AI_SOCIAL_DEMO_WORK_WRITES": "1", "AI_SOCIAL_CONNECTED_WRITES": "demo:work",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"demo", "demo:work", "demo_work"} {
		if sessions[slot].(interface{ WritesEnabled() bool }).WritesEnabled() != (slot == "demo:work") {
			t.Errorf("unexpected write permission %s", slot)
		}
	}
}
