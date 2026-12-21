package social_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

// This file also compiles against 59ee35a. No candidate code in the reader.
func publicImageFixture(t *testing.T) (string, *baselineDriver, social.Command) {
	t.Helper()
	dir := os.Getenv("AI_SOCIAL_TEST_LEDGER_DIR")
	if dir == "" {
		t.Skip("use scripts/check_ledger.sh for the cross-build test")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(root, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "media", "example.jpg")
	if err = os.WriteFile(path, []byte("test image"), 0600); err != nil {
		t.Fatal(err)
	}
	d := &baselineDriver{normalizer: xiaohongshu.New(root, "unused", false).(normalizer)}
	return filepath.Join(dir, "public.sqlite"), d, social.Command{Scope: social.Scope{Platform: "xiaohongshu", Account: "fixture", Confirm: true, Key: "rollback"}, Op: "publish_content",
		Options: social.Options{Images: []string{path}, Visibility: os.Getenv("AI_SOCIAL_TEST_VISIBILITY")},
		Media:   social.Video{Platform: "xiaohongshu", Account: "fixture", Key: "rollback", Title: "public"}}
}
func TestPublicImageRollback(t *testing.T) {
	db, d, c := publicImageFixture(t)
	if _, err := os.Stat(db); err != nil {
		t.Skip("run the candidate seed first")
	}
	s, err := social.New(db, map[string]social.Session{"xiaohongshu": d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := s.Invoke(t.Context(), c)
	if got.Submission != "unknown" || !got.Reused || got.ID == "" || d.writes != 0 || s.TaskStatus(got.ID).Submission != "unknown" {
		t.Fatal(got, d.writes)
	}
}
