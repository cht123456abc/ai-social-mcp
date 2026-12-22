package app

import (
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func mapEnv(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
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
	sites := []social.Platform{{Name: "demo", Home: "https://demo.example/"}, {Name: "demo_work", Home: "https://example.org/"}}
	env := map[string]string{"AI_SOCIAL_DEMO_PROFILES": "work", "AI_SOCIAL_DEMO_WORK_WRITES": "1", "AI_SOCIAL_CONNECTED_WRITES": "demo:work"}
	ds, err := openSessions(sites, t.TempDir(), "unused", mapEnv(env))
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"demo", "demo:work", "demo_work"} {
		if ds[slot].(interface{ WritesEnabled() bool }).WritesEnabled() != (slot == "demo:work") {
			t.Error(slot)
		}
	}
	for _, alias := range []string{"xhs", "channels", "../bad", "default:bad"} {
		if _, err := openSessions([]social.Platform{{Name: alias, Home: "https://example.org/"}}, t.TempDir(), "unused", mapEnv(nil)); err == nil {
			t.Error(alias)
		}
	}
}
func TestConfigBoundary(t *testing.T) {
	for k, v := range map[string]string{"AI_SOCIAL_XHS_MODE": "invalid", "AI_SOCIAL_XHS_CDP_URL": "http://192.168.1.2:9222", "AI_SOCIAL_CHANNELS_PROFILES": "default", "AI_SOCIAL_DOUYIN_PROFILES": "../work"} {
		if _, err := openSessions(platforms.Registry(), t.TempDir(), "unused", mapEnv(map[string]string{k: v})); err == nil {
			t.Error(k)
		}
	}
	for _, raw := range []string{"", "0", "true", "yes"} {
		ds, err := openSessions(platforms.Registry(), t.TempDir(), "unused", mapEnv(map[string]string{"AI_SOCIAL_XHS_WRITES": raw, "AI_SOCIAL_DOUYIN_MODE": "off"}))
		if err != nil || ds["douyin"] != nil || ds["xiaohongshu"].(interface{ WritesEnabled() bool }).WritesEnabled() {
			t.Fatal(raw, err)
		}
	}
}
