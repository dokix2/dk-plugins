package author

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
)

func TestMarketEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int64
		want error
	}{
		{"docs/MarketPlace.json", 1, fault.Mixed},
		{"child/.Git/config", 1, fault.Unsafe},
		{"../outside", 1, fault.Unsafe},
		{"a\tb", 1, fault.Unsafe},
		{"FILE.md", 1, fault.Unsafe},
		{"large.md", 32 << 20, fault.TooLarge},
		{"total.md", (32 << 20) - 1, nil},
	} {
		var tree marketTree
		if e := tree.add("file.md", 1); e != nil {
			t.Fatal(e)
		}
		if e := tree.add(tc.name, tc.size); !errors.Is(e, tc.want) {
			t.Fatal(tc.name, e)
		}
	}
}

func TestCheckWorkTree(t *testing.T) {
	dir := t.TempDir()
	meta := filepath.Join(dir, ".git", "hooks")
	if e := os.MkdirAll(meta, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(meta, "pre-push"), []byte("not content"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := checkWorkTree(t.Context(), dir); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, "outside")
	if e := os.Symlink(t.TempDir(), p); e != nil {
		t.Fatal(e)
	}
	if e := checkWorkTree(t.Context(), dir); !errors.Is(e, fault.Unsafe) {
		t.Fatal(e)
	}
	if e := os.Remove(p); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("binary"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := checkWorkTree(t.Context(), dir); !errors.Is(e, fault.Unsafe) {
		t.Fatal(e)
	}
}
