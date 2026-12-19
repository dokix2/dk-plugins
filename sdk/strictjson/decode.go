// Package strictjson rejects ambiguous data before unmarshalling into Go
// structs. A command review can contain application-defined response data.
package strictjson

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// Decode accepts one object with lower-case fields and no nulls or duplicates.
func Decode(data []byte, dest any) bool { return decode(data, dest, false) }

// DecodeCommand allows null and case-sensitive keys inside the review only.
func DecodeCommand(data []byte, dest any) bool { return decode(data, dest, true) }

func decode(data []byte, dest any, opaqueReview bool) bool {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || !utf8.Valid(data) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !visit(d, 0, true, opaqueReview) {
		return false
	}
	if _, e := d.Token(); e != io.EOF {
		return false
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(dest) == nil
}

func visit(d *json.Decoder, depth int, strict, opaqueReview bool) bool {
	if depth > 80 {
		return false
	}
	t, err := d.Token()
	if err != nil || strict && t == nil {
		return false
	}
	switch t {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for d.More() {
			v, e := d.Token()
			key, ok := v.(string)
			if e != nil || !ok || seen[key] || strict && strings.ToLower(key) != key {
				return false
			}
			seen[key] = true
			if !visit(d, depth+1, strict && !(opaqueReview && key == "review"), false) {
				return false
			}
		}
	case json.Delim('['):
		for d.More() {
			if !visit(d, depth+1, strict, false) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}
