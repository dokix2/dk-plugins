package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	sdk "github.com/dokix2/dk-plugins/sdk"
	"github.com/dokix2/dk-plugins/sdk/strictjson"
)

const pluginSchema = 4

// Only distribution facts belong in release.json. Neither an old declaration
// nor hand-written protocol fields can replace the registration from code.
type metadata struct {
	ID              string          `json:"id"`
	Description     string          `json:"description"`
	Keywords        []string        `json:"keywords,omitempty"`
	Requires        json.RawMessage `json:"requires,omitempty"`
	RequiresPlugins json.RawMessage `json:"requires_plugins"`
}

type releaseTemplate struct {
	metadata
	Capabilities sdk.Capabilities `json:"capabilities"`
}

func loadTemplate(ctx context.Context, dir string, s spec, compile builder) (releaseTemplate, error) {
	var t releaseTemplate
	data, err := readSmall(filepath.Join(dir, "release.json"))
	if err != nil {
		return t, err
	}
	if !strictjson.Decode(data, &t.metadata) || t.ID != s.ID || t.Description == "" ||
		len(t.RequiresPlugins) == 0 || t.RequiresPlugins[0] != '[' || len(t.Requires) > 0 && t.Requires[0] != '[' {
		return t, errors.New("release.json requires a matching id, description and requires_plugins array; omit generated fields")
	}
	d, err := registration(ctx, dir, s, compile)
	if err != nil {
		return t, err
	}
	if d.ID != t.ID {
		return t, errors.New("SDK registration does not match release.json")
	}
	t.Capabilities = d.Capabilities
	return t, nil
}

type declarationBuffer struct{ buf bytes.Buffer }

func (b *declarationBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 64<<10 {
		return 0, sdk.ErrRegistration
	}
	return b.buf.Write(p)
}

// This is a build step for trusted source, never a probe of an installed or
// downloaded plugin. The temporary native executable cannot ship in the bundle.
func registration(ctx context.Context, dir string, s spec, compile builder) (sdk.Declaration, error) {
	var empty sdk.Declaration
	tmp, err := os.MkdirTemp("", "dk-declaration-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(tmp)
	// The macOS temporary root is often an alias (/var -> /private/var).
	// Keep HOME and TMPDIR identical to the physical working directory.
	tmp, err = filepath.Abs(tmp)
	if err == nil {
		tmp, err = filepath.EvalSymlinks(tmp)
	}
	if err != nil {
		return empty, err
	}
	job := buildTarget{Dir: dir, ID: s.ID, Version: s.Version, Platform: runtime.GOOS + "-" + runtime.GOARCH,
		Output: filepath.Join(tmp, "registration"), Declaration: true}
	if err := compile(ctx, job); err != nil {
		return empty, fmt.Errorf("build SDK registration: %w", err)
	}
	info, err := os.Lstat(job.Output)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return empty, sdk.ErrRegistration
	}
	run, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(run, job.Output)
	cmd.Dir = tmp
	cmd.Env = []string{"HOME=" + tmp, "TMPDIR=" + tmp, "PATH=/usr/bin:/bin", "GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0"}
	cmd.WaitDelay = time.Second
	var out declarationBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if run.Err() != nil {
			return empty, run.Err()
		}
		return empty, sdk.ErrRegistration
	}
	return sdk.ParseDeclaration(out.buf.Bytes())
}

func (t releaseTemplate) manifest(s spec, files []asset) (json.RawMessage, error) {
	entries := map[string]artifact{}
	for _, a := range files {
		source := a.Name
		if s.Repo != "" {
			source = "github-release:" + s.Repo + "/" + s.Tag + "/" + a.Name
		}
		entries[a.Platform] = artifact{Source: source, SHA256: a.SHA256}
	}
	return json.Marshal(struct {
		Schema   int    `json:"schema"`
		Version  string `json:"version"`
		Protocol int    `json:"protocol"`
		releaseTemplate
		Platforms map[string]artifact `json:"platforms"`
	}{pluginSchema, s.Version, 1, t, entries})
}
