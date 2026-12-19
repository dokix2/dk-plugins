package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type plan struct {
	Public   bool    `json:"public"`
	Indexed  bool    `json:"indexed"`
	Schema   int     `json:"schema"`
	ID       string  `json:"id"`
	Version  string  `json:"version"`
	Previous string  `json:"previous,omitempty"`
	Repo     string  `json:"repository"`
	Commit   string  `json:"commit"`
	Branch   string  `json:"branch"`
	Tag      string  `json:"tag"`
	Assets   []asset `json:"assets"`
	Base     string  `json:"previous_marketplace_sha256"`
	Plugin   string  `json:"plugin_sha256"`
	Market   string  `json:"marketplace_sha256"`
}

type report struct {
	State  string `json:"state"`
	Clean  bool   `json:"clean"`
	PlanID string `json:"plan_id"`
	Dir    string `json:"directory"`
	Plan   plan   `json:"plan"`
}

func prepare(ctx context.Context, root, stage string, h host, src checkout, r request) (report, error) {
	s := spec{ID: r.ID, Version: r.Version, Repo: src.Repo, Tag: r.ID + "-v" + r.Version}
	base, err := readSmall(filepath.Join(root, "marketplace.json"))
	if err != nil {
		return report{}, err
	}
	remaining, old, err := h.base(ctx, base, s, r.Indexed)
	if err != nil {
		return report{}, err
	}
	assets, _, err := build(ctx, root, stage, s, platforms, goBuild)
	if err != nil {
		return report{}, err
	}
	if err = h.candidate(ctx, remaining, stage); err != nil {
		return report{}, err
	}
	// Commit distribution notices to the same approval as the binaries.
	// Only the build products belong in the executable platform map.
	for _, name := range []string{"LICENSE", "THIRD_PARTY_NOTICES"} {
		data, err := readSmall(filepath.Join(root, name))
		if err != nil {
			return report{}, fmt.Errorf("read %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(stage, name), data, 0600); err != nil {
			return report{}, err
		}
		assets = append(assets, asset{Name: name, Size: int64(len(data)), SHA256: digest(data)})
	}
	p := plan{Schema: 1, Public: r.Public, Indexed: r.Indexed, ID: s.ID, Version: s.Version, Previous: old, Repo: s.Repo, Commit: src.Commit, Branch: src.Branch, Tag: s.Tag, Assets: assets, Base: digest(base)}
	p.Plugin, _, err = fingerprint(filepath.Join(stage, "plugin.json"))
	if err != nil {
		return report{}, err
	}
	p.Market, _, err = fingerprint(filepath.Join(stage, "marketplace.json"))
	if err != nil {
		return report{}, err
	}
	if r.Indexed && p.Market != p.Base {
		return report{}, errors.New("rebuilt marketplace differs from the committed index")
	}
	var sums strings.Builder
	for _, a := range assets {
		fmt.Fprintf(&sums, "%s  %s\n", a.SHA256, a.Name)
	}
	if err = os.WriteFile(filepath.Join(stage, "SHA256SUMS"), []byte(sums.String()), 0600); err != nil {
		return report{}, err
	}
	p.Assets = append(p.Assets, asset{Name: "SHA256SUMS", Size: int64(sums.Len()), SHA256: digest([]byte(sums.String()))})
	if err = writeJSON(filepath.Join(stage, "plan.json"), p); err != nil {
		return report{}, err
	}
	id, _, err := fingerprint(filepath.Join(stage, "plan.json"))
	if err != nil {
		return report{}, err
	}
	return report{State: "preview", Clean: src.Clean, PlanID: id, Dir: bundlePath(root, s.Tag, id), Plan: p}, nil
}

func bundlePath(root, tag, id string) string {
	return filepath.Join(root, ".releases", tag+"-"+id[:16])
}

// A preview is immutable. A repeat build must reproduce all reviewed files,
// and a publish always uses the freshly built, private staging directory.
func verifyBundle(stage, reviewed string) error {
	st, err := os.Lstat(reviewed)
	if err != nil || !st.IsDir() {
		return errors.New("review bundle missing; preview first")
	}
	files, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	saved, err := os.ReadDir(reviewed)
	if err != nil || len(files) != len(saved) {
		return errors.New("review bundle changed")
	}
	for _, entry := range files {
		a, _, err := fingerprint(filepath.Join(stage, entry.Name()))
		if err != nil {
			return err
		}
		b, _, err := fingerprint(filepath.Join(reviewed, entry.Name()))
		if err != nil || a != b {
			return fmt.Errorf("review bundle changed: %s", entry.Name())
		}
	}
	return nil
}

func release(ctx context.Context, root string, r request) (report, error) {
	var empty report
	base := filepath.Join(root, ".releases")
	if err := os.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return empty, err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return empty, errors.New("expected a local .releases directory")
	}
	if r.Publish {
		lock, err := os.Open(base)
		if err != nil {
			return empty, err
		}
		defer lock.Close()
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return empty, errors.New("cannot lock .releases for publication")
		}
	}
	src, err := inspect(ctx, root)
	if err != nil {
		return empty, err
	}
	if r.Publish && (!src.Clean || src.Branch == "") {
		return empty, errors.New("publish from a clean default branch; review local changes first")
	}
	tmp, err := os.MkdirTemp("", "dk-plugin-release-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(tmp)
	h, err := newHost(ctx, root, tmp)
	if err != nil {
		return empty, err
	}
	stage, err := os.MkdirTemp(base, ".stage-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(stage)
	out, err := prepare(ctx, root, stage, h, src, r)
	if err != nil {
		return empty, err
	}
	guard := func() error {
		now, err := inspect(ctx, root)
		if err != nil || now != src {
			return errors.New("checkout changed; preview again")
		}
		b, err := readSmall(filepath.Join(root, "marketplace.json"))
		if err != nil || digest(b) != out.Plan.Base {
			return errors.New("marketplace changed; preview again")
		}
		return nil
	}
	if err = guard(); err != nil {
		return empty, err
	}
	if !r.Publish {
		if _, err = os.Lstat(out.Dir); errors.Is(err, os.ErrNotExist) {
			return out, os.Rename(stage, out.Dir)
		}
		return out, verifyBundle(stage, out.Dir)
	}
	if out.PlanID != r.Approval {
		return empty, errors.New("release plan changed; preview again")
	}
	if err = verifyBundle(stage, out.Dir); err != nil {
		return empty, err
	}
	if err = publish(ctx, github{repo: src.Repo}, out, stage, guard); err != nil {
		return empty, err
	}
	if err = guard(); err != nil {
		return empty, err
	}
	if !out.Plan.Indexed {
		if err = replaceCatalog(root, stage, out.Plan); err != nil {
			return empty, err
		}
	}
	out.State = "published"
	return out, nil
}
