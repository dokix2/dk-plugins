package author

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionBump(t *testing.T) {
	for _, tt := range []struct{ have, change, want string }{
		{"1.2.3", "minor", "1.3.0"}, {"1.2.3", "patch", "1.2.4"}, {"v1.2.3", "major", "v2.0.0"},
		{"1.2.3-rc.1", "1.2.3", "1.2.3"}, {"1.0.0", "1.0.1-beta", "1.0.1-beta"},
		{"1.2.0", "1.2.0+build", ""}, {"v2.0.0", "1.0.0", ""}, {"1.2.3+build", "major", ""}, {"1.2.3", "latest", ""},
	} {
		v, e := nextVersion(tt.have, tt.change)
		if tt.want != v || (e == nil) != (tt.want != "") {
			t.Fatal(tt, v, e)
		}
	}
}

func TestOnlyChangesSelectedVersionAfterApproval(t *testing.T) {
	dir := t.TempDir()
	put := func(name, data string) {
		p := filepath.Join(dir, name)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	before := `{ "id" : "save", "version" : "1.2.3", "schema":1,"requires_plugins":[],"requires":[{"tool":"formatter","phase":"run"}],"hook":{"events":{"claude":"Stop"},"launch":{"tool":"formatter","args":["1.2.3"]}}}`
	put("agent-market.json", `{"schema":1,"name":"Test"}`)
	const file = "hooks/save/hook.json"
	put(file, before)
	if r, e := Run(t.Context(), Request{Directory: dir, Action: "validate"}, nil, Approval{}); e != nil || len(r.Offers) != 1 {
		t.Fatal(r, e)
	}
	q := Request{Directory: dir, Action: "version", Item: "hook/save", Bump: "patch"}
	var approval Approval
	r, e := Run(t.Context(), q, nil, approval)
	if e != nil || r.State != "changes" || r.Desired != "1.2.4" {
		t.Fatal(r, e)
	}
	b, e := os.ReadFile(filepath.Join(dir, file))
	if e != nil || string(b) != before {
		t.Fatal("preview wrote a file")
	}
	approval.Yes = true
	if _, e = Run(t.Context(), q, nil, approval); !errors.Is(e, ErrReview) {
		t.Fatal(e)
	}
	approval.PlanID = r.PlanID
	put(file, before+"\n")
	if _, e = Run(t.Context(), q, nil, approval); !errors.Is(e, ErrChanged) {
		t.Fatal(e)
	}
	put(file, before)
	if _, e = Run(t.Context(), q, nil, approval); e != nil {
		t.Fatal(e)
	}
	b, e = os.ReadFile(filepath.Join(dir, file))
	if e != nil || string(b) != strings.Replace(before, "1.2.3", "1.2.4", 1) {
		t.Fatal(e, string(b))
	}
	if _, e = Run(t.Context(), q, nil, approval); !errors.Is(e, ErrChanged) {
		t.Fatal("replay", e)
	}
}

func TestDestinationValidation(t *testing.T) {
	for _, address := range []string{"https://example.org/foo.git", "git@example.org:example.git", "ssh://git@example.org/examples", "/tmp/test.git"} {
		if !safeDestination(address) {
			t.Error(address)
		}
	}
	for _, address := range []string{"https://user:pass@example.org/foo.git", "https://example.org/foo?token=key", "git@example.org:../example.git", "ext::run something", "/tmp/a\n/tmp/b", "/", "-a", "https://host/repo.git\nssh://other/path"} {
		if safeDestination(address) {
			t.Error(address)
		}
	}
}
