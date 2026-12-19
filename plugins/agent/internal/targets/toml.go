package targets

import (
	"bytes"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

// A whole-file TOML round trip would drop comments and reformat unrelated
// tables. Only a dk-delimited table can be replaced. Parsing the document
// with and without the span proves the semantic delta is exactly one server.
func tomlMCP(data []byte, name string, desired *wire.Link, next payload) (fragment, error) {
	f := fragment{body: data}
	start := []byte("# dk-agent begin mcp " + name + "\n")
	end := []byte("# dk-agent end mcp " + name + "\n")
	entry, before, err := withoutServer(data, name)
	if err != nil {
		return f, err
	}
	count, ends := bytes.Count(data, start), bytes.Count(data, end)
	if count != ends || count > 1 {
		return f, fault.Ambiguous
	}
	var span []byte
	if desired != nil {
		stanza, e := toml.Marshal(server(next, desired))
		if e != nil {
			return f, fault.Format
		}
		span = append(span, start...)
		span = append(span, []byte("[mcp_servers."+name+"]\n")...)
		span = append(span, stanza...)
		span = append(span, end...)
		f.expected = storage.Sum(span)
	}
	switch {
	case count == 1:
		i, j := bytes.Index(data, start), bytes.Index(data, end)+len(end)
		if j <= i || i > 0 && data[i-1] != '\n' || entry == nil {
			return f, fault.Ambiguous
		}
		actual := data[i:j]
		// A user may add keys below the end marker. Check the isolated
		// section too, otherwise removing it could silently move their keys.
		owned, other, e := withoutServer(actual, name)
		if e != nil || len(other) != 0 || !reflect.DeepEqual(owned, entry) {
			return f, fault.Conflict
		}
		f.actual = storage.Sum(actual)
		f.body = bytes.Join([][]byte{data[:i], span, data[j:]}, nil)
	case entry != nil:
		// The table existed before dk, or the user removed its markers.
		f.actual = storage.Fingerprint("unmanaged", name, entry)
		return f, nil
	case desired != nil:
		join := ""
		if len(data) > 0 && data[len(data)-1] != '\n' {
			join = "\n"
		}
		f.body = bytes.Join([][]byte{data, []byte(join), span}, nil)
	default:
		return f, nil
	}
	current, after, e := withoutServer(f.body, name)
	if e != nil || !reflect.DeepEqual(before, after) || (current != nil) != (desired != nil) {
		return f, fault.Format
	}
	if desired != nil {
		want, other, e := withoutServer(span, name)
		if e != nil || len(other) != 0 || !reflect.DeepEqual(current, want) {
			return f, fault.Format
		}
	}
	return f, nil
}

func withoutServer(b []byte, name string) (any, map[string]any, error) {
	doc := map[string]any{}
	if toml.Unmarshal(b, &doc) != nil {
		return nil, nil, fault.Format
	}
	raw, exists := doc["mcp_servers"]
	if !exists {
		return nil, doc, nil
	}
	servers, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, fault.Format
	}
	for key := range servers {
		if key != name && strings.EqualFold(key, name) {
			return nil, nil, fault.Ambiguous
		}
	}
	item := servers[name]
	delete(servers, name)
	if len(servers) == 0 {
		delete(doc, "mcp_servers")
	}
	return item, doc, nil
}
