package main

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
)

const maxJSON = 1 << 20
const maxArtifact = 512 << 20

var platforms = []string{"darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"}

type asset struct {
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// Build implementations produce one native executable. Manifests, hashes
// and publication rules stay the same when a new compiler is introduced.
type buildTarget struct {
	Dir, ID, Version, Platform, Output string
	Declaration                        bool
}
type builder func(context.Context, buildTarget) error

func goBuild(ctx context.Context, target buildTarget) error {
	goos, arch, _ := strings.Cut(target.Platform, "-")
	args := []string{"build", "-trimpath", "-mod=readonly", "-buildvcs=false",
		"-ldflags", "-s -w -X main.version=" + target.Version, "-o", target.Output}
	if target.Declaration {
		args = append(args, "-tags=dk_declaration")
	}
	cmd := exec.CommandContext(ctx, "go", append(args, "./cmd/dk-"+target.ID)...)
	cmd.Dir = target.Dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch, "GOAMD64=v1", "GOARM64=v8.0")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	info, err := buildinfo.ReadFile(target.Output)
	if err != nil {
		return fmt.Errorf("expected a Go executable: %w", err)
	}
	settings := map[string]string{}
	for _, v := range info.Settings {
		settings[v.Key] = v.Value
	}
	if settings["GOOS"] != goos || settings["GOARCH"] != arch || settings["CGO_ENABLED"] != "0" {
		return errors.New("unexpected target in built executable")
	}
	return nil
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func openRegular(path string, limit int64) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > limit {
		f.Close()
		return nil, nil, fmt.Errorf("expected a nonempty regular file up to %d bytes: %s", limit, path)
	}
	return f, st, nil
}

func readSmall(path string) ([]byte, error) {
	f, st, err := openRegular(path, maxJSON)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxJSON+1))
	if err != nil || int64(len(data)) != st.Size() {
		return nil, fmt.Errorf("could not read %s", path)
	}
	return data, nil
}

func fingerprint(path string) (string, int64, error) {
	f, st, err := openRegular(path, maxArtifact)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxArtifact+1))
	if err != nil || n != st.Size() {
		return "", 0, fmt.Errorf("could not verify %s", path)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}

type artifact struct {
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
}

type spec struct {
	ID, Version, Repo, Tag string
}

func build(ctx context.Context, root, out string, s spec, targets []string, compile builder) ([]asset, json.RawMessage, error) {
	dir := filepath.Join(root, "plugins", s.ID)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return nil, nil, fmt.Errorf("expected a plugin directory at %s", dir)
	}
	template, err := loadTemplate(ctx, dir, s, compile)
	if err != nil {
		return nil, nil, err
	}
	var files []asset
	for _, target := range targets {
		name := "dk-" + s.ID
		if s.Repo != "" {
			name += "_" + strings.ReplaceAll(target, "-", "_")
		}
		dest := filepath.Join(out, name)
		job := buildTarget{Dir: dir, ID: s.ID, Version: s.Version, Platform: target, Output: dest}
		if err := compile(ctx, job); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", target, err)
		}
		hash, size, err := fingerprint(dest)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, asset{Platform: target, Name: name, Size: size, SHA256: hash})
	}
	plugin, err := template.manifest(s, files)
	if err != nil {
		return nil, nil, err
	}
	if s.Repo != "" {
		if err = writeJSON(filepath.Join(out, "plugin.json"), plugin); err != nil {
			return nil, nil, err
		}
	}
	return files, plugin, nil
}

// Local builds remain usable without a dk checkout or any Git remote.
func localBuild(ctx context.Context, root, id, out string, optional ...string) error {
	platform := runtime.GOOS + "-" + runtime.GOARCH
	if !slices.Contains(platforms, platform) {
		return fmt.Errorf("unsupported local platform %s", platform)
	}
	if err := os.Mkdir(out, 0700); err != nil {
		return fmt.Errorf("choose a new output directory: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(out)
		}
	}()
	plugins, err := localPrograms(ctx, root, out, id, platform, goBuild, optional...)
	if err != nil {
		return err
	}
	if err = writeJSON(filepath.Join(out, "plugin.json"), plugins[0]); err != nil {
		return err
	}
	market := filepath.Join(out, "marketplace.json")
	if err := writeJSON(market, catalog{Schema: pluginSchema, Name: "Local plugins", Plugins: plugins}); err != nil {
		return err
	}
	ok = true
	return nil
}
