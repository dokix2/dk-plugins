// Package items reads the content market. It never invokes a provider,
// changes installed files or queries dk. Host policy decides dependencies.
package items

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/codec"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

var families = map[string]string{"skill": "skills", "hook": "hooks", "mcp": "mcps"}

type Hook struct {
	Events map[string]string `json:"events"`
	Launch wire.Launch       `json:"launch"`
}
type MCP struct {
	Transport  string       `json:"transport"`
	URL        string       `json:"url,omitempty"`
	Credential string       `json:"credential_ref,omitempty"`
	Launch     *wire.Launch `json:"launch,omitempty"`
}
type Manifest struct {
	Schema  int           `json:"schema"`
	ID      string        `json:"id"`
	Version string        `json:"version"`
	Plugins []wire.Plugin `json:"requires_plugins"`
	Tools   []wire.Tool   `json:"requires,omitempty"`
	Hook    *Hook         `json:"hook,omitempty"`
	MCP     *MCP          `json:"mcp,omitempty"`
}
type Item struct {
	Manifest
	Kind, Content string
	Skill         storage.Tree
}
type Catalog struct{ Root string }
type header struct {
	Schema int    `json:"schema"`
	Name   string `json:"name"`
}

func (c Catalog) Check() error {
	if !filepath.IsAbs(c.Root) || filepath.Clean(c.Root) != c.Root || c.Root == "/" {
		return fault.Unsafe
	}
	r, e := os.OpenRoot(c.Root)
	if e != nil {
		return fault.Market
	}
	defer r.Close()
	if _, e = r.Lstat("marketplace.json"); e == nil {
		return fault.Mixed
	} else if !os.IsNotExist(e) {
		return fault.Market
	}
	v, e := (storage.Store{Home: c.Root}).Read("agent-market.json", false)
	var m header
	if e != nil || !v.Exists || len(v.Data) > 8192 || codec.Decode(v.Data, &m) != nil || m.Schema != 1 || !SingleLine(m.Name, 100) || strings.TrimSpace(m.Name) == "" {
		return fault.Market
	}
	return nil
}
func (c Catalog) Names() ([]string, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	root, e := os.OpenRoot(c.Root)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	var out []string
	for _, kind := range slices.Sorted(maps.Keys(families)) {
		folder := families[kind]
		info, e := root.Lstat(folder)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !info.IsDir() {
			return nil, fault.Market
		}
		f, e := root.Open(folder)
		if e != nil {
			return nil, e
		}
		list, e := f.ReadDir(-1)
		f.Close()
		if e != nil {
			return nil, e
		}
		for _, d := range list {
			if !d.IsDir() || !ID(d.Name()) {
				return nil, fault.Item
			}
			out = append(out, kind+"/"+d.Name())
			if len(out) > wire.MaxItems {
				return nil, fault.TooLarge
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func Split(key string) (kind, name, dir string, err error) {
	kind, name, found := strings.Cut(key, "/")
	if !found || families[kind] == "" || !ID(name) {
		return "", "", "", fault.Item
	}
	return kind, name, path.Join(families[kind], name), nil
}
func (c Catalog) Read(key string) (Item, error) {
	kind, name, dir, e := Split(key)
	if e != nil {
		return Item{}, e
	}
	if err := c.Check(); err != nil {
		return Item{}, err
	}
	v, e := (storage.Store{Home: c.Root}).Read(dir, true)
	if e != nil {
		return Item{}, e
	}
	if !v.Exists {
		return Item{}, fault.Missing
	}
	return decodeItem(kind, name, v.Files)
}

func decodeItem(kind, name string, files storage.Tree) (Item, error) {
	var item Item
	manifest := kind + ".json"
	data := files[manifest]
	if len(data) > 64<<10 || codec.Decode(data, &item.Manifest) != nil || item.Schema != 1 || item.ID != name || !Version(item.Version) || item.Plugins == nil || len(item.Plugins) > 32 || len(item.Tools) > 32 {
		return Item{}, fault.Item
	}
	if (kind == "hook") != (item.Hook != nil) || (kind == "mcp") != (item.MCP != nil) {
		return Item{}, fault.Item
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	if !exactFields(raw["requires_plugins"], "min", "before", "exact") || !exactFields(raw["requires"], "version") {
		return Item{}, fault.Item
	}
	if kind != "skill" && len(files) != 1 {
		return Item{}, fault.Item
	}
	item.Kind = kind
	item.Content = files.Digest()
	switch kind {
	case "skill":
		item.Skill = maps.Clone(files)
		delete(item.Skill, manifest)
		if !validSkill(name, item.Skill) {
			return Item{}, fault.Item
		}
	case "hook":
		if len(item.Hook.Events) == 0 || len(item.Hook.Events) > 16 {
			return Item{}, fault.Item
		}
		for host, e := range item.Hook.Events {
			if !ID(host) || !event.MatchString(e) {
				return Item{}, fault.Item
			}
		}
	case "mcp":
		m := item.MCP
		var cfg map[string]json.RawMessage
		_ = json.Unmarshal(raw["mcp"], &cfg)
		switch m.Transport {
		case "http":
			if cfg["launch"] != nil || cfg["credential_ref"] != nil && !ID(m.Credential) || !Endpoint(m.URL) {
				return Item{}, fault.UnsafeURL
			}
		case "stdio":
			if m.Launch == nil || cfg["url"] != nil || cfg["credential_ref"] != nil {
				return Item{}, fault.Item
			}
		default:
			return Item{}, fault.Item
		}
	default:
		return Item{}, fault.Item
	}
	if !item.validLaunch(raw[kind]) {
		return Item{}, fault.Item
	}
	return item, nil
}

func (i Item) Launch() *wire.Launch {
	if i.Hook != nil {
		return &i.Hook.Launch
	}
	if i.MCP != nil {
		return i.MCP.Launch
	}
	return nil
}
