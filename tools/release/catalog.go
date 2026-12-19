package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

type catalog struct {
	Schema  int               `json:"schema"`
	Name    string            `json:"name"`
	Plugins []json.RawMessage `json:"plugins"`
}

type host struct{ exe, tmp string }

// Only the public dk commands define the marketplace format. The optional
// explicit executable lets a publisher work without a sibling source tree.
func newHost(ctx context.Context, root, tmp string) (host, error) {
	h := host{tmp: tmp, exe: os.Getenv("DK_RELEASE_DK")}
	if h.exe != "" {
		if !filepath.IsAbs(h.exe) {
			return h, errors.New("DK_RELEASE_DK must be an absolute path")
		}
		return h, nil
	}
	core := os.Getenv("DK_CORE_ROOT")
	if core == "" {
		core = filepath.Join(filepath.Dir(root), "dk")
	}
	h.exe = filepath.Join(tmp, "dk")
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", h.exe, "./cmd/dk")
	cmd.Dir = core
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return h, fmt.Errorf("build validator from %s or set DK_RELEASE_DK: %w", core, err)
	}
	return h, nil
}

func (h host) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, h.exe, args...)
	cmd.Dir = h.tmp
	cmd.Env = []string{"HOME=" + h.tmp, "TMPDIR=" + h.tmp, "PATH=/usr/bin:/bin"}
	cmd.Stderr = os.Stderr
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("dk %s %s: %w", args[0], args[1], err)
	}
	return b, nil
}

type previous struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// Always start from the published index, never from the set of plugin
// source directories currently present in the checkout.
func (h host) base(ctx context.Context, src []byte, s spec, indexed bool) (catalog, string, error) {
	var idx catalog
	path := filepath.Join(h.tmp, "base.json")
	if err := os.WriteFile(path, src, 0600); err != nil {
		return idx, "", err
	}
	if _, err := h.run(ctx, "marketplace", "validate", path); err != nil {
		return idx, "", err
	}
	if err := json.Unmarshal(src, &idx); err != nil {
		return idx, "", err
	}
	for i, entry := range idx.Plugins {
		var old previous
		if err := json.Unmarshal(entry, &old); err != nil {
			return idx, "", err
		}
		if old.ID != s.ID {
			continue
		}
		if indexed && old.Version != s.Version {
			return idx, "", fmt.Errorf("expected %s at version %s in the index", s.ID, s.Version)
		}
		if !indexed && semver.Compare("v"+s.Version, "v"+strings.TrimPrefix(old.Version, "v")) <= 0 {
			return idx, "", fmt.Errorf("%s must be newer than %s (build metadata does not raise precedence)", s.ID, old.Version)
		}
		idx.Plugins = slices.Delete(idx.Plugins, i, i+1)
		return idx, old.Version, nil
	}
	if indexed {
		return idx, "", fmt.Errorf("expected %s in the index", s.ID)
	}
	return idx, "", nil
}

func (h host) candidate(ctx context.Context, remaining catalog, dir string) error {
	plugin := filepath.Join(dir, "plugin.json")
	if _, err := h.run(ctx, "plugin", "validate", plugin); err != nil {
		return err
	}
	args := []string{"marketplace", "build", "--name=" + remaining.Name, plugin}
	for i, raw := range remaining.Plugins {
		path := filepath.Join(h.tmp, fmt.Sprintf("peer-%d.json", i))
		if err := os.WriteFile(path, raw, 0600); err != nil {
			return err
		}
		args = append(args, path)
	}
	buf, err := h.run(ctx, args...)
	if err != nil {
		return err
	}
	var next catalog
	if err = json.Unmarshal(buf, &next); err != nil {
		return err
	}
	if len(next.Plugins) != len(remaining.Plugins)+1 || next.Name != remaining.Name {
		return errors.New("unexpected marketplace result")
	}
	// Keep the declared schema when the first plugin uses an older subset.
	dst := filepath.Join(dir, "marketplace.json")
	next.Schema = max(next.Schema, remaining.Schema)
	if err = writeJSON(dst, next); err != nil {
		return err
	}
	_, err = h.run(ctx, "marketplace", "validate", dst)
	return err
}
