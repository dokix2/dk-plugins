// Package manager implements the five operations selected by the host. It
// neither chooses the next step nor calls other plugins, Git or the host.
package manager

import (
	"crypto/subtle"
	"slices"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/targets"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

type Source interface {
	Names() ([]string, error)
	Read(string) (items.Item, error)
}
type Target interface {
	Project(wire.Request, storage.Tree) (targets.Change, error)
	Write(targets.Change) error
}

type Service struct {
	Open  func(string) Source
	Local func() (Target, error)
}

var _ wire.Manager = Service{}

func (s Service) Describe(root string, choices []wire.Choice) (wire.Catalog, error) {
	var out wire.Catalog
	c := s.Open(root)
	if len(choices) == 0 {
		keys, err := c.Names()
		if err != nil {
			return out, err
		}
		out.Offers = make([]wire.Offer, 0, len(keys))
		for _, key := range keys {
			it, err := c.Read(key)
			if err != nil {
				return wire.Catalog{}, err
			}
			offer, err := targets.Offer(it)
			if err != nil {
				return wire.Catalog{}, err
			}
			out.Offers = append(out.Offers, offer)
		}
		return out, nil
	}
	seen := map[string]bool{}
	for _, choice := range choices {
		if len(choice.Enabled) > 32 || !slices.IsSorted(choice.Enabled) {
			return wire.Catalog{}, fault.Selection
		}
		it, err := c.Read(choice.Item)
		if err != nil {
			return wire.Catalog{}, err
		}
		d, err := targets.Describe(it, choice)
		if err != nil {
			return wire.Catalog{}, err
		}
		if seen[d.Definition.Key] {
			return wire.Catalog{}, fault.Selection
		}
		seen[d.Definition.Key] = true
		out.Descriptions = append(out.Descriptions, d)
	}
	return out, nil
}

// Project from a fresh snapshot for each request. Offline status and removal
// use the saved receipt only, without opening the source marketplace.
func (s Service) project(req wire.Request, local Target) (targets.Change, error) {
	var skill storage.Tree
	if req.Root != "" {
		want := req.Desired
		item, err := s.Open(req.Root).Read(want.Item)
		if err != nil {
			return targets.Change{}, err
		}
		d, err := targets.Describe(item, wire.Choice{Item: want.Item, Target: want.Target, Enabled: want.Definition.Enabled})
		if err != nil {
			return targets.Change{}, err
		}
		if storage.Fingerprint(d) != storage.Fingerprint(want.Description) {
			return targets.Change{}, fault.Stale
		}
		skill = item.Skill
	}
	return local.Project(req, skill)
}

func (s Service) Inspect(req wire.Request) (wire.Observation, error) {
	local, err := s.Local()
	if err != nil {
		return wire.Observation{}, err
	}
	change, err := s.project(req, local)
	return change.Observation, err
}

func (s Service) checked(req wire.Request, local Target) (targets.Change, error) {
	change, err := s.project(req, local)
	if err != nil {
		return targets.Change{}, err
	}
	prev, next := "", ""
	if req.Previous != nil {
		prev = req.Previous.Stamp
	}
	if req.Desired != nil {
		next = req.Desired.Stamp
	}
	if change.Observation.Actual != prev || change.Observation.Expected != next {
		return targets.Change{}, fault.Stale
	}
	return change, nil
}

func (s Service) Prepare(req wire.Request) (string, error) {
	local, err := s.Local()
	if err != nil {
		return "", err
	}
	change, err := s.checked(req, local)
	if err != nil {
		return "", err
	}
	return change.Seal(req), nil
}

func (s Service) Activate(req wire.Request) error { return s.write(req) }
func (s Service) Detach(req wire.Request) error   { return s.write(req) }

func (s Service) write(req wire.Request) error {
	local, err := s.Local()
	if err != nil {
		return err
	}
	change, err := s.checked(req, local)
	if err != nil {
		return err
	}
	seal := change.Seal(req)
	if seal == "" || subtle.ConstantTimeCompare([]byte(seal), []byte(req.Prepared)) != 1 {
		return fault.Stale
	}
	return local.Write(change)
}
