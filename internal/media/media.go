// Package media validates project assets and hashes the bytes used for deduplication.
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

func open(root, path string) (*os.File, error) {
	base := filepath.Join(root, "media")
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, os.ErrInvalid
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil, os.ErrInvalid
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, os.ErrInvalid
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Stat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, os.ErrInvalid
	}
	return dir.Open(rel)
}
func Valid(root, path string) bool {
	f, err := open(root, path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
func Hash(ctx context.Context, root, path string, copyTo io.Writer) (string, error) {
	f, err := open(root, path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var dst io.Writer = h
	if copyTo != nil {
		dst = io.MultiWriter(h, copyTo)
	}
	buf := make([]byte, 128*1024)
	var total int64
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, e := f.Read(buf)
		if _, err = dst.Write(buf[:n]); err != nil {
			return "", err
		}
		total += int64(n)
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
	}
	if total != info.Size() {
		return "", io.ErrUnexpectedEOF
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
