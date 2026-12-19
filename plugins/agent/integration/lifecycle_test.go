package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const summary = "---\nname: brief\ndescription: Summarize recent work\n---\nDo not guess.\n"
const hook = `{"schema":1,"id":"save","version":"1.0.0","requires_plugins":[{"id":"wiki","from":"marketplace","min":"1.0.0","before":"2.0.0"}],"hook":{"events":{"claude":"Stop","codex":"Stop","antigravity":"Stop"},"launch":{"plugin":"wiki","args":["save","a b"]}}}`
const stdio = `{"schema":1,"id":"lookup","version":"1.0.0","requires_plugins":[],"requires":[{"tool":"search-server","phase":"run"}],"mcp":{"transport":"stdio","launch":{"tool":"search-server","args":["serve","--stdio"]}}}`
const endpoint = `{"schema":1,"id":"knowledge","version":"1.0.0","requires_plugins":[],"mcp":{"transport":"http","url":"https://example.org/mcp"}}`

func seed(t *testing.T, dir string) {
	t.Helper()
	for k, v := range map[string]string{
		"agent-market.json":                `{"schema":1,"name":"Fixture"}`,
		"skills/brief/skill.json":          `{"schema":1,"id":"brief","version":"1.0.0","requires_plugins":[]}`,
		"skills/brief/SKILL.md":            summary,
		"skills/brief/references/notes.md": "one",
		"hooks/save/hook.json":             hook,
		"mcps/lookup/mcp.json":             stdio,
		"mcps/knowledge/mcp.json":          endpoint,
	} {
		write(t, filepath.Join(dir, k), v, 0600)
	}
	git(t, dir, "init", "-q", "-b", "main")
	commit(t, dir)
}

func rows(t *testing.T, r object, field string) []object {
	t.Helper()
	if r[field] == nil {
		return nil
	}
	list, ok := r[field].([]any)
	if !ok {
		t.Fatal(r)
	}
	var result []object
	for _, v := range list {
		result = append(result, v.(object))
	}
	return result
}

func TestEndToEnd(t *testing.T) {
	f := build(t)
	t.Run("structured author commands", func(t *testing.T) { testCommands(t, f) })
	t.Run("explicit local Git publication", func(t *testing.T) { testAuthor(t, f) })
	t.Run("real binary global lifecycle", func(t *testing.T) { testLocal(t, f) })
	t.Run("program source transition", func(t *testing.T) { testProgramSource(t, f) })
	t.Run("git sharing and fleet", func(t *testing.T) { testFleet(t, f) })
}
func testLocal(t *testing.T, f lab) {
	m := f.setup(t, "one", false)
	dir := filepath.Join(f.root, "content")
	seed(t, dir)
	m.put(".codex/config.toml", "# keep comment\nmodel = 'example'\n")
	m.put(".claude/settings.json", `{ "statusLine": {"command":"keep"}, "hooks":{"Stop":[{"hooks":[{"type":"command","command":"user hook"}]}]}}`)
	m.put(".claude.json", `{"projects":{"demo":{"mcpServers":{"lookup":{"command":"keep"}}}}}`)
	m.reject("separate resource marketplace", "agent", "market", "add", "wrong", m.file("programs"))
	m.apply("agent", "market", "add", "personal", dir)
	if rs := rows(t, m.parity("resource.list", object{"manager": "agent", "from": "personal"}, "agent", "list", "--from", "personal"), "items"); len(rs) != 4 {
		t.Fatal(rs)
	}
	targets := []string{"claude", "codex", "antigravity"}
	for _, k := range []string{"skill/brief", "hook/save", "mcp/lookup", "mcp/knowledge"} {
		q := object{"manager": "agent", "action": "install", "item": k, "targets": targets, "from": "personal"}
		args := []string{"agent", "install", k, "--target", "antigravity,claude,codex", "--from", "personal"}
		r := m.parity("resource.plan", q, args...)
		if r["state"] != "changes" || len(rows(t, r, "items")) != 3 {
			t.Fatal("preview", r)
		}
		if k == "hook/save" && len(rows(t, r, "dependencies")) != 1 {
			t.Fatal("duplicate providers", r)
		}
		q["approved"] = true
		q["plan_id"] = r["plan_id"]
		if v := m.rpc("resource.apply", q); v["state"] != "ok" {
			t.Fatal(v)
		}
	}
	if n := m.json("plugin", "why", "wiki")["impact_count"]; n != float64(3) {
		t.Fatal("direct consumers", n)
	}
	m.reject("dependency_in_use", "plugin", "remove", "agent")
	m.reject("dependency_in_use", "plugin", "remove", "wiki")
	r := m.parity("resource.plan", object{"manager": "agent", "action": "sync"}, "agent", "sync")
	if len(rows(t, r, "items")) != 12 || r["state"] != "ok" {
		t.Fatal(r)
	}
	for _, row := range rows(t, r, "items") {
		if row["action"] != "noop" {
			t.Fatal(row)
		}
	}
	if !strings.Contains(m.read(".claude/settings.json"), `"statusLine": {"command":"keep"}`) || !strings.Contains(m.read(".codex/config.toml"), "# keep comment") {
		t.Fatal("foreign settings changed")
	}
	absent(t, m.file(".agents/skills/brief"))
	var conf struct {
		Hooks map[string][]struct{ Hooks []struct{ Command string } }
	}
	if e := json.Unmarshal([]byte(m.read(".claude/settings.json")), &conf); e != nil {
		t.Fatal(e)
	}
	cmd := conf.Hooks["Stop"][1].Hooks[0].Command
	ref := cmd[strings.LastIndex(cmd, " ")+1:]
	if len(ref) != 64 || strings.Contains(cmd, "a b") {
		t.Fatal("argument injection", cmd)
	}
	const data = "test-input\n"
	check := func(reference, text string, code int) {
		t.Helper()
		out, diag, status := m.exec(data, "plugin", "invoke", reference)
		if status != code || out != text+"\n"+data || diag != "" {
			t.Fatal(status, out, diag)
		}
	}
	check(ref, "save a b", 7)
	servers := decode(t, m.read(".claude.json"))["mcpServers"].(object)
	local := servers["lookup"].(object)
	mcpRef := local["args"].([]any)[2].(string)
	check(mcpRef, "serve --stdio", 9)
	testStreamCleanup(t, m, mcpRef)
	m.reject("expected one resource reference", "plugin", "invoke", ref, "extra")
	m.reject("inactive or unverified", "plugin", "invoke", strings.Repeat("f", 64))
	m.apply("agent", "remove", "hook/save", "--target", "claude")
	m.reject("inactive or unverified", "plugin", "invoke", ref)
	if !strings.Contains(m.read(".claude/settings.json"), "user hook") {
		t.Fatal("unrelated hook lost")
	}
	// Uncommitted edits must not affect the installed selections.
	refFile := filepath.Join(dir, "skills/brief/references/notes.md")
	write(t, refFile, "two", 0600)
	if r := m.json("agent", "sync", "skill/brief"); r["state"] != "ok" {
		t.Fatal("read work tree", r)
	}
	commit(t, dir)
	m.reject("release_changed", "agent", "sync", "skill/brief")
	manifest := filepath.Join(dir, "skills/brief/skill.json")
	write(t, manifest, strings.Replace(read(t, manifest), "1.0.0", "1.0.1", 1), 0600)
	commit(t, dir)
	a := m.json("agent", "sync", "skill/brief")
	write(t, filepath.Join(dir, "README.md"), "irrelevant", 0600)
	commit(t, dir)
	m.reject("plan changed", "agent", "sync", "skill/brief", "--yes", "--plan-id", a["plan_id"].(string))
	m.apply("agent", "sync", "skill/brief")
	if m.read(".codex/skills/brief/references/notes.md") != "two" {
		t.Fatal("update missing")
	}
	m.put(".codex/skills/brief/SKILL.md", "my edits")
	m.reject("local_edits", "agent", "sync", "skill/brief")
	m.reject("local_edits", "agent", "remove", "skill/brief", "--target", "codex")
	if e := os.Remove(m.file("bin/search-server")); e != nil {
		t.Fatal(e)
	}
	m.reject("inactive or unverified", "plugin", "invoke", mcpRef)
	if e := os.Rename(dir, dir+"-offline"); e != nil {
		t.Fatal(e)
	}
	m.parity("resource.status", object{"manager": "agent", "item": "hook/save"}, "agent", "status", "hook/save")
	m.apply("agent", "remove", "hook/save", "--target", "antigravity,codex")
	m.apply("agent", "remove", "mcp/lookup", "--target", "antigravity,codex,claude")
	if !strings.Contains(m.read(".claude.json"), `"projects":{"demo":{"mcpServers":{"lookup":{"command":"keep"}}}}`) {
		t.Fatal("lost project settings")
	}
	m.run("plugin", "remove", "wiki", "--yes")
}
