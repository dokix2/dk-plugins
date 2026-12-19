// Package targets owns the global configuration projections for each client.
// The wire contract carries only the fragment and reviewed dependencies.
package targets

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/codec"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

type client struct {
	binary string
	events []string
}

var clients = map[string]client{
	"claude":      {"claude", []string{"SessionStart", "SessionEnd", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PostToolUseFailure", "PermissionRequest", "Stop", "SubagentStart", "SubagentStop", "PreCompact", "PostCompact", "Notification"}},
	"codex":       {"codex", []string{"SessionStart", "SessionEnd", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PermissionRequest", "Stop", "SubagentStart", "SubagentStop", "PreCompact", "PostCompact", "PreModelRequest", "PostModelRequest"}},
	"antigravity": {"agy", []string{"SessionStart", "PreToolUse", "PostToolUse", "PreInvocation", "PostInvocation", "Stop"}},
}

type payload struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Target     string `json:"target"`
	Directory  string `json:"directory,omitempty"`
	Tree       string `json:"tree_sha256,omitempty"`
	Event      string `json:"event,omitempty"`
	Transport  string `json:"transport,omitempty"`
	URL        string `json:"url,omitempty"`
	Credential string `json:"credential_ref,omitempty"`
}

func (p payload) supports() error {
	c, ok := clients[p.Target]
	if !ok {
		return fault.Unsupported
	}
	switch p.Kind {
	case "skill":
		if !items.Digest(p.Tree) || p.Directory != "skills/"+p.Name {
			return fault.Item
		}
	case "hook":
		if !slices.Contains(c.events, p.Event) {
			return fault.Unsupported
		}
	case "mcp":
		if p.Transport == "http" {
			if !items.Endpoint(p.URL) {
				return fault.UnsafeURL
			}
			if p.Credential != "" && (p.Target != "codex" || !items.ID(p.Credential)) {
				return fault.Credential
			}
		} else if p.Transport != "stdio" || p.Credential != "" || p.URL != "" {
			return fault.Item
		}
	default:
		return fault.Item
	}
	return nil
}
func (p payload) key() string { return p.Kind + "." + p.Name + "." + p.Target }

func project(item items.Item, target string) (payload, error) {
	p := payload{Kind: item.Kind, Name: item.ID, Target: target}
	switch item.Kind {
	case "skill":
		p.Directory = "skills/" + item.ID
		p.Tree = item.Skill.Digest()
	case "hook":
		p.Event = item.Hook.Events[target]
	case "mcp":
		p.Transport = item.MCP.Transport
		p.URL = item.MCP.URL
		p.Credential = item.MCP.Credential
	}
	return p, p.supports()
}
func (p payload) credentialEnv() string {
	return "DK_AGENT_" + strings.ToUpper(strings.ReplaceAll(p.Credential, "-", "_"))
}
func (p payload) review() string {
	switch p.Kind {
	case "skill":
		if p.Target == "codex" {
			return "Codex user skills (compatibility path)"
		}
		if p.Target == "antigravity" {
			return "Antigravity CLI user skills"
		}
		return "Claude Code user skills"
	case "hook":
		return p.scope() + " hook " + p.Event
	case "mcp":
		if p.Transport == "stdio" {
			return p.scope() + " MCP stdio"
		}
		label := ""
		if p.Credential != "" {
			label = " via " + p.credentialEnv()
		}
		return p.scope() + " MCP " + p.URL + label
	}
	return ""
}
func (p payload) scope() string {
	if p.Target == "antigravity" {
		return "Antigravity global (CLI and app)"
	}
	return p.Target + " global"
}

func Offer(item items.Item) (wire.Offer, error) {
	var targets []string
	for _, k := range slices.Sorted(maps.Keys(clients)) {
		if p, e := project(item, k); e == nil {
			if !items.SingleLine(p.review(), 300) {
				return wire.Offer{}, fault.TooLarge
			}
			targets = append(targets, k)
		}
	}
	if len(targets) == 0 || item.Hook != nil && len(item.Hook.Events) != len(targets) {
		return wire.Offer{}, fault.Unsupported
	}
	return wire.Offer{Item: item.Kind + "/" + item.ID, Content: item.Content, Version: item.Version, Targets: targets}, nil
}

func Describe(item items.Item, choice wire.Choice) (wire.Description, error) {
	var empty wire.Description
	if choice.Item != item.Kind+"/"+item.ID || choice.Enabled == nil || !slices.IsSorted(choice.Enabled) {
		return empty, fault.Selection
	}
	p, e := project(item, choice.Target)
	if e != nil {
		return empty, e
	}
	enabled := map[string]bool{}
	for _, p := range item.Plugins {
		if p.Optional {
			enabled[p.ID] = true
		}
	}
	for _, id := range choice.Enabled {
		if !enabled[id] {
			return empty, fault.Selection
		}
		delete(enabled, id)
	}
	if cmd := item.Launch(); cmd != nil && enabled[cmd.Plugin] {
		return empty, fault.Selection
	}
	data, err := json.Marshal(p)
	if err != nil {
		return empty, err
	}
	d := wire.Definition{Schema: wire.Version, Manager: "agent", Key: p.key(), Version: item.Version, Content: item.Content, State: "enabled", Tools: item.Tools, Plugins: item.Plugins, Launch: item.Launch(), Enabled: choice.Enabled, Payload: data}
	detail := p.review()
	if !items.SingleLine(detail, 300) {
		return empty, fault.TooLarge
	}
	return wire.Description{Item: choice.Item, Target: choice.Target, Definition: d, Detail: detail}, nil
}
func parseLink(l *wire.Link) (payload, error) {
	var p payload
	d := l.Definition
	if codec.Decode(d.Payload, &p) != nil || !items.ID(p.Name) || p.key() != d.Key || l.Item != p.Kind+"/"+p.Name || l.Target != p.Target ||
		d.Schema != wire.Version || d.Manager != "agent" || d.State != "enabled" || !items.Version(d.Version) || !items.Digest(d.Content) {
		return p, fault.Invalid
	}
	if err := p.supports(); err != nil {
		return p, err
	}
	launches := p.Kind == "hook" || p.Kind == "mcp" && p.Transport == "stdio"
	if launches != (d.Launch != nil) {
		return p, fault.Invalid
	}
	if launches {
		if !strings.HasPrefix(l.Executable, "/") || !items.SingleLine(l.Executable, 2048) || !items.Digest(l.Reference) {
			return p, fault.Unsafe
		}
	} else if l.Reference != "" || l.Executable != "" {
		return p, fault.Invalid
	}
	return p, nil
}
