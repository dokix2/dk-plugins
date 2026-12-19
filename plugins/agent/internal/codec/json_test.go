package codec

import (
	"bytes"
	"testing"
)

func TestPreserveForeignJSON(t *testing.T) {
	b := []byte(" {\n\t\"visible\" : 123456789012345678901, \"prefs\": {\"a\":null,\"b\": [ true, \"x\", {\"c\":99} ] }, \"tail\":\"\\u2700\"\n}\n")
	root, err := Parse(b, false)
	if err != nil {
		t.Fatal(err)
	}
	arr := root.Field("prefs").Field("b")
	if arr == nil || len(arr.Members) != 3 {
		t.Fatal("bad offsets")
	}
	for i, m := range arr.Members {
		changed, e := arr.Remove(b, m.Value)
		if e != nil {
			t.Fatal(e)
		}
		got, e := Parse(changed, false)
		if e != nil || len(got.Field("prefs").Field("b").Members) != 2 || !bytes.Contains(changed, []byte(`"visible" : 123456789012345678901`)) || !bytes.Contains(changed, []byte(`"tail":"\u2700"`)) {
			t.Fatal(i, string(changed), e)
		}
	}
	data := root.Append(b, "a", []byte(`{"key":3}`))
	r, e := Parse(data, false)
	if e != nil {
		t.Fatal(e)
	}
	data, e = r.Remove(data, r.Field("a"))
	if e != nil || !bytes.Equal(data, b) {
		t.Fatal(string(data), e)
	}
	data = arr.Members[0].Value.Replace(b, []byte("false"))
	if !bytes.Equal(bytes.Replace(data, []byte("false"), []byte("true"), 1), b) {
		t.Fatal(string(data))
	}
}

func TestRejectAmbiguous(t *testing.T) {
	var out struct {
		ID string `json:"id"`
	}
	for _, v := range []string{`{"id":"1","id":"2"}`, `{"id":"1","\u0069d":"2"}`, `{"ID":"a"}`, `{"id":null}`, `{"id":"ok"}{}`, `{"unknown":1}`, `{}x`, `[1,]`} {
		if Decode([]byte(v), &out) == nil {
			t.Errorf("accepted %s", v)
		}
	}
}

func FuzzIndexValidSpans(f *testing.F) {
	for _, s := range []string{`{}`, `{"a":[1,"two",false,{},null]}`, `"x"`, `[]`, `{"y":"\"\\\""}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			return
		}
		doc, e := Parse(b, false)
		if e != nil {
			return
		}
		for _, m := range doc.Members {
			v := m.Value.Bytes(b)
			if _, e := Parse(v, false); e != nil {
				t.Fatal(e)
			}
			data, e := doc.Remove(b, m.Value)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = Parse(data, false); e != nil {
				t.Fatal(e)
			}
			break
		}
	})
}
