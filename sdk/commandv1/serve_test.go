package commandv1

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestStagesStaySeparate(t *testing.T) {
	var reads, writes int
	type input struct {
		Text string `json:"text"`
	}
	routes := Routes{
		"look": Query(func(in input) Outcome { reads++; return OK(in) }),
		"write": Change(func(in input) Proposal {
			return Propose(map[string]any{"title": in.Text}, func() Outcome { writes++; return OK(in) })
		}),
	}
	if d := routes.Declaration(); !d.Valid() || d.Actions["look"] != Read || d.Actions["write"] != Review {
		t.Fatal(d)
	}
	run := func(action, stage string, in, review json.RawMessage, exit int) Response {
		t.Helper()
		data, err := json.Marshal(Request{Schema: 1, Name: "note", Action: action, Stage: stage, Input: in, Review: review})
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if got := routes.Serve("note", bytes.NewReader(data), &b); got != exit {
			t.Fatal(action, stage, got, b.String())
		}
		var r Response
		if b.Len() > 0 && json.Unmarshal(b.Bytes(), &r) != nil {
			t.Fatal(b.String())
		}
		return r
	}
	body := json.RawMessage(`{"text":"<Hi>"}`)
	for _, bad := range []string{`{}{}`, `[]`, strings.Repeat(" ", RequestLimit+1)} {
		var out bytes.Buffer
		if routes.Serve("note", strings.NewReader(bad), &out) == 0 || out.Len() > 0 {
			t.Fatal("accepted invalid request")
		}
	}
	run("absent", Read, body, nil, 2)
	run("look", Plan, body, nil, 2)
	run("look", Apply, body, body, 2)
	run("write", Read, body, nil, 2)
	run("write", Apply, body, nil, 2)
	run("write", Plan, body, body, 2)
	run("write", Plan, json.RawMessage(`{"extra":"bad"}`), nil, 2)
	if reads != 0 || writes != 0 {
		t.Fatal(reads, writes)
	}
	run("look", Read, body, nil, 0)
	plan := run("write", Plan, body, nil, 0)
	changed := run("write", Apply, body, body, 1)
	if changed.Error == nil || changed.Error.Code != "plan_changed" || reads != 1 || writes != 0 {
		t.Fatal(changed, reads, writes)
	}
	run("write", Apply, body, plan.Data, 0)
	if writes != 1 {
		t.Fatal(writes)
	}
}

func TestChangeRequiresOneReviewAndPreservesTheWriteResult(t *testing.T) {
	r := Request{Stage: Apply, Input: json.RawMessage("{}"), Review: json.RawMessage(`{"id":1}`)}
	writes := 0
	write := func() Outcome {
		writes++
		return Outcome{State: "unknown", ExitCode: 1, Error: &Problem{Code: "unconfirmed", Message: "Review before retrying."}}
	}
	for _, bad := range []Proposal{{}, Reject(OK(struct{}{})), Propose(struct{}{}, nil), Propose(nil, write), Propose(map[string]string{"body": strings.Repeat("x", ReviewLimit)}, write)} {
		route := Change(func(struct{}) Proposal { return bad })
		if o := route.handle(r); o.Error == nil || o.Error.Code != "invalid_review" || writes != 0 {
			t.Fatal(o, writes)
		}
	}
	rejected := Change(func(struct{}) Proposal { return Reject(Fail("invalid_input", "Bad input.")) })
	if o := rejected.handle(r); o.Error == nil || o.Error.Code != "invalid_input" {
		t.Fatal(o)
	}
	route := Change(func(struct{}) Proposal { return Propose(map[string]int{"id": 1}, write) })
	if o := route.handle(r); o.State != "unknown" || writes != 1 {
		t.Fatal(o, writes)
	}
	r.Review = json.RawMessage(`{"id":2}`)
	if o := route.handle(r); o.Error == nil || o.Error.Code != "plan_changed" || writes != 1 {
		t.Fatal(o, writes)
	}
	r.Stage, r.Review = Plan, nil
	if o := route.handle(r); o.State != "ok" || string(o.Data.(json.RawMessage)) != `{"id":1}` || writes != 1 {
		t.Fatal(o, writes)
	}
}
