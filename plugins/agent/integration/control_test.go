package integration

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCoreDrivesSkillInstall is a runnable walk through the public CLI and
// RPC. Only the test launcher records operation names. The production
// manager receives the original stdin and writes its reply directly to dk.
func TestCoreDrivesSkillInstall(t *testing.T) {
	f := build(t)
	const host = "demo"
	write(t, filepath.Join(f.root, host, "agent-under-test"), read(t, f.plugins), 0700)
	f.plugins = filepath.Join(f.root, "observed-agent")
	write(t, f.plugins, `#!/bin/sh
set -eu
test "$DK_CALL_PATH" = '@manager'
test -z "${DK_EXECUTABLE-}" || exit 20
test "$1" = resource && test "$2" = v1 || exit 21
printf '%s\n' "$3" >> "$HOME/ops"
exec "$HOME/agent-under-test" "$@"
`, 0700)
	m := f.setup(t, host, false)
	dir := filepath.Join(f.root, "content")
	seed(t, dir)
	write(t, filepath.Join(dir, "skills/brief/skill.json"), `{
		"schema":1, "id":"brief", "version":"1.0.0",
		"requires_plugins":[{"id":"wiki","from":"marketplace","min":"1.0.0","before":"2.0.0"}]
	}`, 0600)
	commit(t, dir)

	trace := func(phase, want string) {
		t.Helper()
		got := strings.Join(strings.Fields(m.read("ops")), " ")
		if got != want {
			t.Fatalf("%s: got %q, want %q", phase, got, want)
		}
		t.Logf("%s    Core → Agent    %s", phase, strings.ReplaceAll(got, " ", " → "))
		m.put("ops", "")
	}
	checkWiki := func(installed bool, consumers int) {
		t.Helper()
		usage := m.json("plugin", "why", "wiki")
		// The host omits impact_count when no one uses the provider.
		count, _ := usage["impact_count"].(float64)
		if usage["state"] != "ok" || usage["installed"] != installed || count != float64(consumers) {
			t.Fatalf("unexpected wiki installation or consumers: %v", usage)
		}
		t.Logf("Core    wiki installed=%t, consumers=%d", installed, consumers)
	}

	const file = ".claude/skills/brief/SKILL.md"
	plan := m.json("agent", "install", "skill/brief", "--target", "claude", "--from", dir)
	trace("plan", "describe inspect")
	absent(t, m.file(file))
	if plan["can_apply"] != true || len(rows(t, plan, "dependencies")) != 1 {
		t.Fatal("preview must plan the provider without installing it", plan)
	}
	checkWiki(false, 0)

	// Approve the CLI plan through RPC, on the same disposable machine.
	result := m.rpc("resource.apply", object{
		"manager": "agent", "action": "install", "item": "skill/brief",
		"targets": []string{"claude"}, "from": dir,
		"approved": true, "plan_id": plan["plan_id"],
	})
	trace("apply", "describe inspect prepare activate inspect")
	if result["state"] != "ok" || m.read(file) != summary {
		t.Fatal("expected a provider and a connected skill", result)
	}
	checkWiki(true, 1)
	m.reject("dependency_in_use", "plugin", "remove", "wiki")

	sync := m.json("agent", "sync")
	trace("sync", "describe inspect")
	if sync["state"] != "ok" || sync["can_apply"] == true {
		t.Fatal("unchanged skill should require no writes", sync)
	}

	status := m.json("agent", "status", "skill/brief")
	trace("status", "inspect")
	if status["state"] != "ok" || len(rows(t, status, "items")) != 1 {
		t.Fatal("missing active skill", status)
	}

	m.apply("agent", "remove", "skill/brief", "--target", "claude")
	trace("remove (plan + apply)", "inspect inspect prepare detach inspect")
	absent(t, m.file(file))
	checkWiki(true, 0)
}
