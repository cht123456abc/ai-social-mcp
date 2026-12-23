// Package media validates local assets and hashes the bytes used for deduplication.
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

// Hash reads a canonical absolute path and optionally snapshots the same bytes.
func Hash(ctx context.Context, path string, copyTo io.Writer) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", os.ErrInvalid
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return "", os.ErrInvalid
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() == 0 {
		return "", os.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(before, info) || info.Size() == 0 {
		return "", os.ErrInvalid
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
