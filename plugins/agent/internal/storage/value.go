// Package storage reads bounded, regular files below one trusted root.
// Settings use file snapshots. An installed skill is a single directory.
package storage

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
)

const maxSize = 8 << 20
const maxFiles = 256

type Tree map[string][]byte

func (t Tree) Digest() string {
	h := sha256.New()
	var n [8]byte
	for _, name := range slices.Sorted(maps.Keys(t)) {
		binary.BigEndian.PutUint64(n[:], uint64(len(name)))
		h.Write(n[:])
		h.Write([]byte(name))
		sum := sha256.Sum256(t[name])
		h.Write(sum[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}
func Sum(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func Fingerprint(parts ...any) string {
	data, err := json.Marshal(parts)
	if err != nil {
		return ""
	}
	return Sum(data)
}

type Value struct {
	Exists bool
	Data   []byte
	Files  Tree
	info   fs.FileInfo
}

func (v Value) Digest() string {
	if !v.Exists {
		return ""
	}
	if v.Files != nil {
		return v.Files.Digest()
	}
	return Sum(v.Data)
}
func (v Value) Same(other Value) bool {
	if !v.Exists || !other.Exists {
		return v.Exists == other.Exists
	}
	return v.info != nil && other.info != nil && os.SameFile(v.info, other.info) && v.info.Mode() == other.info.Mode() && v.Digest() == other.Digest()
}

type Store struct{ Home string }

func safeInfo(info fs.FileInfo, directory bool) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() || info.Mode()&(fs.ModeSymlink|fs.ModeSetuid|fs.ModeSetgid) != 0 {
		return false
	}
	if directory {
		return info.IsDir()
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0111 == 0 && st.Nlink == 1
}
func safeRelative(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00\r\n")
}

func (s Store) parent(name string, create bool) (*os.Root, string, error) {
	if !filepath.IsAbs(s.Home) || filepath.Clean(s.Home) == "/" || !safeRelative(name) {
		return nil, "", fault.Unsafe
	}
	root, err := os.OpenRoot(s.Home)
	if err != nil {
		return nil, "", err
	}
	if path.Dir(name) == "." {
		return root, name, nil
	}
	for _, part := range strings.Split(path.Dir(name), "/") {
		st, e := root.Lstat(part)
		if create && errors.Is(e, fs.ErrNotExist) {
			if e = root.Mkdir(part, 0700); e == nil {
				st, e = root.Lstat(part)
			}
		}
		if e != nil {
			root.Close()
			return nil, "", e
		}
		if !safeInfo(st, true) {
			root.Close()
			return nil, "", fault.Unsafe
		}
		child, e := root.OpenRoot(part)
		root.Close()
		if e != nil {
			return nil, "", e
		}
		now, e := child.Stat(".")
		if e != nil || !os.SameFile(st, now) {
			child.Close()
			return nil, "", fault.Stale
		}
		root = child
	}
	return root, path.Base(name), nil
}

func (s Store) Read(name string, tree bool) (Value, error) {
	dir, base, err := s.parent(name, false)
	if errors.Is(err, fs.ErrNotExist) {
		return Value{}, nil
	}
	if err != nil {
		return Value{}, err
	}
	defer dir.Close()
	return read(dir, base, tree)
}
func read(dir *os.Root, base string, tree bool) (Value, error) {
	st, e := dir.Lstat(base)
	if errors.Is(e, fs.ErrNotExist) {
		return Value{}, nil
	}
	if e != nil {
		return Value{}, e
	}
	if !safeInfo(st, tree) {
		return Value{}, fault.Unsafe
	}
	v := Value{info: st, Exists: true}
	if !tree {
		v.Data, e = readFile(dir, base, st, maxSize)
		return v, e
	}
	root, e := dir.OpenRoot(base)
	if e != nil {
		return Value{}, e
	}
	defer root.Close()
	if now, e := root.Stat("."); e != nil || !os.SameFile(st, now) {
		return Value{}, fault.Stale
	}
	v.Files = Tree{}
	lower := map[string]bool{}
	dirs := map[string]bool{}
	left := int64(maxSize)
	e = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		key := strings.ToLower(name)
		if len(lower) >= maxFiles || len(name) > 512 || strings.Count(name, "/") > 8 {
			return fault.TooLarge
		}
		if !safeRelative(name) || lower[key] {
			return fault.Unsafe
		}
		lower[key] = true
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !safeInfo(info, d.IsDir()) {
			return fault.Unsafe
		}
		if d.IsDir() {
			dirs[name] = false
			return nil
		}
		b, err := readFile(root, name, info, left)
		if err != nil {
			return err
		}
		left -= int64(len(b))
		v.Files[name] = b
		for p := path.Dir(name); p != "."; p = path.Dir(p) {
			dirs[p] = true
		}
		return nil
	})
	if e != nil {
		return Value{}, e
	}
	// Extra user-created empty subfolders cannot disappear in an update.
	for _, nonempty := range dirs {
		if !nonempty {
			return Value{}, fault.Conflict
		}
	}
	return v, nil
}
func readFile(root *os.Root, name string, info fs.FileInfo, left int64) ([]byte, error) {
	if info.Size() > left {
		return nil, fault.TooLarge
	}
	f, e := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	if now, e := f.Stat(); e != nil || !os.SameFile(info, now) || !safeInfo(now, false) {
		return nil, fault.Stale
	}
	b, e := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if e != nil || int64(len(b)) != info.Size() {
		return nil, fault.Stale
	}
	return b, nil
}
