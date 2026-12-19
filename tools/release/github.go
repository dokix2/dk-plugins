package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// gh owns authentication. Never forward its private response body or
// credentials to the plan, build logs, command arguments or release notes.
type github struct{ repo string }

func (g github) run(ctx context.Context, op string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_HOST=github.com", "GH_DEBUG=", "GH_FORCE_TTY=", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_PAGER=cat")
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("GitHub %s failed for %s (%w); check the remote state before retrying the same plan", op, g.repo, err)
	}
	return data, nil
}

func (g github) Inspect(ctx context.Context, p plan) (remoteState, error) {
	var out remoteState
	base := "repos/" + g.repo
	meta, err := g.run(ctx, "repository check", "api", base, "--jq", `[.full_name,.default_branch,.private,.archived,.permissions.push] | @tsv`)
	if err != nil {
		return out, err
	}
	parts := strings.Split(strings.TrimSpace(string(meta)), "\t")
	if len(parts) != 5 || !strings.EqualFold(parts[0], p.Repo) || parts[1] != p.Branch || parts[2] != strconv.FormatBool(!p.Public) || parts[3] != "false" || parts[4] != "true" {
		return out, errors.New("expected a writable origin on its default branch with the reviewed visibility (private unless --public)")
	}
	head, err := g.run(ctx, "default branch check", "api", base+"/commits/"+url.PathEscape(p.Branch), "--jq", ".sha")
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(string(head)) != p.Commit {
		return out, errors.New("remote branch does not match the reviewed commit")
	}
	ref := "tags/" + p.Tag
	sha, err := g.run(ctx, "tag check", "api", base+"/git/matching-refs/tags/"+url.PathEscape(p.Tag), "--jq", fmt.Sprintf(`.[] | select(.ref == %q) | .object.sha`, "refs/"+ref))
	if err != nil {
		return out, err
	}
	out.TagCommit = strings.TrimSpace(string(sha))
	// The list includes drafts with push access. An empty successful list
	// is distinct from a missing permission or a failed network request.
	filter := fmt.Sprintf(`.[] | select(.tag_name == %q) | {id, tag_name, target_commitish, body, draft, prerelease, assets: [.assets[] | {name, state, digest, size}]}`, p.Tag)
	raw, err := g.run(ctx, "release check", "api", "--paginate", base+"/releases?per_page=100", "--jq", filter)
	if err != nil {
		return out, err
	}
	if len(strings.TrimSpace(string(raw))) != 0 {
		var rel remoteRelease
		if json.Unmarshal(raw, &rel) != nil {
			return out, errors.New("ambiguous release response")
		}
		out.Release = &rel
	}
	return out, nil
}

func (g github) CreateDraft(ctx context.Context, r report) error {
	args := []string{"release", "create", r.Plan.Tag, "--repo", "github.com/" + g.repo, "--draft", "--target", r.Plan.Commit, "--title", r.Plan.Tag, "--notes", r.note()}
	if r.Plan.prerelease() {
		args = append(args, "--prerelease")
	}
	_, err := g.run(ctx, "create draft", args...)
	return err
}
func (g github) Upload(ctx context.Context, tag, file string) error {
	_, err := g.run(ctx, "upload asset", "release", "upload", tag, file, "--repo", "github.com/"+g.repo)
	return err
}
func (g github) Publish(ctx context.Context, id int64) error {
	_, err := g.run(ctx, "publish draft", "api", "--method", "PATCH", "repos/"+g.repo+"/releases/"+strconv.FormatInt(id, 10), "-F", "draft=false", "-f", "make_latest=false", "--silent")
	return err
}
