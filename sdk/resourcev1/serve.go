package resourcev1

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"

	"github.com/dokix2/dk-plugins/sdk/strictjson"
)

// Manager is a single optional capability. The host controls the sequence and
// calls each operation in a separate process. Only Activate and Detach write.
type Manager interface {
	Describe(root string, choices []Choice) (Catalog, error)
	Inspect(Request) (Observation, error)
	Prepare(Request) (string, error)
	Activate(Request) error
	Detach(Request) error
}

// Catalog contains either all offers (including an explicit empty slice) or
// descriptions for exactly the requested choices.
type Catalog struct {
	Offers       []Offer
	Descriptions []Description
}

// Code is the only error safe to expose to the host. Raw diagnostics stay local.
type Code string

func (c Code) Error() string { return string(c) }

const (
	Invalid  Code = "invalid_request"
	TooLarge Code = "size_limit"
)

var (
	reason = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func Reason(err error) string {
	if err == nil {
		return ""
	}
	var c Code
	if errors.As(err, &c) && reason.MatchString(string(c)) {
		return string(c)
	}
	return "local_io"
}

type Server struct {
	Name    string
	Manager Manager
}

func (s Server) owns(l *Link) bool {
	return l == nil || l.Definition.Schema == Version && l.Definition.Manager == s.Name &&
		l.Definition.Key != "" && l.Item != "" && l.Target != ""
}

func (s Server) accepts(r Request) bool {
	if r.Schema != Version || s.Name == "" || r.Manager != s.Name || s.Manager == nil {
		return false
	}
	if r.Op == "describe" {
		return r.Root != "" && r.Change == "" && r.Prepared == "" && r.Previous == nil && r.Desired == nil && len(r.Choices) <= MaxItems
	}
	if !s.owns(r.Previous) || !s.owns(r.Desired) {
		return false
	}
	if a, b := r.Previous, r.Desired; a != nil && b != nil &&
		(a.Definition.Key != b.Definition.Key || a.Item != b.Item || a.Target != b.Target) {
		return false
	}
	if len(r.Choices) != 0 || r.Key() == "" || r.Previous != nil && !digest.MatchString(r.Previous.Stamp) ||
		r.Root != "" && r.Desired == nil {
		return false
	}
	if r.Op == "inspect" {
		return r.Prepared == "" && (r.Change == "" || digest.MatchString(r.Change)) &&
			(r.Desired == nil || r.Root != "" || digest.MatchString(r.Desired.Stamp))
	}
	if !digest.MatchString(r.Change) || r.Desired != nil && (r.Root == "" || !digest.MatchString(r.Desired.Stamp)) {
		return false
	}
	switch r.Op {
	case "prepare":
		return r.Prepared == ""
	case "activate":
		return r.Desired != nil && digest.MatchString(r.Prepared)
	case "detach":
		return r.Desired == nil && r.Previous != nil && digest.MatchString(r.Prepared)
	default:
		return false
	}
}

func (s Server) Handle(r Request) Result {
	out := r.Reply()
	if !s.accepts(r) {
		out.Error = string(Invalid)
		return out
	}
	var err error
	switch r.Op {
	case "describe":
		var c Catalog
		c, err = s.Manager.Describe(r.Root, r.Choices)
		out.Offers, out.Descriptions = c.Offers, c.Descriptions
	case "inspect":
		var o Observation
		o, err = s.Manager.Inspect(r)
		out.Observation = &o
	case "prepare":
		out.Prepared, err = s.Manager.Prepare(r)
	case "activate":
		err = s.Manager.Activate(r)
	case "detach":
		err = s.Manager.Detach(r)
	}
	if err != nil {
		out = r.Reply()
		out.Error = Reason(err)
	}
	return out
}

// ServeOne processes one bounded request. Neither a malformed request nor a
// manager failure can leak the original error, file contents or a partial reply.
func (s Server) ServeOne(op string, in io.Reader, out io.Writer) error {
	data, err := io.ReadAll(io.LimitReader(in, Limit+1))
	if err != nil || len(data) > Limit {
		return TooLarge
	}
	var r Request
	if !strictjson.Decode(data, &r) || r.Op != op {
		return Invalid
	}
	b, err := json.Marshal(s.Handle(r))
	if err != nil {
		return Invalid
	}
	if len(b) >= Limit {
		result := r.Reply()
		result.Error = string(TooLarge)
		b, err = json.Marshal(result)
		if err != nil || len(b) >= Limit {
			return TooLarge
		}
	}
	_, err = out.Write(append(b, '\n'))
	return err
}
