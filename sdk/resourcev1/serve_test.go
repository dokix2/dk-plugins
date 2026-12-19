package resourcev1

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type recorder struct {
	calls  []string
	err    error
	offers []Offer
}

func (m *recorder) record(op string) error {
	m.calls = append(m.calls, op)
	return m.err
}
func (m *recorder) Describe(string, []Choice) (Catalog, error) {
	return Catalog{Offers: m.offers}, m.record("describe")
}
func (m *recorder) Inspect(Request) (Observation, error) {
	return Observation{Location: strings.Repeat("1", 64)}, m.record("inspect")
}
func (m *recorder) Prepare(Request) (string, error) {
	return strings.Repeat("2", 64), m.record("prepare")
}
func (m *recorder) Activate(Request) error { return m.record("activate") }
func (m *recorder) Detach(Request) error   { return m.record("detach") }

func TestManagementRejectsConfusedRequestsBeforeCallingPlugin(t *testing.T) {
	m := new(recorder)
	s := Server{Name: "notes", Manager: m}
	d := strings.Repeat("a", 64)
	ref := Link{Description: Description{Item: "page/demo", Target: "light", Definition: Definition{Schema: 1, Manager: "notes", Key: "page.demo.light"}}, Stamp: d}
	write := Request{Schema: 1, Manager: "notes", Op: "activate", Root: "/local", Desired: &ref, Change: d, Prepared: d}
	bad := func(change func(*Request)) {
		t.Helper()
		q := write
		l := ref
		q.Desired = &l
		change(&q)
		if r := s.Handle(q); r.Error != "invalid_request" || len(m.calls) > 0 {
			t.Fatal(q, r, m.calls)
		}
	}
	bad(func(r *Request) { r.Schema = 0 })
	bad(func(r *Request) { r.Manager = "other" })
	bad(func(r *Request) { r.Desired.Definition.Manager = "other" })
	bad(func(r *Request) { r.Previous = &ref; r.Desired.Target = "dark" })
	bad(func(r *Request) { r.Desired.Stamp = "" })
	bad(func(r *Request) { r.Desired = nil })
	bad(func(r *Request) { r.Prepared = "" })
	bad(func(r *Request) { r.Change = "" })
	bad(func(r *Request) { r.Root = "" })
	bad(func(r *Request) { r.Op = "detach" })
	bad(func(r *Request) { r.Op = "describe" })
	bad(func(r *Request) { r.Op = "prepare" })
	bad(func(r *Request) { r.Op = "unknown" })
	bad(func(r *Request) { r.Op = "inspect" })
	for _, op := range []string{"inspect", "prepare", "activate", "detach"} {
		r := write
		r.Op = op
		if op == "inspect" || op == "prepare" {
			r.Prepared = ""
		}
		if op == "detach" {
			r.Desired = nil
			r.Previous = &ref
			r.Root = ""
		}
		out := s.Handle(r)
		if out.Error != "" || out.Op != op || out.Key != ref.Definition.Key || out.Change != d ||
			(out.Observation != nil) != (op == "inspect") || (out.Prepared != "") != (op == "prepare") {
			t.Fatal(out)
		}
	}
	if !reflect.DeepEqual(m.calls, []string{"inspect", "prepare", "activate", "detach"}) {
		t.Fatal(m.calls)
	}
}

func TestServeOneRejectsAmbiguityAndRedactsErrors(t *testing.T) {
	m := &recorder{err: errors.New("private content"), offers: []Offer{{Item: "private"}}}
	s := Server{Name: "notes", Manager: m}
	var out bytes.Buffer
	message := `{"schema":1,"manager":"notes","op":"describe","root":"/local"}`
	for _, v := range []string{
		message + message, strings.Repeat("x", Limit+1), strings.Replace(message, "schema", `unknown":0,"schema`, 1),
		strings.Replace(message, "schema", `schema":1,"schema`, 1), strings.Replace(message, "schema", "Schema", 1),
		strings.Replace(message, `"/local"`, "null", 1),
	} {
		if err := s.ServeOne("describe", strings.NewReader(v), &out); err == nil || out.Len() != 0 {
			t.Fatal("accepted malformed request")
		}
	}
	if e := s.ServeOne("prepare", strings.NewReader(message), &out); e != Invalid || len(m.calls) != 0 {
		t.Fatal(e, m.calls)
	}
	check := func(want string) {
		t.Helper()
		out.Reset()
		if e := s.ServeOne("describe", strings.NewReader(message), &out); e != nil {
			t.Fatal(e)
		}
		var result Result
		if e := json.Unmarshal(out.Bytes(), &result); e != nil || result.Error != want || result.Offers != nil || strings.Contains(out.String(), "private") {
			t.Fatal(out.Len(), e, result.Error)
		}
	}
	check("local_io")
	m.err = Code("not public")
	check("local_io")
	m.err = Code("invalid_item")
	check("invalid_item")
	m.err = nil
	m.offers[0].Item = strings.Repeat("x", Limit)
	check("size_limit")
}
