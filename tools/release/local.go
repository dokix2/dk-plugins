package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dokix2/dk-plugins/sdk/commandv1"
)

const devVersion = "0.0.0-dev"

// Only generated local manifests pin selected same-source peers to dev
// builds. Offering an optional peer never enables it on a user's machine.
func localPrograms(ctx context.Context, root, out, id, platform string, compile builder, optional ...string) ([]json.RawMessage, error) {
	selected := map[string]bool{}
	for _, name := range optional {
		if !commandv1.ValidName(name) || selected[name] {
			return nil, fmt.Errorf("invalid optional plugin %q", name)
		}
		selected[name] = true
	}
	var list []json.RawMessage
	active, done := map[string]bool{}, map[string]bool{}
	var visit func(string, map[string]bool) error
	visit = func(id string, include map[string]bool) error {
		if !commandv1.ValidName(id) || active[id] {
			return fmt.Errorf("invalid or cyclic local dependency %q", id)
		}
		if done[id] {
			return nil
		}
		active[id] = true
		defer delete(active, id)
		_, raw, err := build(ctx, root, out, spec{ID: id, Version: devVersion}, []string{platform}, compile)
		if err != nil {
			return err
		}
		local, dependencies, err := pinLocalPeers(raw, include)
		if err != nil {
			return err
		}
		list = append(list, local)
		for _, peer := range dependencies {
			// Selection applies only to the root, never transitively.
			if err = visit(peer, nil); err != nil {
				return err
			}
		}
		done[id] = true
		return nil
	}
	if err := visit(id, selected); err != nil {
		return nil, err
	}
	return list, nil
}

func pinLocalPeers(raw json.RawMessage, selected map[string]bool) (json.RawMessage, []string, error) {
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, nil, err
	}
	var edges []map[string]json.RawMessage
	if deps := manifest["requires_plugins"]; deps != nil {
		if err := json.Unmarshal(deps, &edges); err != nil {
			return nil, nil, err
		}
	}
	var peers []string
	for _, edge := range edges {
		var id, from string
		var optional bool
		if json.Unmarshal(edge["id"], &id) != nil || json.Unmarshal(edge["from"], &from) != nil ||
			(edge["optional"] != nil && json.Unmarshal(edge["optional"], &optional) != nil) {
			return nil, nil, fmt.Errorf("invalid local plugin dependency")
		}
		if from != "self" || optional && !selected[id] {
			continue
		}
		if optional {
			delete(selected, id)
		}
		peers = append(peers, id)
		delete(edge, "min")
		delete(edge, "before")
		edge["exact"], _ = json.Marshal(devVersion)
	}
	if len(selected) > 0 {
		return nil, nil, fmt.Errorf("choose optional plugins declared by the root with from=self")
	}
	if len(peers) == 0 {
		return raw, nil, nil
	}
	manifest["requires_plugins"], _ = json.Marshal(edges)
	data, err := json.Marshal(manifest)
	return data, peers, err
}
