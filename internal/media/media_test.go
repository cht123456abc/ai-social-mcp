package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestHash(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "media")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "video.mp4")
	data := bytes.Repeat([]byte("test"), 40000)
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	var snapshot bytes.Buffer
	sum, err := Hash(t.Context(), root, src, &snapshot)
	if err != nil || sum != fmt.Sprintf("%x", sha256.Sum256(data)) || !bytes.Equal(snapshot.Bytes(), data) {
		t.Fatal("asset mismatch", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Hash(ctx, root, src, nil); err != context.Canceled {
		t.Fatal("cancelled", err)
	}
	alias := filepath.Join(dir, "link.mp4")
	if err := os.Symlink(src, alias); err != nil {
		t.Fatal(err)
	}
	if Valid(root, alias) || Valid(root, dir) || Valid(root, "relative.mp4") {
		t.Fatal("unsafe asset")
	}
}
