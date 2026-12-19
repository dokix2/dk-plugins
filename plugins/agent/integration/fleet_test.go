package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testFleet(t *testing.T, f lab) {
	dir := filepath.Join(f.root, "items")
	seed(t, dir)
	env := filepath.Join(f.root, "env")
	write(t, filepath.Join(env, "dk.toml"), "schema=1\n", 0600)
	write(t, filepath.Join(env, "mise.toml"), "[bootstrap.remote.hosts.alpha]\nhost='alpha'\n[bootstrap.remote.hosts.beta]\nhost='beta'\n[bootstrap.remote.hosts.gamma]\nhost='gamma'\n", 0600)
	git(t, env, "init", "-q", "-b", "main")
	commit(t, env)
	x, y, z := f.setup(t, "alpha", true), f.setup(t, "beta", true), f.setup(t, "gamma", true)
	for _, m := range []machine{x, y, z} {
		m.run("env", "bind", "--dir", env, "--machine", m.host)
		m.apply("agent", "market", "add", "personal", remoteSource)
	}
	x.apply("agent", "install", "skill/brief", "--from", "personal", "--target", "claude")
	x.apply("agent", "install", "mcp/knowledge", "--from", "personal", "--target", "claude")
	before := strings.Count(x.read("network"), "fetch")
	x.put("offline", "yes")
	x.reject("source_unavailable", "agent", "sync")
	if calls := strings.Count(x.read("network"), "fetch") - before; calls != 1 {
		t.Fatalf("same failed origin fetched %d times", calls)
	}
	if e := os.Remove(x.file("offline")); e != nil {
		t.Fatal(e)
	}
	y.apply("agent", "install", "skill/brief", "--from", "personal", "--target", "codex")
	z.apply("agent", "install", "mcp/knowledge", "--from", "personal", "--target", "antigravity")
	calls := filepath.Join(f.root, "calls")
	absent(t, calls)
	manifest := filepath.Join(dir, "skills/brief/skill.json")
	write(t, manifest, strings.Replace(read(t, manifest), "1.0.0", "1.0.1", 1), 0600)
	write(t, filepath.Join(dir, "skills/brief/SKILL.md"), summary+"Added guidance.\n", 0600)
	commit(t, dir)
	if r := x.json("agent", "sync"); r["state"] != "changes" {
		t.Fatal(r)
	}
	absent(t, calls)
	x.reject("unknown machine", "agent", "sync", "--machines", "other")
	absent(t, calls)
	args := []string{"agent", "sync", "--machines", "beta,alpha"}
	params := object{"manager": "agent", "action": "sync", "machines": []string{"alpha", "beta"}}
	preview := x.parity("resource.plan", params, args...)
	if preview["state"] != "changes" || preview["can_apply"] != true || len(rows(t, preview, "results")) != 2 {
		t.Fatal(preview)
	}
	if strings.Contains(read(t, calls), "gamma") {
		t.Fatal("contacted unselected device")
	}
	y.put("wrong", "yes")
	x.reject("partial", args...)
	if e := os.Remove(y.file("wrong")); e != nil {
		t.Fatal(e)
	}
	y.put("disconnected", "yes")
	x.reject("offline", args...)
	x.reject("plan changed", append(args, "--yes", "--plan-id", preview["plan_id"].(string))...)
	if x.read(".claude/skills/brief/SKILL.md") != summary {
		t.Fatal("changed local before checking fleet")
	}
	if e := os.Remove(y.file("disconnected")); e != nil {
		t.Fatal(e)
	}
	y.put("lose-reply", "yes")
	x.reject("apply_unknown", append(args, "--yes", "--plan-id", preview["plan_id"].(string))...)
	if e := os.Remove(y.file("lose-reply")); e != nil {
		t.Fatal(e)
	}
	for _, result := range rows(t, x.parity("resource.plan", params, args...), "results") {
		if result["state"] != "ok" || rows(t, result, "items")[0]["action"] != "noop" {
			t.Fatal("uncertain response was replayed", result)
		}
	}
	if !strings.Contains(y.read(".codex/skills/brief/SKILL.md"), "Added") || !strings.Contains(x.read(".claude/skills/brief/SKILL.md"), "Added") {
		t.Fatal("incomplete fleet apply")
	}
	if strings.Contains(read(t, calls), "gamma") {
		t.Fatal("unexpected access to third machine")
	}
	absent(t, x.file(".codex/skills/brief"))
	absent(t, y.file(".claude/skills/brief"))
	absent(t, z.file(".claude/skills/brief"))
	v := x.json("agent", "sync", "--machines", "gamma,beta,alpha")
	if v["state"] != "ok" || len(rows(t, v, "results")) != 3 {
		t.Fatal(v)
	}
	absent(t, z.file(".codex/skills/brief"))
	testInterruptedFleet(t, dir, x, y, z)
}

// A request may get lost before the target starts. The controller cannot
// distinguish that case from a lost success reply. Query all three again,
// then apply only to the one machine still requiring the approved change.
func testInterruptedFleet(t *testing.T, dir string, x, y, z machine) {
	t.Helper()
	manifest := filepath.Join(dir, "skills/brief/skill.json")
	write(t, manifest, strings.Replace(read(t, manifest), "1.0.1", "1.0.2", 1), 0600)
	write(t, filepath.Join(dir, "skills/brief/SKILL.md"), summary+"Another edit.\n", 0600)
	commit(t, dir)
	const record = ".local/share/dk/resources/state.json"
	const local = ".claude/skills/brief/SKILL.md"
	const remote = ".codex/skills/brief/SKILL.md"
	oldGamma, oldBeta := fileInfo(t, z.file(record)), fileInfo(t, y.file(record))
	args := []string{"agent", "sync", "--machines", "gamma,beta,alpha"}
	plan := x.json(args...)
	y.put("drop-request", "yes")
	x.reject("apply_unknown", append(args, "--yes", "--plan-id", plan["plan_id"].(string))...)
	if e := os.Remove(y.file("drop-request")); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(x.read(local), "Another edit") || !strings.Contains(y.read(remote), "Added guidance") || !os.SameFile(oldBeta, fileInfo(t, y.file(record))) {
		t.Fatal("expected only the local change before re-planning")
	}
	done, skill := fileInfo(t, x.file(record)), fileInfo(t, x.file(local))
	retry := x.json(args...)
	if retry["plan_id"] == plan["plan_id"] || retry["can_apply"] != true {
		t.Fatal(retry)
	}
	results := rows(t, retry, "results")
	if len(results) != 3 || results[0]["machine"] != "alpha" || results[0]["state"] != "ok" || results[1]["machine"] != "beta" || results[1]["state"] != "changes" || results[2]["machine"] != "gamma" || results[2]["state"] != "ok" {
		t.Fatal("bad retry set", retry)
	}
	x.reject("plan changed", append(args, "--yes", "--plan-id", plan["plan_id"].(string))...)
	if r := x.json(append(args, "--yes", "--plan-id", retry["plan_id"].(string))...); r["state"] != "ok" {
		t.Fatal("retry failed", r)
	}
	if x.read(local) != y.read(remote) || !os.SameFile(done, fileInfo(t, x.file(record))) || !os.SameFile(skill, fileInfo(t, x.file(local))) || !os.SameFile(oldGamma, fileInfo(t, z.file(record))) {
		t.Fatal("replay rewrote a settled machine or skipped the interrupted target")
	}
	if r := x.json(args...); r["state"] != "ok" || r["can_apply"] == true {
		t.Fatal(r)
	}
	if strings.Contains(read(t, filepath.Join(filepath.Dir(x.home), "attempts")), "gamma") {
		t.Fatal("sent an apply request to a machine with no matching changes")
	}
}

func fileInfo(t *testing.T, name string) os.FileInfo {
	t.Helper()
	v, e := os.Stat(name)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
