package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

// Snapshot preserves input order and basenames. Digests are populated only
// for callers whose receipt checks bind the exact bytes copied.
type Snapshot struct {
	Files, Digests []string
}

// Freeze validates and copies each file once. Ownership of the private
// directory passes to the caller only after the entire batch succeeds.
func Freeze(ctx context.Context, root string, paths []string, hash bool) (Snapshot, func(), error) {
	if root == "" || len(paths) == 0 {
		return Snapshot{}, nil, os.ErrInvalid
	}
	dir, err := os.MkdirTemp(root, "upload-*")
	if err != nil {
		return Snapshot{}, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	snap := Snapshot{Files: make([]string, len(paths))}
	if hash {
		snap.Digests = make([]string, len(paths))
	}
	for i, path := range paths {
		folder := filepath.Join(dir, strconv.Itoa(i))
		if err = os.Mkdir(folder, 0700); err != nil {
			cleanup()
			return Snapshot{}, nil, err
		}
		dest := filepath.Join(folder, filepath.Base(path))
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
		if err != nil {
			cleanup()
			return Snapshot{}, nil, err
		}
		if hash {
			snap.Digests[i], err = Hash(ctx, path, f)
		} else {
			err = Copy(ctx, path, f)
		}
		if err = errors.Join(err, f.Close()); err != nil {
			cleanup()
			return Snapshot{}, nil, err
		}
		snap.Files[i] = dest
	}
	return snap, cleanup, nil
}
