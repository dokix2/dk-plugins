package items

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
)

const skillManifest = `{"schema":1,"id":"brief","version":"1.0.0","requires_plugins":[]}`
const doc = "---\nname: brief\ndescription: Summarize a short text.\n---\nSummarize."
const hookManifest = `{"schema":1,"id":"save","version":"1.0.0","requires_plugins":[{"id":"writer","from":"marketplace","exact":"1.0.0"}],"hook":{"events":{"claude":"Stop"},"launch":{"plugin":"writer","args":[]}}}`
const mcpManifest = `{"schema":1,"id":"search","version":"1.0.0","requires_plugins":[],"mcp":{"transport":"http","url":"https://search.example.org/mcp","credential_ref":"test"}}`

func TestIndependentContentDigest(t *testing.T) {
	c := Catalog{Root: t.TempDir()}
	put := func(name, content string) {
		p := filepath.Join(c.Root, name)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put("skills/brief/skill.json", skillManifest)
	put("skills/brief/SKILL.md", doc)
	if _, e := c.Read("skill/brief"); e == nil {
		t.Fatal("missing market identity")
	}
	put("agent-market.json", `{"schema":1,"name":"Examples"}`)
	a, e := c.Read("skill/brief")
	if e != nil || a.Kind != "skill" || len(a.Skill) != 1 {
		t.Fatal(a, e)
	}
	put("hooks/save/hook.json", hookManifest)
	put("mcps/search/mcp.json", mcpManifest)
	if v, e := c.Names(); e != nil || strings.Join(v, ",") != "hook/save,mcp/search,skill/brief" {
		t.Fatal(v, e)
	}
	b, e := c.Read("skill/brief")
	if e != nil || a.Content != b.Content {
		t.Fatal("unrelated content changed release")
	}
	put("skills/brief/references/info.txt", "example")
	b, e = c.Read("skill/brief")
	if e != nil || a.Content == b.Content {
		t.Fatal("reference omitted", e)
	}
	put("skills/brief/skill.json", skillManifest+"\n")
	d, e := c.Read("skill/brief")
	if e != nil || b.Content == d.Content || b.Skill.Digest() != d.Skill.Digest() {
		t.Fatal("source and installation identity mixed", e)
	}
	put("marketplace.json", "{}")
	if _, e = c.Names(); e == nil {
		t.Fatal("accepted program market")
	}
}

func TestPortableSkillBoundary(t *testing.T) {
	files := storage.Tree{"skill.json": []byte(skillManifest), "SKILL.md": []byte(doc)}
	for _, name := range []string{"bin/run", "scripts/parse.py", "references/run.sh", "assets/SKILL.md", "references/.env", "other.md", "references/x.js"} {
		files[name] = []byte("text")
		if _, e := decodeItem("skill", "brief", files); e == nil {
			t.Errorf("accepted %s", name)
		}
		delete(files, name)
	}
	for _, input := range []string{"no metadata", strings.Replace(doc, "name: brief", "name: other", 1), strings.Replace(doc, "description:", "hooks:", 1), strings.Replace(doc, "name: brief", "name: brief\nname: brief", 1)} {
		files["SKILL.md"] = []byte(input)
		if _, e := decodeItem("skill", "brief", files); e == nil {
			t.Errorf("accepted %s", input)
		}
	}
	for _, key := range []string{"../secret", "skill/../../other", "skill/A", "unknown/name", "hooks/h", "/h"} {
		if _, _, _, e := Split(key); e == nil {
			t.Error(key)
		}
	}
}

func TestExecutableDeclarationsAndSecrets(t *testing.T) {
	for _, v := range []struct{ kind, name, valid string }{
		{"hook", "save", hookManifest}, {"mcp", "search", mcpManifest},
	} {
		if _, e := decodeItem(v.kind, v.name, storage.Tree{v.kind + ".json": []byte(v.valid)}); e != nil {
			t.Fatal(e)
		}
	}
	for _, input := range []string{
		strings.Replace(hookManifest, `"plugin":"writer"`, `"plugin":"other"`, 1),
		strings.Replace(hookManifest, `"args":[]`, `"args":[],"tool":"sh"`, 1),
		strings.Replace(hookManifest, `"args":[]`, `"args":["line\nbreak"]`, 1),
		strings.Replace(hookManifest, `"args":[]`, `"command":"sh"`, 1),
		strings.Replace(hookManifest, `"exact":"1.0.0"`, `"exact":""`, 1),
		strings.Replace(hookManifest, `"marketplace"`, `"self"`, 1),
		strings.Replace(hookManifest, `"writer"`, `"agent"`, 2),
		strings.Replace(hookManifest, `"plugin":"writer"`, `"plugin":"writer","tool":""`, 1),
		strings.Replace(hookManifest, `"exact":"1.0.0"`, `"exact":"1.0.0","min":"1.0.0"`, 1),
		strings.Replace(hookManifest, `"exact":"1.0.0"`, `"min":"2.0.0","before":"1.9.0"`, 1),
		strings.Replace(hookManifest, `"exact":"1.0.0"`, `"min":"1.0.0-rc.1","before":"2.0.0"`, 1),
		strings.Replace(hookManifest, `"hook":`, `"requires":[{"tool":"node","phase":"run","version":">=22"}],"hook":`, 1),
	} {
		if _, e := decodeItem("hook", "save", storage.Tree{"hook.json": []byte(input)}); e == nil {
			t.Error("invalid hook accepted", input)
		}
	}
	for _, endpoint := range []string{"file:///local", "http://insecure", "https://a:b@host/mcp", "https://s.test?key=x", "https://server.test/#secret", "https://.invalid", "https://a.test/%0D%0A", "https://server.test/{TOKEN}", "https://server.test/%3ftoken=abc", "https://bad.test:65536"} {
		if Endpoint(endpoint) {
			t.Error("invalid endpoint accepted", endpoint)
		}
	}
	for _, k := range []string{"token", "headers", "api_key", "command"} {
		b := strings.Replace(mcpManifest, `"credential_ref"`, `"`+k+`"`, 1)
		if _, e := decodeItem("mcp", "search", storage.Tree{"mcp.json": []byte(b)}); e == nil {
			t.Error(k)
		}
	}
}
