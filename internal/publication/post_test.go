package publication

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func TestSnapshotOrderAndCleanup(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, name := range []string{"a", "b"} {
		path := filepath.Join(t.TempDir(), "导出 文件", name, "same.jpg")
		if os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte(name), 0600) != nil {
			t.Fatal("fixture")
		}
		paths = append(paths, path)
	}
	view := social.View{Root: root, Platform: "demo", Account: "owner"}
	plan, r := Prepare(t.Context(), view, paths, nil, false, func(_ context.Context, p media.Snapshot, _ social.Submit) social.Result {
		for i, want := range []string{"a", "b"} {
			got, err := os.ReadFile(p.Files[i])
			if err != nil || string(got) != want || filepath.Base(p.Files[i]) != "same.jpg" || p.Files[i] == paths[i] {
				t.Fatal(p.Files, err)
			}
		}
		return social.Success()
	})
	if r.Code != "" {
		t.Fatal(r)
	}
	if err := os.WriteFile(paths[0], []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	plan.Execute(t.Context(), nil)
	plan.Cleanup()
	paths[1] = filepath.Join(root, "media", "missing")
	if _, r := Prepare(t.Context(), view, paths, nil, false, nil); r.Code != "invalid_asset" {
		t.Fatal(r)
	}
	if found, _ := filepath.Glob(filepath.Join(root, "upload-*")); len(found) > 0 {
		t.Fatal(found)
	}
}

func TestFreezeOrderedAssets(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i := range 19 {
		dir := filepath.Join(root, strconv.Itoa(i))
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "same.jpg")
		if err := os.WriteFile(path, []byte{byte(i)}, 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	plan, r := Prepare(t.Context(), social.View{Root: root}, paths, nil, false, nil)
	if r.Code != "" {
		t.Fatalf("shared layer rejected 19 assets: %v", r)
	}
	defer plan.Cleanup()
	if len(plan.Files) != 19 {
		t.Fatal(plan.Files)
	}
	for i, path := range plan.Files {
		got, err := os.ReadFile(path)
		if err != nil || len(got) != 1 || int(got[0]) != i || filepath.Base(path) != "same.jpg" || paths[i] == path {
			t.Fatal(i, path, err)
		}
	}
}

func TestFreezeRollbackAndDigest(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	input, empty, link := filepath.Join(root, "input"), filepath.Join(root, "empty"), filepath.Join(root, "link")
	if os.WriteFile(input, []byte("abc"), 0600) != nil || os.WriteFile(empty, nil, 0600) != nil || os.Symlink(input, link) != nil {
		t.Fatal("fixture")
	}
	for _, bad := range []string{empty, link, root, filepath.Join(root, "missing")} {
		if _, cleanup, err := media.Freeze(t.Context(), root, []string{input, bad}, true); err == nil || cleanup != nil {
			t.Fatal("partial snapshot", bad)
		}
		if found, _ := filepath.Glob(filepath.Join(root, "upload-*")); len(found) != 0 {
			t.Fatal(found)
		}
	}
	snap, cleanup, err := media.Freeze(t.Context(), root, []string{input}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(snap.Digests) != 1 || snap.Digests[0] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("wrong video digest")
	}
}
