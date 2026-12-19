// The optional SDK keeps each plugin's public routes explicit. A route
// receives typed input, never a command line or the caller's approval flags.
package commandv1

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/dokix2/dk-plugins/sdk/strictjson"
)

type Outcome struct {
	State    string
	Data     any
	Error    *Problem
	ExitCode int
}

func OK(data any) Outcome { return Outcome{State: "ok", Data: data} }

func Fail(code, message string) Outcome {
	status := 1
	if code == "invalid_input" {
		status = 2
	}
	return Outcome{State: "failed", Error: &Problem{Code: code, Message: message}, ExitCode: status}
}

// Proposal is either a rejected preparation or one preview and its deferred
// write. Only the SDK can apply a returned proposal.
type Proposal struct {
	preview  any
	execute  func() Outcome
	rejected *Outcome
}

func Propose(preview any, execute func() Outcome) Proposal {
	return Proposal{preview: preview, execute: execute}
}

func Reject(failure Outcome) Proposal { return Proposal{rejected: &failure} }

type Route struct {
	mode   string
	handle func(Request) Outcome
}
type Routes map[string]Route

func (routes Routes) Declaration() Declaration {
	d := Declaration{Version: Version, Actions: make(map[string]string, len(routes))}
	for id, r := range routes {
		d.Actions[id] = r.mode
	}
	return d
}

func decode(data []byte, target any) bool {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

func invalid() Outcome { return Fail("invalid_input", "Invalid command input or stage.") }

func Query[T any](read func(T) Outcome) Route {
	if read == nil {
		return Route{}
	}
	return Route{mode: Read, handle: func(r Request) Outcome {
		var input T
		if r.Stage != Read || !decode(r.Input, &input) {
			return invalid()
		}
		return read(input)
	}}
}

// Change never gives the handler an approval or a callback that could be
// called twice. The single proposal is consumed after preparation returns.
func Change[T any](prepare func(T) Proposal) Route {
	if prepare == nil {
		return Route{}
	}
	return Route{mode: Review, handle: func(r Request) Outcome {
		var input T
		if (r.Stage != Plan && r.Stage != Apply) || !decode(r.Input, &input) {
			return invalid()
		}
		p := prepare(input)
		if e := p.rejected; e != nil && e.State == "failed" && e.Error != nil {
			return *e
		}
		b, err := json.Marshal(p.preview)
		if p.execute == nil || err != nil || len(b) > ReviewLimit || len(b) == 0 || b[0] != '{' {
			return Fail("invalid_review", "A change requires a bounded review object and an apply function.")
		}
		if r.Stage == Plan {
			return OK(json.RawMessage(b))
		}
		if !bytes.Equal(b, r.Review) {
			return Fail("plan_changed", "Review the changed target before applying.")
		}
		return p.execute()
	}}
}

func IsRequest(args []string) bool { return len(args) == 1 && args[0] == Argument }

// Serve processes one request from dk. Unknown fields on the envelope and
// typed input are rejected even if the host already validated the envelope.
func (routes Routes) Serve(name string, in io.Reader, out io.Writer) int {
	data, err := io.ReadAll(io.LimitReader(in, RequestLimit+1))
	var req Request
	if err != nil || len(data) > RequestLimit || !strictjson.DecodeCommand(data, &req) || req.Schema != Version ||
		req.Name != name || !ValidAction(req.Action) || len(req.Input) > InputLimit ||
		(req.Stage == Apply) != (req.Review != nil) || len(req.Review) > ReviewLimit {
		return 2
	}
	route, ok := routes[req.Action]
	if !ok || route.handle == nil {
		return 2
	}
	result := route.handle(req)
	raw, err := json.Marshal(result.Data)
	if err != nil {
		return 1
	}
	reply := Response{Schema: Version, Name: name, Action: req.Action, Stage: req.Stage, State: result.State, Data: raw, Error: result.Error}
	if json.NewEncoder(out).Encode(reply) != nil {
		return 1
	}
	return result.ExitCode
}
