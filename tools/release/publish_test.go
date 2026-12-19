package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type simulated struct {
	remoteState
	events               []string
	failAt               int
	badDigest, loseReply bool
}

func (m *simulated) Inspect(context.Context, plan) (remoteState, error) { return m.remoteState, nil }
func (m *simulated) CreateDraft(_ context.Context, r report) error {
	m.events = append(m.events, "draft")
	m.Release = &remoteRelease{ID: 12, Tag: r.Plan.Tag, Target: r.Plan.Commit, Body: r.note(), Draft: true, Prerelease: r.Plan.prerelease()}
	return nil
}
func (m *simulated) Upload(_ context.Context, tag, file string) error {
	if !m.Release.Draft || m.Release.Tag != tag {
		return errors.New("wrong destination")
	}
	m.events = append(m.events, filepath.Base(file))
	if m.failAt == len(m.events) {
		return errors.New("upload interrupted")
	}
	d, n, err := fingerprint(file)
	if err != nil {
		return err
	}
	if m.badDigest {
		d = "mismatch"
	}
	m.Release.Assets = append(m.Release.Assets, remoteAsset{filepath.Base(file), "uploaded", "sha256:" + d, n})
	return nil
}
func (m *simulated) Publish(_ context.Context, id int64) error {
	if !m.Release.Draft || m.Release.ID != id {
		return errors.New("wrong release")
	}
	m.events = append(m.events, "publish")
	m.Release.Draft = false
	m.TagCommit = m.Release.Target
	if m.loseReply {
		return errors.New("connection dropped")
	}
	return nil
}

func sample(t *testing.T) report {
	t.Helper()
	r := report{PlanID: strings.Repeat("b", 64), Dir: t.TempDir(), Plan: plan{ID: "hello", Version: "1.2.3-rc.1", Tag: "hello-v1.2.3-rc.1", Commit: strings.Repeat("a", 40), Repo: "example/demo"}}
	for _, name := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(r.Dir, name), []byte(name), 0700); err != nil {
			t.Fatal(err)
		}
		r.Plan.Assets = append(r.Plan.Assets, asset{Name: name, SHA256: digest([]byte(name)), Size: int64(len(name))})
	}
	return r
}
func TestRecovery(t *testing.T) {
	r := sample(t)
	m := &simulated{failAt: 3}
	attempt := func() error { return publish(t.Context(), m, r, r.Dir, func() error { return nil }) }
	if e := attempt(); e == nil || !m.Release.Draft || len(m.Release.Assets) != 1 {
		t.Fatal("partial upload", e)
	}
	m.loseReply = true
	if e := attempt(); e == nil || m.Release.Draft {
		t.Fatal("lost reply", e)
	}
	if e := attempt(); e != nil {
		t.Fatal(e)
	}
	if got := strings.Join(m.events, ","); got != "draft,first,second,second,publish" {
		t.Fatal("duplicate release or overwrite", got)
	}
}
func TestPublishGuards(t *testing.T) {
	r := sample(t)
	for _, test := range []struct {
		name   string
		change func(*simulated)
	}{
		{"orphan tag", func(m *simulated) { m.Release = nil; m.TagCommit = r.Plan.Commit }},
		{"different tag target", func(m *simulated) { m.TagCommit = "other" }},
		{"different checkout", func(m *simulated) { m.Release.Target = "other" }},
		{"other draft", func(m *simulated) { m.Release.Body = "written by someone else" }},
		{"wrong prerelease", func(m *simulated) { m.Release.Prerelease = false }},
		{"unreviewed asset", func(m *simulated) { m.Release.Assets = []remoteAsset{{Name: "unknown"}} }},
		{"duplicate", func(m *simulated) {
			a := r.Plan.Assets[0]
			v := remoteAsset{a.Name, "uploaded", "sha256:" + a.SHA256, a.Size}
			m.Release.Assets = []remoteAsset{v, v}
		}},
		{"incomplete published", func(m *simulated) { m.Release.Draft = false; m.TagCommit = r.Plan.Commit }},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := &simulated{}
			if e := m.CreateDraft(t.Context(), r); e != nil {
				t.Fatal(e)
			}
			test.change(m)
			if e := publish(t.Context(), m, r, r.Dir, func() error { return nil }); e == nil || len(m.events) != 1 {
				t.Fatal(e, m.events)
			}
		})
	}
	for _, cond := range []string{"hash", "source"} {
		t.Run(cond, func(t *testing.T) {
			m := &simulated{badDigest: cond == "hash"}
			guard := func() error {
				if cond == "source" && m.Release != nil {
					return errors.New("local index changed")
				}
				return nil
			}
			if e := publish(t.Context(), m, r, r.Dir, guard); e == nil || !m.Release.Draft {
				t.Fatal("unexpected publish", e)
			}
		})
	}
}

func TestApprovalSyntaxAndOrigins(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, line := range []string{
		"agent 2.1", "agent 01.2.3", "../agent 1.2.3", "a/b 1.2.3", "-x 1.2.3",
		"agent 1.2.3 --publish", "agent 1.2.3 --yes --plan-id " + id,
		"agent 1.2.3 --publish --plan-id " + id, "agent 1.2.3 --publish --yes --plan-id wrong",
	} {
		if _, e := parse(strings.Fields(line)); e == nil {
			t.Error(line)
		}
	}
	q, e := parse([]string{"agent", "v1.2.3-rc.1", "--publish", "--yes", "--plan-id", id})
	if e != nil || !q.Publish || q.Version != "1.2.3-rc.1" {
		t.Fatal(q, e)
	}
	for _, s := range []string{"git@github.com:Example/Tools.git", "https://github.com/example/tools", "ssh://git@github.com/example/tools.git"} {
		if v, e := repoName(s); e != nil || v != "example/tools" {
			t.Fatal(v, e)
		}
	}
	for _, s := range []string{"https://fake:sample@github.com/example/tools.git", "https://github.com/other/test/extra", "https://example.org/a/b", "https://github.com/a/b\nhttps://github.com/a/b"} {
		if _, e := repoName(s); e == nil {
			t.Error("accepted invalid remote")
		}
	}
}
