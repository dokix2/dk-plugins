package targets

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/codec"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

func encoded(v any) []byte { b, _ := json.Marshal(v); return b }
func jsonStamp(name string, data []byte) string {
	var buf bytes.Buffer
	if json.Compact(&buf, data) != nil {
		return ""
	}
	return storage.Fingerprint(name, buf.String())
}

// Hook commands take a shell string. Quote only the verified host path;
// the opaque reference is hex. No market-controlled arguments are in it.
func handler(link *wire.Link) map[string]any {
	quoted := "'" + strings.ReplaceAll(link.Executable, "'", "'\"'\"'") + "'"
	cmd := quoted + " plugin invoke " + link.Reference
	return map[string]any{"hooks": []any{map[string]any{"type": "command", "command": cmd}}}
}
func jsonConfig(data []byte, p payload, req wire.Request, next payload) (fragment, error) {
	if len(data) == 0 {
		data = []byte("{}\n")
	}
	root, err := codec.Parse(data, false)
	if err != nil || root.Kind != '{' {
		return fragment{}, fault.Format
	}
	var f fragment
	switch {
	case p.Kind == "mcp":
		var value []byte
		if req.Desired != nil {
			value = encoded(server(next, req.Desired))
		}
		f, err = objectEntry(data, root, "mcpServers", p.Name, value)
	case p.Target == "antigravity":
		var value []byte
		if req.Desired != nil {
			value = encoded(map[string]any{next.Event: []any{handler(req.Desired)}})
		}
		f, err = objectEntry(data, root, "", "dk-agent-"+p.Name, value)
	default:
		f, err = hookEntry(data, root, req, next)
	}
	if err != nil {
		return fragment{}, err
	}
	if _, e := codec.Parse(f.body, false); e != nil {
		return fragment{}, fault.Format
	}
	return f, nil
}

// For named entries use the exact server or handler name. Other fields and
// even neighboring spelling, whitespace and ordering remain byte-identical.
func objectEntry(b []byte, root *codec.Node, parent, key string, value []byte) (fragment, error) {
	f := fragment{body: b}
	group := root
	if parent != "" {
		group = root.Field(parent)
	}
	if value != nil {
		f.expected = jsonStamp(key, value)
	}
	if group == nil {
		if value != nil {
			f.body = root.Append(b, parent, encoded(map[string]json.RawMessage{key: value}))
		}
		return f, nil
	}
	if group.Kind != '{' {
		return f, fault.Format
	}
	entry := group.Field(key)
	for _, m := range group.Members {
		if key != m.Key && strings.EqualFold(key, m.Key) {
			return f, fault.Ambiguous
		}
	}
	if entry == nil {
		if value != nil {
			f.body = group.Append(b, key, value)
		}
		return f, nil
	}
	f.actual = jsonStamp(key, entry.Bytes(b))
	if value == nil {
		var err error
		f.body, err = group.Remove(b, entry)
		return f, err
	}
	if f.actual != f.expected {
		f.body = entry.Replace(b, value)
	}
	return f, nil
}

type position struct {
	event        string
	array, entry *codec.Node
}

// A duplicate occurrence is ambiguous, including one moved to another event.
// Array position is never an ownership token.
func findHook(b []byte, hooks *codec.Node, req wire.Request) (position, error) {
	var found position
	if hooks == nil {
		return found, nil
	}
	if hooks.Kind != '{' {
		return found, fault.Format
	}
	refs := map[string]bool{}
	for _, l := range []*wire.Link{req.Previous, req.Desired} {
		if l != nil {
			refs[l.Reference] = true
		}
	}
	for _, event := range hooks.Members {
		if event.Value.Kind != '[' {
			return found, fault.Format
		}
		for _, entry := range event.Value.Members {
			handlers := entry.Value.Field("hooks")
			if handlers == nil || handlers.Kind != '[' {
				return found, fault.Format
			}
			for _, h := range handlers.Members {
				cmd := h.Value.Field("command")
				if cmd == nil {
					continue
				}
				var value string
				if json.Unmarshal(cmd.Bytes(b), &value) != nil {
					return found, fault.Format
				}
				for ref := range refs {
					if !strings.Contains(value, ref) {
						continue
					}
					if found.entry != nil {
						return found, fault.Ambiguous
					}
					found = position{event.Key, event.Value, entry.Value}
				}
			}
		}
	}
	return found, nil
}
func hookEntry(b []byte, root *codec.Node, req wire.Request, next payload) (fragment, error) {
	f := fragment{body: b}
	hooks := root.Field("hooks")
	found, e := findHook(b, hooks, req)
	if e != nil {
		return f, e
	}
	var value []byte
	if req.Desired != nil {
		value = encoded(handler(req.Desired))
		f.expected = jsonStamp(next.Event, value)
	}
	if found.entry != nil {
		f.actual = jsonStamp(found.event, found.entry.Bytes(b))
		if found.event == next.Event && value != nil {
			if f.actual != f.expected {
				f.body = found.entry.Replace(b, value)
			}
			return f, nil
		}
		b, e = found.array.Remove(b, found.entry)
		if e != nil {
			return f, e
		}
		f.body = b
		root, e = codec.Parse(b, false)
		if e != nil {
			return f, e
		}
		hooks = root.Field("hooks")
	}
	if value == nil {
		return f, nil
	}
	if hooks == nil {
		f.body = root.Append(b, "hooks", encoded(map[string][]json.RawMessage{next.Event: {value}}))
	} else if a := hooks.Field(next.Event); a == nil {
		f.body = hooks.Append(b, next.Event, encoded([]json.RawMessage{value}))
	} else {
		if a.Kind != '[' {
			return f, fault.Format
		}
		f.body = a.Append(b, "", value)
	}
	return f, nil
}
