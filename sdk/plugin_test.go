//go:build !dk_declaration

package sdk

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
	resource "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

type mockManager struct{ calls []string }

func (m *mockManager) Describe(string, []resource.Choice) (resource.Catalog, error) {
	m.calls = append(m.calls, "describe")
	return resource.Catalog{Offers: []resource.Offer{}}, nil
}
func (m *mockManager) Inspect(resource.Request) (resource.Observation, error) {
	m.calls = append(m.calls, "inspect")
	return resource.Observation{}, nil
}
func (m *mockManager) Prepare(resource.Request) (string, error) {
	m.calls = append(m.calls, "prepare")
	return strings.Repeat("a", 64), nil
}
func (m *mockManager) Activate(resource.Request) error {
	m.calls = append(m.calls, "activate")
	return nil
}
func (m *mockManager) Detach(resource.Request) error {
	m.calls = append(m.calls, "detach")
	return nil
}

func TestRegistrationAndDispatch(t *testing.T) {
	m := new(mockManager)
	commands, native := 0, 0
	p := Plugin{Name: "notes", Commands: cmd.Routes{
		"show": cmd.Query(func(struct{}) cmd.Outcome { commands++; return cmd.OK(struct{}{}) }),
	}, Terminal: func([]string, io.Reader, io.Writer, io.Writer) int { native++; return 0 }}
	run := func(origin string, args []string, input string, success bool) string {
		t.Helper()
		t.Setenv("DK_CALL_PATH", origin)
		var out bytes.Buffer
		exit := Run(p, args, strings.NewReader(input), &out, io.Discard)
		if (exit == 0) != success || !success && out.Len() > 0 {
			t.Fatal(origin, args, exit, out.String())
		}
		return out.String()
	}
	d, err := p.Declaration()
	if err != nil || d.Capabilities.Management != nil || d.Capabilities.Commands.Actions["show"] != "read" {
		t.Fatal(d, err)
	}
	describe := []string{"resource", "v1", "describe"}
	request := `{"schema":1,"manager":"notes","op":"describe","root":"/local"}`
	show := []string{cmd.Argument}
	input := `{"schema":1,"name":"notes","action":"show","stage":"read","input":{}}`
	run("@manager", describe, request, false)
	run("notes", []string{"status"}, "", true)
	run("notes", show, input, true)

	p.Manager = m
	d, err = p.Declaration()
	if err != nil || d.Capabilities.Management.Version != 1 {
		t.Fatal(d, err)
	}
	raw, _ := json.Marshal(d)
	if decl, e := ParseDeclaration(raw); e != nil || !reflect.DeepEqual(d, decl) {
		t.Fatal(d, decl, e)
	}
	run("notes", []string{"status"}, "", false)
	run("notes", describe, request, false)
	run("@manager", show, input, false)
	run("@manager", []string{"show"}, "", false)
	run("@manager", []string{"resource", "v2", "describe"}, request, false)
	run("@manager", describe, strings.Replace(request, "describe", "prepare", 1), false)
	for _, origin := range []string{"", "other", "caller,notes", "notes,notes"} {
		run(origin, show, input, false)
	}
	run("notes", []string{cmd.Argument, "extra"}, input, false)
	run("notes", show, strings.Replace(input, `"schema"`, `"schema":1,"schema"`, 1), false)
	run("notes", show, input, true)
	run("notes", []string{"show"}, "", true)
	if out := run("@manager", describe, request, true); !strings.Contains(out, `"offers":[]`) {
		t.Fatal(out)
	}
	if !reflect.DeepEqual(m.calls, []string{"describe"}) || commands != 2 || native != 2 {
		t.Fatal(m.calls, commands, native)
	}
}

func TestRejectBrokenRegistrations(t *testing.T) {
	query := cmd.Query(func(struct{}) cmd.Outcome { return cmd.OK(struct{}{}) })
	for _, p := range []Plugin{
		{Name: "notes"},
		{Name: "Notes", Commands: cmd.Routes{"show": query}},
		{Name: "connect", Commands: cmd.Routes{"show": query}},
		{Name: "notes", Commands: cmd.Routes{"show": cmd.Query[struct{}](nil)}},
		{Name: "notes", Commands: cmd.Routes{"show": cmd.Change[struct{}](nil)}},
		{Name: "notes", Commands: cmd.Routes{"show": query}, Manager: (*mockManager)(nil)},
		{Name: "notes", Commands: cmd.Routes{"install": query}, Manager: new(mockManager)},
	} {
		if _, err := p.Declaration(); err != ErrRegistration {
			t.Fatal(p, err)
		}
	}
	for _, raw := range []string{
		`{"id":"notes","capabilities":{"commands":{"version":1,"actions":{"list":"read"}},"management":{"version":1}}}`,
		`{"id":"notes","capabilities":{"commands":{"version":1,"actions":{"get":"read"}},"management":null}}`,
		`{"id":"notes","id":"notes","capabilities":{"commands":{"version":1,"actions":{"get":"read"}}}}`,
		`{"id":"notes","capabilities":{"management":{"version":1}}}`,
	} {
		if _, err := ParseDeclaration([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestIncompleteRegistrationsDoNotCompile(t *testing.T) {
	check := func(src, expected string) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "bad.go")
		if err := os.WriteFile(file, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", file)
		if b, err := command.CombinedOutput(); err == nil || !bytes.Contains(b, []byte(expected)) {
			t.Fatal(string(b), err)
		}
	}
	check(`package bad
import sdk "github.com/dokix2/dk-plugins/sdk"
type partial struct{}
func (partial) Detach() {}
var _ = sdk.Plugin{Manager: partial{}}
`, "does not implement")
	check(`package bad
import cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
var _ = cmd.Change(func(struct{}) cmd.Proposal { return cmd.OK(struct{}{}) })
`, "Proposal")
}

func TestScheduledJobsDescribeExistingCommands(t *testing.T) {
	p := Plugin{Name: "notes", Commands: cmd.Routes{"show": cmd.Query(func(struct{}) cmd.Outcome {
		t.Fatal("handler ran during discovery")
		return cmd.OK(struct{}{})
	})}}
	p.ScheduledJobs = map[string]cmd.ScheduledJob{"daily": {Title: "Show notes", Action: "show", At: []string{"10:00"}, Timezone: "local"}}
	d, e := p.Declaration()
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	got, e := ParseDeclaration(b)
	if e != nil || !reflect.DeepEqual(got.Capabilities.Commands.ScheduledJobs, p.ScheduledJobs) {
		t.Fatal(string(b), got, e)
	}
	p.ScheduledJobs["daily"] = cmd.ScheduledJob{Title: "Show notes", Action: "undeclared", Every: "1h"}
	if _, e = p.Declaration(); e == nil {
		t.Fatal("accepted job with no corresponding handler")
	}
}
