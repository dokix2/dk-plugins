package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var originRE = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$`)

func repoName(address string) (string, error) {
	m := originRE.FindStringSubmatch(strings.TrimSuffix(address, ".git"))
	if m == nil || strings.Contains(m[1], "..") {
		return "", errors.New("expected one GitHub origin without embedded credentials")
	}
	return strings.ToLower(m[1]), nil
}

type checkout struct {
	Repo, Commit, Branch string
	Clean                bool
}

func inspect(ctx context.Context, root string) (checkout, error) {
	var c checkout
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = root
		b, e := cmd.Output()
		if e != nil {
			return "", fmt.Errorf("git %s failed in the plugin repository", args[0])
		}
		return strings.TrimSuffix(string(b), "\n"), nil
	}
	if dir, err := git("rev-parse", "--show-toplevel"); err != nil || dir != root {
		return c, errors.New("expected the root of the plugin Git checkout")
	}
	if target, err := git("remote", "get-url", "--all", "origin"); err != nil {
		return c, err
	} else if c.Repo, err = repoName(target); err != nil {
		return c, err
	}
	dest, err := git("remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return c, err
	}
	if push, e := repoName(dest); e != nil || push != c.Repo {
		return c, errors.New("origin's fetch and push repositories must match")
	}
	c.Commit, err = git("rev-parse", "--verify", "HEAD")
	if err != nil {
		return c, err
	}
	c.Branch, err = git("branch", "--show-current")
	if err != nil {
		return c, err
	}
	state, err := git("status", "--porcelain=v1", "--untracked-files=normal")
	if err != nil {
		return c, err
	}
	c.Clean = state == ""
	return c, nil
}

// Release publication is the only operation allowed to replace this one
// tracked file. A failed upload never reaches this function.
func replaceCatalog(root, dir string, approved plan) error {
	path := filepath.Join(root, "marketplace.json")
	src, err := readSmall(filepath.Join(dir, "marketplace.json"))
	if err != nil {
		return err
	}
	if digest(src) != approved.Market {
		return errors.New("staged marketplace.json differs from the approved plan; kept the local file")
	}
	f, err := os.CreateTemp(root, ".marketplace-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular marketplace.json")
	}
	if err = f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if _, err = f.Write(src); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	now, err := readSmall(path)
	if err != nil || digest(now) != approved.Base {
		return errors.New("marketplace.json changed during publication; kept the local file")
	}
	return os.Rename(f.Name(), path)
}
