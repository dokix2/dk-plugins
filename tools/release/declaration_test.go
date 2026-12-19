package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeRegistration(job buildTarget, data string) error {
	if !job.Declaration || job.Platform != runtime.GOOS+"-"+runtime.GOARCH || strings.Contains(data, "'") {
		return fmt.Errorf("unexpected host build")
	}
	script := `#!/bin/sh
set -eu
test "$HOME" = "$TMPDIR"
test "$PWD" = "$HOME"
test -z "${TEST_PRIVATE-}${DK_EXECUTABLE-}${DK_CALL_PATH-}${DK_CALL_RELEASE-}"
printf '%s\n' '` + data + "'\n"
	return os.WriteFile(job.Output, []byte(script), 0700)
}

func TestSourceRegistration(t *testing.T) {
	t.Setenv("TEST_PRIVATE", "sentinel")
	source := t.TempDir()
	alias := filepath.Join(t.TempDir(), "aliased-temp")
	if err := os.Symlink(t.TempDir(), alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", alias)
	s := spec{ID: "notes", Version: "1.0.0"}
	file := filepath.Join(source, "release.json")
	put := func(data string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const meta = `{"id":"notes","description":"demo","requires_plugins":[]}`
	const mixed = `{"id":"notes","capabilities":{"commands":{"version":1,"actions":{"save":"review"}},"management":{"version":1}}}`
	emitted := mixed
	var helper string
	fake := func(_ context.Context, job buildTarget) error {
		helper = job.Output
		return writeRegistration(job, emitted)
	}
	for _, extra := range []string{`"schema":4`, `"protocol":1`, `"capabilities":{}`, `"id":"notes"`, `"Id":"notes"`, `"version":"2.0.0"`, `"keywords":null`, `"requires":[{"tool":"go","tool":"git"}]`} {
		put(strings.TrimSuffix(meta, "}") + "," + extra + "}")
		if _, e := loadTemplate(t.Context(), source, s, fake); e == nil || helper != "" {
			t.Fatal("accepted ambiguous metadata", extra, e)
		}
	}
	put(meta)
	for _, bad := range []string{"", mixed + mixed, strings.Replace(mixed, "notes", "wrong", 1),
		strings.Replace(mixed, "save", "install", 1), strings.Replace(mixed, "review", "unknown", 1),
		strings.Repeat(" ", 1<<16) + mixed, `{"id":"notes","capabilities":{"management":{"version":1}}}`} {
		emitted = bad
		if _, e := loadTemplate(t.Context(), source, s, fake); e == nil {
			t.Fatal("accepted invalid registration", len(bad))
		}
		if _, e := os.Stat(helper); !os.IsNotExist(e) {
			t.Fatal("temporary binary retained", e)
		}
	}
	emitted = mixed
	tpl, err := loadTemplate(t.Context(), source, s, fake)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(helper); !os.IsNotExist(e) {
		t.Fatal("temporary binary retained", e)
	}
	raw, err := tpl.manifest(s, []asset{{Platform: "linux-arm64", Name: "dk-notes", SHA256: strings.Repeat("1", 64)}})
	var got struct {
		Schema, Protocol int
		releaseTemplate
	}
	if err != nil || json.Unmarshal(raw, &got) != nil || got.Schema != 4 || got.Protocol != 1 || got.ID != "notes" ||
		got.Capabilities.Management == nil || got.Capabilities.Management.Version != 1 || got.Capabilities.Commands.Actions["save"] != "review" {
		t.Fatal(err, string(raw))
	}
}
