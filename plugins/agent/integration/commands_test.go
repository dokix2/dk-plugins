package integration

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testCommands(t *testing.T, f lab) {
	m := f.setup(t, "commands", false)
	dir := filepath.Join(f.root, "command-source")
	seed(t, dir)
	bare := filepath.Join(f.root, "commands.git")
	git(t, f.root, "clone", "--bare", dir, bare)
	git(t, dir, "remote", "add", "origin", bare)
	initial := git(t, bare, "rev-parse", "HEAD")
	const item = "skill/brief"
	file := filepath.Join(dir, "skills/brief/skill.json")
	before := read(t, file)
	query := func(action string, input object) object {
		return object{"name": "agent", "action": action, "input": input}
	}
	cli := func(action string, input object) []string {
		return []string{"plugin", "call", "agent", action, "--input", toJSON(t, input)}
	}
	parity := func(action string, input object) object {
		t.Helper()
		return m.parity("plugin.call", query(action, input), cli(action, input)...)
	}
	validate := object{"dir": dir}
	if v := parity("validate", validate); v["stage"] != "read" || v["plan_id"] != nil || !reflect.DeepEqual(v["data"], m.json("agent", "validate", "--dir", dir)) {
		t.Fatal("validation diverged", v)
	}
	if v := parity("plugin.version", object{}); "dk-agent "+v["data"].(object)["version"].(string) != strings.TrimSpace(m.run("agent", "--version")) {
		t.Fatal(v)
	}
	for _, input := range []object{{}, {"dir": "."}, {"dir": dir, "approved": true}, {"dir": dir, "stage": "apply"}, {"dir": dir, "args": []string{"--yes"}}} {
		r := m.rpc("plugin.call", query("validate", input))
		if r["state"] != "failed" || r["error"].(object)["code"] != "invalid_input" {
			t.Fatal(input, r)
		}
	}
	m.reject("plugin_call_denied", "agent", "--dk-command-v1")
	m.reject("plugin_call_denied", "agent", "resource", "v1", "activate")
	m.reject("does not declare", "plugin", "call", "agent", "install")
	input := object{"dir": dir, "item": item, "bump": "patch"}
	v := parity("version", input)
	data := v["data"].(object)
	native := m.json("agent", "version", item, "patch", "--dir", dir)
	if v["stage"] != "plan" || v["can_apply"] != true || data["plan_id"] != nil || native["plan_id"] != data["revision"] ||
		data["desired"] != "1.0.1" || read(t, file) != before {
		t.Fatal("unexpected preview", v, native)
	}
	approve := func(action string, input object, id any) object {
		t.Helper()
		q := query(action, input)
		q["approved"], q["plan_id"] = true, id
		return m.rpc("plugin.call", q)
	}
	// A native approval does not transfer to an unreviewed release.
	m.reject("plan changed", append(cli("version", input), "--yes", "--plan-id", native["plan_id"].(string))...)
	write(t, file, before+"\n", 0600)
	m.reject("plan changed", append(cli("version", input), "--yes", "--plan-id", v["plan_id"].(string))...)
	if read(t, file) != before+"\n" {
		t.Fatal("stale approval wrote content")
	}
	write(t, file, before, 0600)
	applied := approve("version", input, v["plan_id"])
	if applied["stage"] != "apply" || applied["state"] != "ok" || read(t, file) != strings.Replace(before, "1.0.0", "1.0.1", 1) || git(t, dir, "rev-parse", "HEAD") != initial {
		t.Fatal(applied)
	}
	m.reject("plan changed", append(cli("version", input), "--yes", "--plan-id", v["plan_id"].(string))...)
	commit(t, dir)
	next := git(t, dir, "rev-parse", "HEAD")
	pub := object{"dir": dir, "item": item}
	preview := parity("publish", pub)
	target := preview["data"].(object)["publication"].(object)
	if target["commit"] != next || target["destination"] != bare || git(t, bare, "rev-parse", "HEAD") != initial {
		t.Fatal("unexpected publication preview", preview)
	}
	// Apply through the CLI with the same ID returned by JSON-RPC.
	sent := m.json(append(cli("publish", pub), "--yes", "--plan-id", preview["plan_id"].(string))...)
	if sent["state"] != "ok" || sent["stage"] != "apply" || git(t, bare, "rev-parse", "HEAD") != next {
		t.Fatal(sent)
	}
	m.reject("plan changed", append(cli("publish", pub), "--yes", "--plan-id", preview["plan_id"].(string))...)
	if now := parity("publish", pub); now["data"].(object)["state"] != "ok" {
		t.Fatal("publish did not converge", now)
	}
	// A push that reaches the local remote and loses its acknowledgement is
	// ambiguous. The process must report unknown, never resend it on its own.
	m.apply("agent", "version", item, "patch", "--dir", dir)
	commit(t, dir)
	last := git(t, dir, "rev-parse", "HEAD")
	write(t, m.file("bin/git"), `#!/bin/sh
set -eu
export GIT_ALLOW_PROTOCOL=file
case " $* " in
  *" push "*)
    printf '%s\n' push >> "$HOME/pushes"
    /usr/bin/git "$@"
    echo "private simulated diagnostic" >&2
    exit 1 ;;
esac
exec /usr/bin/git "$@"
`, 0700)
	pending := parity("publish", pub)
	absent(t, m.file("pushes"))
	lost := approve("publish", pub, pending["plan_id"])
	if lost["state"] != "unknown" || lost["error"].(object)["code"] != "publication_unconfirmed" ||
		strings.Contains(toJSON(t, lost), "private simulated") || git(t, bare, "rev-parse", "HEAD") != last {
		t.Fatal("lost publication acknowledgement", lost)
	}
	if now := parity("publish", pub); now["data"].(object)["state"] != "ok" || m.read("pushes") != "push\n" {
		t.Fatal("recovery repeated an ambiguous write", now)
	}
	absent(t, m.file(".claude/skills/brief"))
	if r := m.json("agent", "status"); len(rows(t, r, "items")) != 0 {
		t.Fatal("authoring added a connection", r)
	}
	if _, err := os.Stat(m.file("network")); !os.IsNotExist(err) {
		t.Fatal("unexpected managed fetch")
	}
}
