package wechat_channels

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/media"
	"github.com/cht123456abc/ai-social-mcp/internal/publication"
)

func TestMatchList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fixture.mp4")
	data := []byte("synthetic")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := media.Hash(t.Context(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := publication.Post{Title: "样片", Video: path, VideoDigest: digest, Visibility: "公开可见", Account: "owner"}
	row := fmt.Sprintf(`{"objectId":"demo/123","createTime":105,"status":1,"visibleType":1,"desc":{"mediaType":4,"shortTitle":[{"shortTitle":"样片"}],"description":"","media":[{"fileSize":"9","videoPlayLen":3,"md5sum":"%x","mediaType":4}]}}`, md5.Sum(data))
	body := `{"errCode":0,"data":{"list":[` + row + `]}}`
	since, now := time.Unix(100, 0), time.Unix(400, 0)
	match := func(payload string) string {
		ref, _ := matchList(t.Context(), []byte(payload), in, since, now)
		return ref
	}
	if ref := match(body); !strings.HasPrefix(ref, "card_") || strings.Contains(ref, "demo") {
		t.Fatal("expected a local receipt")
	}
	for _, tc := range []struct{ name, old, new string }{
		{"duplicate", row, row + "," + row},
		{"error", "errCode\":0", "errCode\":1"},
		{"missing_code", "errCode", "ignored"},
		{"before_click", ":105", ":99"},
		{"late", ":105", ":281"},
		{"not_public", "visibleType\":1", "visibleType\":2"},
		{"review", "status\":1", "status\":0"},
		{"no_id", "demo/123", ""},
		{"mismatched_title", "样片", "异名"},
		{"missing_caption", "description", "other"},
		{"body", "description\":\"\"", "description\":\"正文\""},
		{"no_media", "mediaType\":4", "mediaType\":0"},
		{"wrong_file_size", "fileSize\":\"9", "fileSize\":\"1"},
		{"no_digest", "md5sum", "ignored"},
		{"other_digest", fmt.Sprintf("%x", md5.Sum(data)), strings.Repeat("1", 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := strings.Replace(body, tc.old, tc.new, 1)
			if invalid == body || match(invalid) != "" {
				t.Fatal("accepted conflicting evidence")
			}
		})
	}
	in.VideoDigest = strings.Repeat("a", 64)
	if match(body) != "" {
		t.Fatal("accepted a changed file")
	}
}
