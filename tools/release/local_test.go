package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLocalRequiredPeers(t *testing.T) {
	// release.sh supplies a physical checkout path via pwd -P.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	put := func(id, edges string) {
		t.Helper()
		dir := filepath.Join(root, "plugins", id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		template := fmt.Sprintf(`{"id":%q,"description":"test","requires_plugins":%s}`, id, edges)
		if err := os.WriteFile(filepath.Join(dir, "release.json"), []byte(template), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const edge = `{"id":"leaf","from":"self","min":"0.1.0","before":"1.0.0"}`
	put("root", `[{"id":"peer","from":"self","exact":"1.0.0"},`+edge+`,{"id":"external","from":"marketplace","exact":"1.0.0"},{"id":"extra","from":"self","optional":true,"exact":"2.0.0"}]`)
	put("peer", "["+edge+"]")
	put("leaf", "[]")
	var built []string
	fake := func(_ context.Context, job buildTarget) error {
		if job.Declaration {
			return writeRegistration(job, fmt.Sprintf(`{"id":%q,"capabilities":{"commands":{"version":1,"actions":{"read":"read"}}}}`, job.ID))
		}
		built = append(built, job.ID)
		return os.WriteFile(job.Output, []byte(job.ID+" "+job.Version), 0700)
	}
	list, err := localPrograms(t.Context(), root, out, "root", "linux-arm64", fake)
	if err != nil || !reflect.DeepEqual(built, []string{"root", "peer", "leaf"}) || len(list) != 3 {
		t.Fatal(built, err)
	}
	var doc struct {
		Deps []struct {
			ID, From, Exact, Min, Before string
			Optional                     bool
		} `json:"requires_plugins"`
	}
	if e := json.Unmarshal(list[0], &doc); e != nil {
		t.Fatal(e)
	}
	if len(doc.Deps) != 4 || doc.Deps[0].Exact != devVersion || doc.Deps[1].Exact != devVersion || doc.Deps[1].Min != "" || doc.Deps[1].Before != "" ||
		doc.Deps[2].From != "marketplace" || doc.Deps[2].Exact != "1.0.0" || !doc.Deps[3].Optional || doc.Deps[3].Exact != "2.0.0" {
		t.Fatal(doc)
	}
	put("extra", "["+edge+"]")
	built = nil
	withExtra, err := localPrograms(t.Context(), root, out, "root", "linux-arm64", fake, "extra")
	if err != nil || !reflect.DeepEqual(built, []string{"root", "peer", "leaf", "extra"}) || len(withExtra) != 4 ||
		json.Unmarshal(withExtra[0], &doc) != nil || !doc.Deps[3].Optional || doc.Deps[3].Exact != devVersion {
		t.Fatal(built, doc, err)
	}
	for _, bad := range [][]string{{"extra", "extra"}, {""}, {"../extra"}, {"leaf"}, {"external"}, {"unknown"}} {
		if _, err := localPrograms(t.Context(), root, out, "root", "linux-arm64", fake, bad...); err == nil {
			t.Fatal("unexpected optional selection", bad)
		}
	}
	// Publication uses the unmodified range even after a local build.
	_, raw, e := build(t.Context(), root, out, spec{ID: "peer", Version: "1.0.0", Repo: "example/catalog", Tag: "peer-v1.0.0"}, []string{"linux-arm64"}, fake)
	if e != nil || !strings.Contains(string(raw), edge) || strings.Contains(string(raw), devVersion) {
		t.Fatal(string(raw), e)
	}
	for _, bad := range []string{"root", "../outside", "absent"} {
		put("leaf", fmt.Sprintf(`[{"id":%q,"from":"self","exact":"1.0.0"}]`, bad))
		if _, e = localPrograms(t.Context(), root, out, "root", "linux-arm64", fake); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}
