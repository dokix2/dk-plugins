package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testAuthor(t *testing.T, f lab) {
	m := f.setup(t, "author", false)
	dir := filepath.Join(f.root, "draft")
	seed(t, dir)
	localBare := filepath.Join(f.root, "isolated.git")
	git(t, f.root, "clone", "--bare", dir, localBare)
	git(t, dir, "remote", "add", "origin", localBare)
	initial := git(t, localBare, "rev-parse", "HEAD")
	t.Run("subdirectories cannot mix markets", func(t *testing.T) {
		m := f.setup(t, "mixed", false)
		root := filepath.Join(f.root, "two-markets")
		write(t, filepath.Join(root, "content", "agent-market.json"), `{"schema":1,"name":"Example"}`, 0600)
		write(t, filepath.Join(root, "programs", "marketplace.json"), "{}", 0600)
		args := []string{"agent", "market", "add", "wrong", root, "--path", "content"}
		m.reject("separate resource marketplace", args...)
		git(t, root, "init", "-q", "-b", "main")
		commit(t, root)
		m.reject("separate resource marketplace", args...)
		if row := m.json("agent", "market", "list"); row["items"] != nil {
			t.Fatal("registered a mixed source", row)
		}
	})
	if v := m.json("agent", "validate", "--dir", dir); len(rows(t, v, "items")) != 4 {
		t.Fatal(v)
	}
	// The authoring check and the host must both reject a program market
	// hidden below an otherwise valid content root.
	mixed := filepath.Join(dir, "other", "marketplace.json")
	write(t, mixed, "{}", 0600)
	m.reject("mixed_market", "agent", "validate", "--dir", dir)
	m.reject("mixed_market", "agent", "version", "skill/brief", "patch", "--dir", dir)
	if e := os.Remove(mixed); e != nil {
		t.Fatal(e)
	}
	doc := filepath.Join(dir, "skills/brief/SKILL.md")
	write(t, doc, summary+"Added guidance.\n", 0600)
	pub := []string{"agent", "publish", "skill/brief", "--dir", dir}
	m.reject("clean content market", pub...)
	m.apply("agent", "version", "skill/brief", "minor", "--dir", dir)
	if git(t, dir, "rev-parse", "HEAD") != initial {
		t.Fatal("version command created a commit")
	}
	commit(t, dir)
	next := git(t, dir, "rev-parse", "HEAD")
	if next == initial {
		t.Fatal("fixture commit missing")
	}
	r := m.json(pub...)
	if r["state"] != "changes" || git(t, localBare, "rev-parse", "HEAD") != initial {
		t.Fatal("preview wrote to destination")
	}
	write(t, doc, summary, 0600)
	m.reject("clean content market", append(pub, "--yes", "--plan-id", r["plan_id"].(string))...)
	write(t, doc, summary+"Added guidance.\n", 0600)
	// Both repositories were created below this test's temporary directory.
	// No hosted repository is configured or contacted.
	if !strings.HasPrefix(r["publication"].(object)["destination"].(string), f.root+"/") {
		t.Fatal("nonlocal destination")
	}
	m.apply(pub...)
	if git(t, localBare, "rev-parse", "HEAD") != next {
		t.Fatal("expected the reviewed single commit")
	}
	if m.json(pub...)["state"] != "ok" {
		t.Fatal("publish did not converge")
	}
	write(t, filepath.Join(dir, "other.md"), "unrelated", 0600)
	m.apply("agent", "version", "skill/brief", "patch", "--dir", dir)
	commit(t, dir)
	m.reject("only one existing commit", pub...)
	if git(t, localBare, "rev-parse", "HEAD") != next {
		t.Fatal("published a mixed commit")
	}
}
