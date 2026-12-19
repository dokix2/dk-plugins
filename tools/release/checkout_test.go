package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceCatalog(t *testing.T) {
	const filename = "marketplace.json"
	p := plan{Base: digest([]byte("before")), Market: digest([]byte("after"))}
	for _, tc := range []struct {
		name, old, next, want string
		success               bool
	}{
		{"local changes", "edited", "after", "edited", false},
		{"staging changes", "before", "substitute", "before", false},
		{"approved", "before", "after", "after", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, stage := t.TempDir(), t.TempDir()
			for dir, data := range map[string]string{root: tc.old, stage: tc.next} {
				if err := os.WriteFile(filepath.Join(dir, filename), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := replaceCatalog(root, stage, p); (err == nil) != tc.success {
				t.Fatal("unexpected replace result", err)
			}
			b, err := readSmall(filepath.Join(root, filename))
			if err != nil || string(b) != tc.want {
				t.Fatal(string(b), err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != filename {
				t.Fatal("temporary index not cleaned up", entries, err)
			}
		})
	}
}

func TestRejectLinkedAndOversizedFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "output")
	link := filepath.Join(root, "link")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", maxJSON+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readSmall(path); err == nil {
		t.Fatal("accepted large manifest")
	}
	if _, _, err := fingerprint(link); err == nil {
		t.Fatal("followed an asset symlink")
	}
	if _, err := readSmall(root); err == nil {
		t.Fatal("accepted a directory")
	}
}
