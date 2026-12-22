package app

import (
	"path/filepath"
	"testing"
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
		want := filepath.Join(custom, "v3")
		if err != nil || got != want {
			t.Fatalf("got=%q err=%v want=%q", got, err, want)
		}
	})

	t.Run("explicit_env_tilde", func(t *testing.T) {
		got, err := resolveDataDir("/usr/local/bin/ai-social-mcp", mapEnv(map[string]string{
			"AI_SOCIAL_DATA_DIR": "~/my-social-data",
		}), homeFn, none)
		want := filepath.Join(home, "my-social-data", "v3")
		if err != nil || got != want {
			t.Fatalf("got=%q err=%v want=%q", got, err, want)
		}
	})

	t.Run("repo_bin_uses_local_data", func(t *testing.T) {
		repo := filepath.Join(string(filepath.Separator), "work", "ai-social-mcp")
		exe := filepath.Join(repo, "bin", "ai-social-mcp")
		hasGoMod := func(p string) bool { return p == filepath.Join(repo, "go.mod") }
		got, err := resolveDataDir(exe, mapEnv(nil), homeFn, hasGoMod)
		want := filepath.Join(repo, ".local", "data", "v3")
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
			want := filepath.Join(home, ".ai-social-mcp", "v3")
			if err != nil || got != want {
				t.Fatalf("exe=%q got=%q err=%v want=%q", exe, got, err, want)
			}
		}
	})
}

func TestProfileIsolation(t *testing.T) {
	root := t.TempDir()
	env := mapEnv(map[string]string{"AI_SOCIAL_CONNECTED_WRITES": "demo:work, xiaohongshu"})
	const home = "https://example.org/"
	for slot, want := range map[string]string{
		"demo":             "demo-profile",
		"demo:work":        "demo-profile-work",
		"demo_work":        "demo_work-profile",
		"xiaohongshu":      "xiaohongshu-profile",
		"xiaohongshu:work": "xiaohongshu-profile-work",
	} {
		d := profile(root, "unused", slot, home, env)
		if d == nil || d.Profile != want || d.Host != "example.org" || d.WritesEnabled() != (slot == "demo:work" || slot == "xiaohongshu") {
			t.Errorf("unexpected profile for %s: %+v", slot, d)
		}
	}
	for _, slot := range []string{"../bad", "demo:default", "demo:", "demo:../work"} {
		if profile(root, "unused", slot, home, env) != nil {
			t.Errorf("accepted invalid slot %s", slot)
		}
	}
}
