package author

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
)

// These are the envelope limits for content accepted by resource v1. Check
// the whole source, not just the item being edited. The host independently
// checks the immutable snapshot, which may differ from this work tree.
type marketTree struct {
	seen  map[string]bool
	bytes int64
}

func (m *marketTree) add(name string, size int64) error {
	key := strings.ToLower(name)
	if filepath.Base(key) == "marketplace.json" {
		return fault.Mixed
	}
	if name == "." || !filepath.IsLocal(name) || filepath.Clean(name) != name ||
		strings.ContainsAny(name, "\x00\t\r\n\\{}$~") || strings.Contains("/"+key+"/", "/.git/") || m.seen[key] {
		return fault.Unsafe
	}
	if size < 0 || size > (32<<20)-m.bytes || len(m.seen) >= 4096 {
		return fault.TooLarge
	}
	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	m.seen[key] = true
	m.bytes += size
	return nil
}

func checkWorkTree(ctx context.Context, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fault.Unsafe
	}
	defer root.Close()
	var tree marketTree
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return fault.Unsafe
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		// Repository metadata is never distributed. A linked worktree has
		// a regular .git file instead of a directory.
		if name == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			if d.Type().IsRegular() {
				return nil
			}
			return fault.Unsafe
		}
		if d.IsDir() {
			return tree.add(name, 0)
		}
		st, err := d.Info()
		if err != nil || !st.Mode().IsRegular() || st.Mode()&0111 != 0 {
			return fault.Unsafe
		}
		return tree.add(name, st.Size())
	})
}
