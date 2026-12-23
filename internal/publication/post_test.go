package publication

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestSnapshotOrderAndCleanup(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	in := Post{}
	for _, name := range []string{"a", "b"} {
		path := filepath.Join(t.TempDir(), "导出 文件", name, "same.jpg")
		if os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte(name), 0600) != nil {
			t.Fatal("fixture")
		}
		in.Images = append(in.Images, path)
	}
	view := social.View{Root: root, Platform: "demo", Account: "owner"}
	plan, r := Prepare(t.Context(), view, in, func(_ context.Context, v social.View, p Post, _ social.Submit) social.Result {
		for i, want := range []string{"a", "b"} {
			got, err := os.ReadFile(p.Images[i])
			if err != nil || string(got) != want || filepath.Base(p.Images[i]) != "same.jpg" || p.Images[i] == in.Images[i] {
				t.Fatal(p.Images, err)
			}
		}
		return social.Success()
	})
	if r.Code != "" {
		t.Fatal(r)
	}
	if err := os.WriteFile(in.Images[0], []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	plan.Execute(t.Context(), nil)
	plan.Cleanup()
	in.Images[1] = filepath.Join(root, "media", "missing")
	if _, r := Prepare(t.Context(), view, in, nil); r.Code != "invalid_asset" {
		t.Fatal(r)
	}
	if found, _ := filepath.Glob(filepath.Join(root, "upload-*")); len(found) > 0 {
		t.Fatal(found)
	}
}
