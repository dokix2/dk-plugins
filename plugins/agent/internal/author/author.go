// Package author operates on one author's explicit work tree. It is never
// reachable from a resource callback or an installation/synchronization.
package author

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/codec"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/targets"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

var ErrBump = errors.New("expected major, minor, patch or a higher exact version")
var ErrReview = errors.New("review the current plan and repeat with --yes --plan-id ID")
var ErrChanged = errors.New("the reviewed item or destination changed; review again")

type Request struct {
	Action, Directory, Item, Bump string
}

// Approval is the native terminal's confirmation. Structured callers pass
// only Request and use the host's plan bound to the installed release.
type Approval struct {
	Yes    bool
	PlanID string
}

type Report struct {
	Schema      int          `json:"schema"`
	Action      string       `json:"action"`
	Item        string       `json:"item,omitempty"`
	Version     string       `json:"version,omitempty"`
	Desired     string       `json:"desired,omitempty"`
	Content     string       `json:"content_sha256,omitempty"`
	Changed     []string     `json:"files,omitempty"`
	Offers      []wire.Offer `json:"items,omitempty"`
	Publication *Publication `json:"publication,omitempty"`
	PlanID      string       `json:"plan_id,omitempty"`
	State       string       `json:"state"`
}

type Publisher interface {
	Review(context.Context, string, string, items.Item) (Publication, error)
	Send(context.Context, string, Publication) error
}

// Plan binds a preview to the exact inputs used for writing. The revision
// covers the resolved root even when two work trees have identical contents.
type Plan struct {
	Report
	Revision string `json:"revision,omitempty"`
	apply    func() error
}

func Run(ctx context.Context, q Request, p Publisher, a Approval) (Report, error) {
	if a.Yes != (a.PlanID != "") || a.Yes && (!items.Digest(a.PlanID) || q.Action == "validate") {
		return Report{}, ErrReview
	}
	plan, err := Prepare(ctx, q, p)
	if err != nil {
		return Report{}, err
	}
	plan.PlanID = plan.Revision
	if !a.Yes {
		return plan.Report, nil
	}
	if a.PlanID != plan.Revision {
		return plan.Report, ErrChanged
	}
	return plan.Apply(ctx)
}

// Prepare never edits files or sends a commit. Both entry points recompute it
// on apply, then compare their own reviewed input before invoking Apply.
func Prepare(ctx context.Context, q Request, p Publisher) (Plan, error) {
	r := Plan{Report: Report{Schema: 1, Action: q.Action, Item: q.Item, State: "ok"}}
	if q.Directory == "" {
		q.Directory = "."
	}
	root, e := filepath.Abs(q.Directory)
	if e != nil {
		return r, fault.Unsafe
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return r, fault.Unsafe
	}
	c := items.Catalog{Root: root}
	if err := c.Check(); err != nil {
		return r, err
	}
	if err := checkWorkTree(ctx, root); err != nil {
		return r, err
	}
	if q.Action == "validate" {
		if q.Item != "" || q.Bump != "" {
			return r, fault.Invalid
		}
		keys, err := c.Names()
		if err != nil {
			return r, err
		}
		for _, k := range keys {
			it, err := c.Read(k)
			if err != nil {
				return r, fmt.Errorf("%s: %w", k, err)
			}
			v, err := targets.Offer(it)
			if err != nil {
				return r, fmt.Errorf("%s: %w", k, err)
			}
			r.Offers = append(r.Offers, v)
		}
		return r, nil
	}
	kind, _, dir, err := items.Split(q.Item)
	if err != nil {
		return r, err
	}
	it, err := c.Read(q.Item)
	if err != nil {
		return r, err
	}
	if _, err = targets.Offer(it); err != nil {
		return r, err
	}
	r.Version, r.Content = it.Version, it.Content
	r.State = "changes"

	switch q.Action {
	case "version":
		file := dir + "/" + kind + ".json"
		r.Changed = []string{file}
		r.Desired, err = nextVersion(it.Version, q.Bump)
		if err != nil {
			return r, err
		}
		fs := storage.Store{Home: root}
		old, e := fs.Read(file, false)
		if e != nil {
			return r, e
		}
		doc, e := codec.Parse(old.Data, true)
		if e != nil {
			return r, e
		}
		var before string
		value := doc.Field("version")
		if value == nil || json.Unmarshal(value.Bytes(old.Data), &before) != nil || before != it.Version {
			return r, ErrChanged
		}
		data, _ := json.Marshal(r.Desired)
		next := storage.Value{Exists: true, Data: value.Replace(old.Data, data)}
		r.apply = func() error {
			latest, e := c.Read(q.Item)
			if e != nil || latest.Content != it.Content {
				return ErrChanged
			}
			return fs.Replace(file, old, next)
		}
	case "publish":
		if p == nil || q.Bump != "" {
			return r, fault.Invalid
		}
		v, e := p.Review(ctx, root, q.Item, it)
		if e != nil {
			return r, e
		}
		r.Publication = &v
		r.Changed = v.Files
		if v.Head == v.Base {
			r.State = "ok"
		}
		r.apply = func() error { return p.Send(ctx, root, v) }
	default:
		return r, fault.Invalid
	}
	r.Revision = storage.Fingerprint(root, r.Report)
	return r, nil
}

func (p Plan) Apply(ctx context.Context) (Report, error) {
	r := p.Report
	if p.apply == nil || p.Revision == "" {
		return r, fault.Invalid
	}
	if r.State != "changes" {
		return r, nil
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if err := p.apply(); err != nil {
		return r, err
	}
	r.State = "ok"
	return r, nil
}

func nextVersion(have, request string) (string, error) {
	v := "v" + strings.TrimPrefix(have, "v")
	if items.Version(request) && semver.Compare("v"+strings.TrimPrefix(request, "v"), v) > 0 {
		return request, nil
	}
	if !items.Version(have) || strings.ContainsAny(have, "-+") {
		return "", ErrBump
	}
	parts := strings.Split(v[1:], ".")
	for i, key := range []string{"major", "minor", "patch"} {
		if key != request {
			continue
		}
		n, e := strconv.ParseUint(parts[i], 10, 63)
		if e != nil {
			return "", fault.Invalid
		}
		parts[i] = strconv.FormatUint(n+1, 10)
		for j := i + 1; j < 3; j++ {
			parts[j] = "0"
		}
		version := strings.Join(parts, ".")
		if strings.HasPrefix(have, "v") {
			version = "v" + version
		}
		if !items.Version(version) {
			return "", fault.Invalid
		}
		return version, nil
	}
	return "", ErrBump
}
