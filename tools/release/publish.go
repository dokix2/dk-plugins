package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
)

type remoteAsset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}
type remoteRelease struct {
	ID         int64         `json:"id"`
	Tag        string        `json:"tag_name"`
	Target     string        `json:"target_commitish"`
	Body       string        `json:"body"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []remoteAsset `json:"assets"`
}
type remoteState struct {
	Release   *remoteRelease
	TagCommit string
}

// No operation may delete, replace or retag an existing release. The only
// editable remote state is the draft created for this exact approval.
type publisher interface {
	Inspect(context.Context, plan) (remoteState, error)
	CreateDraft(context.Context, report) error
	Upload(context.Context, string, string) error
	Publish(context.Context, int64) error
}

func (p plan) prerelease() bool { return semver.Prerelease("v"+p.Version) != "" }
func (r report) note() string   { return "dk-plugins release plan " + r.PlanID }

// Missing assets are resumable only in an owned draft. A published release
// can satisfy a retry after a lost response or failed local index write.
func missing(r report, st remoteState) ([]asset, error) {
	rel := st.Release
	if rel == nil || rel.ID <= 0 || rel.Tag != r.Plan.Tag || rel.Target != r.Plan.Commit || strings.TrimSpace(rel.Body) != r.note() || rel.Prerelease != r.Plan.prerelease() {
		return nil, errors.New("release is missing or belongs to another plan")
	}
	if st.TagCommit != r.Plan.Commit && (!rel.Draft || st.TagCommit != "") {
		return nil, errors.New("unexpected release tag target")
	}
	need := map[string]asset{}
	for _, a := range r.Plan.Assets {
		need[a.Name] = a
	}
	for _, a := range rel.Assets {
		want, ok := need[a.Name]
		if !ok || a.State != "uploaded" || a.Size != want.Size || a.Digest != "sha256:"+want.SHA256 {
			return nil, errors.New("unexpected remote asset, size or SHA-256; refusing to overwrite")
		}
		delete(need, a.Name)
	}
	if !rel.Draft && len(need) > 0 {
		return nil, errors.New("published release is incomplete")
	}
	var left []asset
	for _, a := range r.Plan.Assets {
		if _, ok := need[a.Name]; ok {
			left = append(left, a)
		}
	}
	return left, nil
}

func publish(ctx context.Context, remote publisher, r report, dir string, guard func() error) error {
	p := r.Plan
	state, err := remote.Inspect(ctx, p)
	if err != nil {
		return err
	}
	if state.Release == nil {
		if state.TagCommit != "" {
			return errors.New("release tag already exists without this release")
		}
		if err = guard(); err != nil {
			return err
		}
		if err = remote.CreateDraft(ctx, r); err != nil {
			return err
		}
		state, err = remote.Inspect(ctx, p)
		if err != nil {
			return err
		}
	}
	left, err := missing(r, state)
	if err != nil {
		return err
	}
	if !state.Release.Draft {
		return nil
	}
	id := state.Release.ID
	for _, a := range left {
		file := filepath.Join(dir, a.Name)
		hash, size, err := fingerprint(file)
		if err != nil || hash != a.SHA256 || size != a.Size {
			return fmt.Errorf("local asset changed: %s", a.Name)
		}
		if err = remote.Upload(ctx, p.Tag, file); err != nil {
			return err
		}
	}
	check := func(draft bool) error {
		current, err := remote.Inspect(ctx, p)
		if err != nil {
			return err
		}
		list, err := missing(r, current)
		if err != nil {
			return err
		}
		if len(list) > 0 || current.Release.ID != id || current.Release.Draft != draft {
			return errors.New("release changed or is incomplete; check and retry the same plan")
		}
		return nil
	}
	if err = check(true); err != nil {
		return err
	}
	if err = guard(); err != nil {
		return err
	}
	if err = remote.Publish(ctx, id); err != nil {
		return err
	}
	return check(false)
}
