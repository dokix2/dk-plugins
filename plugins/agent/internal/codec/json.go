// Package codec indexes JSON byte ranges. Configuration files can have
// unknown keys and arbitrary formatting. Edits never serialize their siblings.
package codec

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
)

type Node struct {
	Start, End int
	Kind       byte
	Members    []Member
}
type Member struct {
	Key   string
	Start int
	Value *Node
}

func (n *Node) Field(name string) *Node {
	if n != nil && n.Kind == '{' {
		for _, m := range n.Members {
			if m.Key == name {
				return m.Value
			}
		}
	}
	return nil
}
func (n *Node) Bytes(b []byte) []byte { return b[n.Start:n.End] }

func Parse(b []byte, strict bool) (*Node, error) {
	if !utf8.Valid(b) || !json.Valid(b) {
		return nil, fault.Format
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	left := 200000
	n, err := parse(b, d, strict, 0, &left)
	if err != nil {
		return nil, err
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, fault.Format
	}
	return n, nil
}
func afterSeparator(b []byte, i int) int {
	for i < len(b) && strings.IndexByte(" \r\n\t,:", b[i]) >= 0 {
		i++
	}
	return i
}
func parse(b []byte, d *json.Decoder, strict bool, depth int, remaining *int) (*Node, error) {
	*remaining--
	if depth > 80 || *remaining < 0 {
		return nil, fault.TooLarge
	}
	start := afterSeparator(b, int(d.InputOffset()))
	tok, err := d.Token()
	if err != nil || start >= len(b) || strict && tok == nil {
		return nil, fault.Format
	}
	n := &Node{Start: start, Kind: b[start]}
	if tok == json.Delim('{') || tok == json.Delim('[') {
		seen := map[string]bool{}
		for d.More() {
			m := Member{Start: afterSeparator(b, int(d.InputOffset()))}
			if n.Kind == '{' {
				key, e := d.Token()
				name, ok := key.(string)
				if e != nil || !ok || strict && strings.ToLower(name) != name {
					return nil, fault.Format
				}
				if seen[name] {
					return nil, fault.Ambiguous
				}
				seen[name] = true
				m.Key = name
			}
			m.Value, err = parse(b, d, strict, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			n.Members = append(n.Members, m)
		}
		if _, err = d.Token(); err != nil {
			return nil, fault.Format
		}
	}
	n.End = int(d.InputOffset())
	return n, nil
}

func Decode(b []byte, v any) error {
	if _, err := Parse(b, true); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return fault.Format
	}
	return nil
}

// Splice preserves all bytes before and after a verified span.
func Splice(b []byte, start, end int, data []byte) []byte {
	out := make([]byte, 0, len(b)+len(data)-(end-start))
	out = append(out, b[:start]...)
	out = append(out, data...)
	return append(out, b[end:]...)
}
func (n *Node) Replace(b, data []byte) []byte { return Splice(b, n.Start, n.End, data) }
func (n *Node) Append(b []byte, key string, data []byte) []byte {
	at := n.Start + 1
	var add []byte
	if k := len(n.Members); k > 0 {
		at = n.Members[k-1].Value.End
		add = append(add, ',')
	}
	if n.Kind == '{' {
		label, _ := json.Marshal(key)
		add = append(add, label...)
		add = append(add, ':')
	}
	add = append(add, data...)
	return Splice(b, at, at, add)
}
func (n *Node) Remove(b []byte, v *Node) ([]byte, error) {
	for i, m := range n.Members {
		if m.Value != v {
			continue
		}
		start, end := m.Start, v.End
		if i > 0 {
			start = n.Members[i-1].Value.End
		} else if len(n.Members) > 1 {
			end = n.Members[1].Start
		}
		return Splice(b, start, end, nil), nil
	}
	return nil, fault.Stale
}
