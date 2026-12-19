package manager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/targets"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

type recordSource struct {
	item items.Item
}

func (r *recordSource) Names() ([]string, error)            { return []string{"skill/brief"}, nil }
func (r *recordSource) Read(key string) (items.Item, error) { return r.item, nil }

func TestManagerLifecycleAndApproval(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, ".claude/skills/brief/SKILL.md")
	src := &recordSource{item: items.Item{Kind: "skill", Content: storage.Sum([]byte("source")), Manifest: items.Manifest{Schema: 1, ID: "brief", Version: "1.0.0", Plugins: []wire.Plugin{}}, Skill: storage.Tree{"SKILL.md": []byte("one")}}}
	local := targets.Local{Store: storage.Store{Home: home}, HasCommand: func(string) bool { return true }}
	opens := 0
	service := wire.Server{Name: "agent", Manager: Service{Local: func() (Target, error) { return local, nil }, Open: func(path string) Source {
		opens++
		if path != "approved" {
			t.Fatal("wrong source", path)
		}
		return src
	}}}
	request := wire.Request{Schema: 1, Manager: "agent", Op: "describe", Root: "approved"}
	if got := service.Handle(request); len(got.Offers) != 1 || got.Error != "" {
		t.Fatal(got)
	}
	request.Choices = []wire.Choice{{Item: "skill/brief", Target: "claude", Enabled: []string{}}}
	got := service.Handle(request)
	if len(got.Descriptions) != 1 || got.Error != "" {
		t.Fatal(got)
	}
	link := &wire.Link{Description: got.Descriptions[0]}
	req := wire.Request{Schema: 1, Manager: "agent", Op: "inspect", Root: "approved", Desired: link}
	result := service.Handle(req)
	o := result.Observation
	if result.Error != "" || o == nil || o.Actual != "" || o.Expected != src.item.Skill.Digest() {
		t.Fatal(result)
	}
	req.Op = "prepare"
	req.Change = storage.Sum([]byte("first approval"))
	link.Stamp = o.Expected
	out := service.Handle(req)
	if !items.Digest(out.Prepared) {
		t.Fatal(out)
	}
	req.Op = "activate"
	req.Prepared = out.Prepared
	req.Change = storage.Sum([]byte("not the same approval"))
	if v := service.Handle(req); v.Error != "precondition_changed" {
		t.Fatal(v)
	}
	req.Change = out.Change
	src.item.Skill["SKILL.md"] = []byte("changed")
	if v := service.Handle(req); v.Error != "precondition_changed" {
		t.Fatal(v)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatal("premature mutation")
	}
	src.item.Skill["SKILL.md"] = []byte("one")
	if v := service.Handle(req); v.Error != "" {
		t.Fatal(v)
	}
	if v := service.Handle(req); v.Error != "precondition_changed" {
		t.Fatal("repeated activation", v)
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "one" {
		t.Fatal(e)
	}
	opened := opens
	req = wire.Request{Schema: 1, Manager: "agent", Op: "inspect", Previous: link}
	if r := service.Handle(req); r.Observation == nil || r.Observation.Actual != link.Stamp {
		t.Fatal(r)
	}
	req.Op = "prepare"
	req.Change = storage.Sum([]byte("remove"))
	out = service.Handle(req)
	if !items.Digest(out.Prepared) {
		t.Fatal(out)
	}
	req.Op = "detach"
	req.Prepared = out.Prepared
	if v := service.Handle(req); v.Error != "" {
		t.Fatal(v)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) || opens != opened {
		t.Fatal("offline detach failed")
	}
}
