package integration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// The isolated host only looks up gh inside this machine's temporary home.
const releaseGH = `#!/bin/sh
set -eu
case "$1 $2" in
  "api --hostname")
    test "$8" = repos/example/programs/contents/marketplace.json
    cat "$HOME/index.json" ;;
  "release download")
    test "$3" = agent-v0.1.0-test.1
    test "$5" = github.com/example/programs
    test "$7" = dk-agent
    echo "$3" >> "$HOME/downloads"
    if test -f "$HOME/broken"; then printf 'truncated'; else cat "$HOME/release"; fi ;;
  *) exit 94 ;;
esac
`

func registerRelease(t *testing.T, m machine) {
	t.Helper()
	compile(t, "..", "./cmd/dk-agent", m.file("release"), "-trimpath", "-ldflags=-s -w -X main.version=0.1.0-test.1")
	// An existing schema 3 release is still usable after a schema 4 program.
	manifest := decode(t, read(t, "../release.json"))
	manifest["schema"], manifest["protocol"] = 3, 1
	manifest["capabilities"] = object{"resources": 1}
	manifest["version"] = "0.1.0-test.1"
	manifest["platforms"] = object{runtime.GOOS + "-" + runtime.GOARCH: object{
		"source": "github-release:example/programs/agent-v0.1.0-test.1/dk-agent",
		"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(m.read("release")))),
	}}
	m.put("index.json", toJSON(t, object{"schema": 3, "name": "Releases", "plugins": []object{manifest}}))
	write(t, m.file("bin/gh"), releaseGH, 0700)
	m.apply("marketplace", "add", "releases", "github:example/programs")
}

func testProgramSource(t *testing.T, f lab) {
	f.root = filepath.Join(f.root, "source-change")
	seed(t, filepath.Join(f.root, "items"))
	m := f.setup(t, "computer", true)
	registerRelease(t, m)
	m.put(".codex/skills/unrelated/SKILL.md", "keep")
	m.apply("agent", "market", "add", "notes", remoteSource)
	const targets = "claude,codex,antigravity"
	attach := []string{"agent", "install", "skill/brief", "--from", "notes", "--target", targets}
	detach := []string{"agent", "remove", "skill/brief", "--target", targets}
	m.apply(attach...)
	initial := m.json("agent", "status")
	markets := m.json("agent", "market", "list")
	roots := []string{".claude/skills", ".codex/skills", ".gemini/antigravity-cli/skills"}

	check := func(version string) {
		t.Helper()
		if strings.TrimSpace(m.run("agent", "--version")) != "dk-agent "+version ||
			m.json("plugin", "why", "agent")["impact_count"] != float64(len(roots)) {
			t.Fatal("manager version or usage changed")
		}
		if got := m.parity("resource.status", object{"manager": "agent"}, "agent", "status"); !reflect.DeepEqual(got, initial) {
			t.Fatal("unexpected skill version, origin or target", got)
		}
		for _, root := range roots {
			if m.read(root+"/brief/SKILL.md") != summary || m.read(root+"/brief/references/notes.md") != "one" {
				t.Fatal("changed skill", root)
			}
		}
		if m.read(".codex/skills/unrelated/SKILL.md") != "keep" {
			t.Fatal("unrelated skill changed")
		}
		sync := rows(t, m.json("agent", "sync"), "items")
		if len(sync) != len(roots) {
			t.Fatal("missing sync targets", sync)
		}
		for _, row := range sync {
			if row["action"] != "noop" {
				t.Fatal("pending changes", row)
			}
		}
	}

	m.reject("plugin_source_conflict", "plugin", "install", "releases/agent", "--yes")
	m.reject("plugin_source_conflict", "plugin", "update", "releases/agent", "--yes")
	m.reject("dependency_in_use", "plugin", "remove", "agent", "--yes")
	absent(t, m.file("downloads"))
	check("0.0.0-dev")

	// An edit on one target invalidates the entire reviewed removal.
	params := object{"manager": "agent", "action": "remove", "item": "skill/brief", "targets": strings.Split(targets, ",")}
	preview := m.parity("resource.plan", params, detach...)
	const edited = ".codex/skills/brief/SKILL.md"
	m.put(edited, "local edits")
	m.reject("plan changed", append(detach, "--yes", "--plan-id", preview["plan_id"].(string))...)
	m.reject("local_edits", detach...)
	if m.read(edited) != "local edits" || m.read(".claude/skills/brief/SKILL.md") != summary || m.read(".gemini/antigravity-cli/skills/brief/SKILL.md") != summary {
		t.Fatal("a stale approval changed a target")
	}
	m.put(edited, summary)

	disconnect := func() {
		t.Helper()
		m.apply(detach...)
		for _, root := range roots {
			absent(t, m.file(root+"/brief"))
		}
		if m.read(".codex/skills/unrelated/SKILL.md") != "keep" {
			t.Fatal("removed unrelated skill")
		}
		m.apply("plugin", "remove", "agent")
	}
	reconnect := func(version string) {
		t.Helper()
		if !reflect.DeepEqual(m.json("agent", "market", "list"), markets) || len(rows(t, m.json("agent", "sync"), "items")) != 0 {
			t.Fatal("content aliases must persist, selections require explicit reinstall")
		}
		m.apply(attach...)
		check(version)
	}

	// Changing origin is not a rollback. Keep the dev market available to
	// reinstall the manager if the approved release cannot be downloaded.
	disconnect()
	m.put("broken", "1")
	plan := m.json("plugin", "install", "releases/agent")
	m.reject("checksum_failed", "plugin", "install", "releases/agent", "--yes", "--plan-id", plan["plan_id"].(string))
	if len(rows(t, m.json("plugin", "list"), "plugins")) != 0 {
		t.Fatal("invalid manager activated")
	}
	m.apply("plugin", "install", "personal/agent")
	reconnect("0.0.0-dev")

	if err := os.Remove(m.file("broken")); err != nil {
		t.Fatal(err)
	}
	disconnect()
	m.apply("plugin", "install", "releases/agent")
	m.reject("no previous release", "plugin", "rollback", "agent")
	m.put("offline", "1")
	m.reject("source_unavailable", attach...)
	for _, root := range roots {
		absent(t, m.file(root+"/brief"))
	}
	if err := os.Remove(m.file("offline")); err != nil {
		t.Fatal(err)
	}
	reconnect("0.1.0-test.1")
	if got := strings.Count(m.read("downloads"), "\n"); got != 2 {
		t.Fatal("unexpected download count", got)
	}
}
