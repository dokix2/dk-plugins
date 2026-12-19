package targets

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

func testItem(kind, name string) items.Item {
	it := items.Item{Kind: kind, Content: storage.Sum([]byte(name)), Manifest: items.Manifest{Schema: 1, ID: name, Version: "1.0.0", Plugins: []wire.Plugin{}}}
	switch kind {
	case "hook":
		it.Plugins = []wire.Plugin{{ID: "writer", From: "marketplace", Exact: "1.0.0"}}
		it.Hook = &items.Hook{Events: map[string]string{"claude": "Stop", "codex": "Stop", "antigravity": "Stop"}, Launch: wire.Launch{Plugin: "writer", Args: []string{"secret-free", "--json"}}}
	case "mcp":
		it.MCP = &items.MCP{Transport: "http", URL: "https://knowledge.example.org/mcp"}
	case "skill":
		it.Skill = storage.Tree{"SKILL.md": []byte("sample")}
	}
	return it
}
func makeLink(t *testing.T, it items.Item, target string) *wire.Link {
	t.Helper()
	d, e := Describe(it, wire.Choice{Item: it.Kind + "/" + it.ID, Target: target, Enabled: []string{}})
	if e != nil {
		t.Fatal(e)
	}
	l := &wire.Link{Description: d}
	if d.Definition.Launch != nil {
		l.Executable = "/test path/owner's dir/dk"
		l.Reference = storage.Fingerprint(d)
	}
	return l
}
func testLocal(t *testing.T) Local {
	return Local{Store: storage.Store{Home: t.TempDir()}, HasCommand: func(string) bool { return true }}
}
func put(t *testing.T, l Local, name, data string) {
	t.Helper()
	f := filepath.Join(l.Store.Home, name)
	if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(f, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
}
func content(t *testing.T, l Local, name string) string {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(l.Store.Home, name))
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func apply(t *testing.T, l Local, prev, next *wire.Link) Change {
	t.Helper()
	req := wire.Request{Previous: prev, Desired: next}
	c, e := l.Project(req, nil)
	if e != nil {
		t.Fatal(e)
	}
	if prev == nil && c.Observation.Actual != "" || prev != nil && c.Observation.Actual != prev.Stamp {
		t.Fatal("unexpected prior", c.Observation)
	}
	if next != nil {
		next.Stamp = c.Observation.Expected
	}
	if e = l.Write(c); e != nil {
		t.Fatal(e)
	}
	got, e := l.Project(req, nil)
	if e != nil || got.Observation.Actual != c.Observation.Expected {
		t.Fatal("wrong result", got.Observation, e)
	}
	return c
}

func TestHooksPreserveSiblings(t *testing.T) {
	for _, client := range []string{"claude", "codex", "antigravity"} {
		t.Run(client, func(t *testing.T) {
			l := testLocal(t)
			it := testItem("hook", "save")
			first := makeLink(t, it, client)
			original := `{ "hooks" : {"Stop" : [{"hooks":[{"type":"command","command":"echo user"}]}]}, "statusLine" : {"command":"keep me"}, "other": 111111111111111111111111111 }`
			if client == "antigravity" {
				original = `{ "external": {"Stop":[{"hooks":[{"type":"command","command":"echo user"}]}]}}`
			}
			p, _ := parseLink(first)
			file, _ := l.path(p)
			put(t, l, file, original)
			c := apply(t, l, nil, first)
			if client == "codex" && c.Observation.Readiness != "trust_required" {
				t.Fatal(c.Observation)
			}
			second := makeLink(t, testItem("hook", "audit"), client)
			apply(t, l, nil, second)
			it.Hook.Events[client] = "SessionStart"
			it.Content = storage.Sum([]byte("new"))
			update := makeLink(t, it, client)
			apply(t, l, first, update)
			now := content(t, l, file)
			if strings.Contains(now, first.Reference) || strings.Count(now, second.Reference) != 1 || strings.Count(now, update.Reference) != 1 || !strings.Contains(now, "echo user") || !strings.Contains(now, "SessionStart") {
				t.Fatal(now)
			}
			if client != "antigravity" && !strings.Contains(now, `"statusLine" : {"command":"keep me"}, "other": 111111111111111111111111111`) {
				t.Fatal("sibling lost", now)
			}
			apply(t, l, update, nil)
			if !strings.Contains(content(t, l, file), second.Reference) {
				t.Fatal("sibling removed")
			}
			apply(t, l, second, nil)
			now = content(t, l, file)
			if !strings.Contains(now, "echo user") || strings.Contains(now, "plugin invoke") {
				t.Fatal(now)
			}
			var m map[string]any
			if json.Unmarshal([]byte(now), &m) != nil {
				t.Fatal("invalid document")
			}
		})
	}
}

func TestJSONConflictAndReorderedHandlers(t *testing.T) {
	l := testLocal(t)
	link := makeLink(t, testItem("hook", "audit"), "claude")
	file := ".claude/settings.json"
	h := string(encoded(handler(link)))
	for _, raw := range []string{`{"hooks":{},"hooks":{}}`, `{"hooks":{"Stop":false}}`, `{"hooks":{"Stop":[` + h + "," + h + `]}}`, "broken", ""} {
		put(t, l, file, raw)
		if _, err := l.Project(wire.Request{Desired: link}, nil); err == nil {
			t.Error("accepted", raw)
		}
		if content(t, l, file) != raw {
			t.Fatal("changed in preview")
		}
	}
	put(t, l, file, "{}")
	apply(t, l, nil, link)
	raw := `{"hooks":{"Stop":[{"hooks":[{"command":"echo user"}]},` + h + `]}}`
	put(t, l, file, raw)
	r, e := l.Project(wire.Request{Previous: link}, nil)
	if e != nil || r.Observation.Actual != link.Stamp {
		t.Fatal(e, r.Observation)
	}
	put(t, l, file, strings.Replace(raw, `"type":"command"`, `"type":"command","timeout":42`, 1))
	if e = l.Write(r); e == nil {
		t.Fatal("changed file overwritten")
	}
	changed, e := l.Project(wire.Request{Previous: link}, nil)
	if e != nil || changed.Observation.Actual == link.Stamp {
		t.Fatal("manual edits not detected", e)
	}
}

func TestServerIsolation(t *testing.T) {
	for _, client := range []string{"claude", "codex", "antigravity"} {
		t.Run(client, func(t *testing.T) {
			l := testLocal(t)
			it := testItem("mcp", "knowledge")
			link := makeLink(t, it, client)
			p, _ := parseLink(link)
			file, _ := l.path(p)
			foreign := `"projects":{"here":{"mcpServers":{"knowledge":{"command":"local"}}}}`
			original := `{"mcpServers":{"keep":{"url":"https://app.test/" }},` + foreign + `}`
			if client == "codex" {
				original = "# do not replace\nmodel = 'original'\n\n[mcp_servers.keep]\ncommand = 'keep' # keep\n"
				foreign = original
			}
			put(t, l, file, original)
			c := apply(t, l, nil, link)
			if c.Observation.Readiness != "authentication_unverified" {
				t.Fatal(c.Observation)
			}
			local := testItem("mcp", "search")
			local.MCP = &items.MCP{Transport: "stdio", Launch: &wire.Launch{Tool: "search-server", Args: []string{"--json"}}}
			local.Tools = []wire.Tool{{Tool: "search-server", Phase: "run"}}
			cmd := makeLink(t, local, client)
			apply(t, l, nil, cmd)
			apply(t, l, link, nil)
			now := content(t, l, file)
			if !strings.Contains(now, foreign) || !strings.Contains(now, cmd.Reference) || strings.Contains(now, it.MCP.URL) {
				t.Fatal(now)
			}
			apply(t, l, cmd, nil)
			if result := content(t, l, file); result != original {
				t.Fatalf("%q != %q", result, original)
			}
		})
	}
}
func TestCodexMCPHandlesOnlyOwnedSections(t *testing.T) {
	l := testLocal(t)
	it := testItem("mcp", "knowledge")
	it.MCP.Credential = "knowledge-user"
	link := makeLink(t, it, "codex")
	file := ".codex/config.toml"
	t.Setenv("DK_AGENT_KNOWLEDGE_USER", "test-credential-must-not-appear")
	c := apply(t, l, nil, link)
	if c.Observation.Readiness != "local_credential_required" || !bytes.Contains(c.after.Data, []byte("DK_AGENT_KNOWLEDGE_USER")) || bytes.Contains(c.after.Data, []byte(os.Getenv("DK_AGENT_KNOWLEDGE_USER"))) {
		t.Fatal("credential leak")
	}
	body := content(t, l, file)
	bad := []string{body + "user_setting = true\n", body + body, body + "[mcp_servers.knowledge]\n", strings.Replace(body, "# dk-agent end", "## deleted", 1), "model = bad\n"}
	for _, b := range bad {
		put(t, l, file, b)
		v, err := l.Project(wire.Request{Previous: link}, nil)
		if err == nil && v.Observation.Actual == link.Stamp {
			t.Error("accepted a conflicting document")
		}
		if content(t, l, file) != b {
			t.Fatal("wrote in preview")
		}
	}
	for _, client := range []string{"claude", "antigravity"} {
		if _, e := Describe(it, wire.Choice{Item: "mcp/knowledge", Target: client, Enabled: []string{}}); e != fault.Credential {
			t.Fatal(client, e)
		}
	}
}

func TestSkillsAndTargetScopes(t *testing.T) {
	l := testLocal(t)
	it := testItem("skill", "brief")
	for client, folder := range map[string]string{"claude": ".claude/skills/brief", "codex": ".codex/skills/brief", "antigravity": ".gemini/antigravity-cli/skills/brief"} {
		link := makeLink(t, it, client)
		v, e := l.Project(wire.Request{Desired: link, Root: "source"}, it.Skill)
		if e != nil || v.path != folder {
			t.Fatal(client, e, v.path)
		}
		if e = l.Write(v); e != nil {
			t.Fatal(e)
		}
		link.Stamp = v.Observation.Expected
		apply(t, l, link, nil)
	}
	put(t, l, ".agents/skills/brief/SKILL.md", "other")
	for _, client := range []string{"codex", "antigravity"} {
		if _, e := l.Project(wire.Request{Desired: makeLink(t, it, client), Root: "source"}, it.Skill); e == nil {
			t.Fatal("adopted shared path")
		}
	}
	l.HasCommand = func(string) bool { return false }
	if _, e := l.Project(wire.Request{Desired: makeLink(t, it, "claude"), Root: "source"}, it.Skill); e != fault.Unavailable {
		t.Fatal(e)
	}
	l.ClaudeHome = filepath.Join(l.Store.Home, "..", "outside")
	if _, e := l.Project(wire.Request{Desired: makeLink(t, it, "claude")}, it.Skill); e != fault.Unsafe {
		t.Fatal(e)
	}
}
