package storage

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
)

// Replace publishes a complete file or directory in one rename. A check of
// the displaced inode detects concurrent replacement, even between the last
// read and rename. Unknown content is never unconditionally deleted.
func (s Store) Replace(name string, before, after Value) error {
	tree := before.Files != nil || after.Files != nil
	if before.Digest() == after.Digest() {
		return nil
	}
	dir, base, err := s.parent(name, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	handle, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer handle.Close()
	fd := int(handle.Fd())
	tmp := ".dk-agent-" + rand.Text()
	mode := fs.FileMode(0600)
	if before.Exists {
		mode = before.info.Mode().Perm()
	}
	if after.Exists {
		if tree {
			if err = dir.Mkdir(tmp, 0700); err != nil {
				return err
			}
			err = stageTree(dir, tmp, after.Files)
		} else {
			if len(after.Data) > maxSize {
				return fault.TooLarge
			}
			err = writeFile(dir, tmp, after.Data, mode)
		}
		if err != nil {
			if !errors.Is(err, fs.ErrExist) {
				_ = dir.RemoveAll(tmp)
			}
			return err
		}
	}
	cleanup := after.Exists
	defer func() {
		if cleanup {
			_ = dir.RemoveAll(tmp)
		}
	}()
	now, e := read(dir, base, tree)
	if e != nil || !before.Same(now) {
		return fault.Stale
	}
	if !before.Exists {
		if err = move(fd, tmp, base, false); err != nil {
			return err
		}
		cleanup = false
		return handle.Sync()
	}
	if after.Exists {
		if err = move(fd, tmp, base, true); err != nil {
			return err
		}
	} else {
		if err = move(fd, base, tmp, false); err != nil {
			return err
		}
	}
	cleanup = false
	displaced, e := read(dir, tmp, tree)
	if e != nil || !before.Same(displaced) {
		// Never replace another writer's new value during a rollback.
		if current, e := read(dir, base, tree); e == nil && current.Digest() == after.Digest() {
			if move(fd, tmp, base, after.Exists) == nil {
				cleanup = after.Exists
			}
		}
		return fault.Stale
	}
	if err = dir.RemoveAll(tmp); err != nil {
		return err
	}
	return handle.Sync()
}

func stageTree(dir *os.Root, tmp string, files Tree) error {
	if len(files) == 0 || len(files) > maxFiles {
		return fault.Item
	}
	root, err := dir.OpenRoot(tmp)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !safeRelative(name) {
			return fault.Unsafe
		}
		if d := path.Dir(name); d != "." {
			if err = root.MkdirAll(d, 0700); err != nil {
				return err
			}
		}
		if err = writeFile(root, name, files[name], 0600); err != nil {
			return err
		}
	}
	staged, err := read(dir, tmp, true)
	if err != nil || staged.Digest() != files.Digest() {
		return fault.Stale
	}
	return nil
}
func writeFile(root *os.Root, name string, b []byte, mode fs.FileMode) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
