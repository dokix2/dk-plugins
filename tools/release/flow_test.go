package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Only the argument boundary is simulated. Git, both compilers and all
// manifest checks use the real executables against disposable inputs.
const fakeGH = `#!/bin/sh
set -eu
cd "$DK_MOCK"
printf '%s %s\n' "$1" "$2" >> calls
case "$*" in
  "api repos/example/plugins --jq "*)
    printf 'example/plugins\tmain\t%s\tfalse\ttrue\n' "$DK_PRIVATE" ;;
  "api repos/example/plugins/commits/main --jq .sha")
    cat head ;;
  "api repos/example/plugins/git/matching-refs/tags/demo-v1.1.0 --jq "*)
    if test -e live; then cat head; fi ;;
  "api --paginate repos/example/plugins/releases?per_page=100 --jq "*)
    if ! test -e draft; then exit 0; fi
    draft=true; if test -e live; then draft=false; fi
    printf '{"id":14,"tag_name":"demo-v1.1.0","target_commitish":"%s","draft":%s,"body":"%s","assets":[' "$(cat head)" "$draft" "$(cat draft)"
    sep=
    for f in assets/*; do
      test -f "$f" || continue
      printf '%s' "$sep"; cat "$f"; sep=,
    done
    echo ']}' ;;
  "release create demo-v1.1.0 --repo github.com/example/plugins --draft --target "*" --title demo-v1.1.0 --notes "*)
    test "$8" = "$(cat head)" && test ! -f draft || exit 11
    shift 11
    printf '%s' "$1" > draft ;;
  "release upload demo-v1.1.0 "*" --repo github.com/example/plugins")
    name=$(basename "$4")
    test ! -e "assets/$name" && test ! -e live || exit 12
    cmp "$4" "expected/$name"
    cp "expected/$name.json" "assets/$name" ;;
  "api --method PATCH repos/example/plugins/releases/14 -F draft=false -f make_latest=false --silent")
    test ! -f live && test -f draft || exit 13
    touch live ;;
  *) exit 10 ;;
esac
`

func TestReleaseFlow(t *testing.T) {
	t.Run("private", func(t *testing.T) { checkFlow(t, false) })
	t.Run("public with committed index", func(t *testing.T) { checkFlow(t, true) })
}
func checkFlow(t *testing.T, public bool) {
	if os.Getenv("DK_RELEASE_DK") == "" {
		t.Skip("use verify-local.sh to build the dk validator")
	}
	base, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(base, "checkout with spaces")
	put := func(path, data string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	gh := filepath.Join(base, "bin/gh")
	put(gh, fakeGH)
	if e := os.Chmod(gh, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", filepath.Dir(gh)+":"+os.Getenv("PATH"))
	t.Setenv("DK_MOCK", base)
	t.Setenv("DK_PRIVATE", "false")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "SSH_AUTH_SOCK"} {
		t.Setenv(k, "")
	}
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(root, ".git", "index"))
	if testGh, e := exec.LookPath("gh"); e != nil || testGh != gh {
		t.Fatal("expected gh test double")
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgSign=false"}, args...)...)
		cmd.Dir = root
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(out), e)
		}
		return strings.TrimSpace(string(out))
	}
	market := filepath.Join(root, "marketplace.json")
	peer := `{"schema":1,"id":"other","version":"5.2.0","protocol":1,"description":"Peer","platforms":{"linux-arm64":{"source":"https://example.org/asset","sha256":"` + strings.Repeat("1", 64) + `"}}}`
	old := strings.ReplaceAll(peer, `"other"`, `"demo"`)
	old = strings.ReplaceAll(old, "5.2.0", "1.0.0")
	original := `{"schema":3,"name":"Demo","plugins":[` + peer + "," + old + "]}"
	put(market, original)
	put(filepath.Join(root, "LICENSE"), "Fixture license")
	put(filepath.Join(root, "THIRD_PARTY_NOTICES"), "Fixture notices")
	put(filepath.Join(root, ".gitignore"), "/.releases/\n")
	dir := filepath.Join(root, "plugins/demo")
	sdk, err := filepath.Abs("../../sdk")
	if err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(dir, "go.mod"), fmt.Sprintf("module demo\n\ngo 1.26.0\n\nrequire github.com/dokix2/dk-plugins/sdk v0.0.0\nreplace github.com/dokix2/dk-plugins/sdk => %q\n", sdk))
	put(filepath.Join(dir, "cmd/dk-demo/main.go"), `package main
import ("fmt";"io";"os";sdk "github.com/dokix2/dk-plugins/sdk";cmd "github.com/dokix2/dk-plugins/sdk/commandv1")
var version string
func main(){
	p:=sdk.Plugin{Name:"demo", Commands:cmd.Routes{"version":cmd.Query(func(struct{})cmd.Outcome{return cmd.OK(map[string]string{"version":version})})},
		Terminal:func(_ []string,_ io.Reader,out,_ io.Writer)int{fmt.Fprint(out,version);return 0}}
	os.Exit(sdk.Run(p,os.Args[1:],os.Stdin,os.Stdout,os.Stderr))
}
`)
	put(filepath.Join(dir, "release.json"), `{"id":"demo","description":"Portable demo","requires_plugins":[]}`)
	// The local development path needs neither a Git origin nor a dk install.
	var output bytes.Buffer
	local := filepath.Join(base, "local output")
	args := []string{root, "--local", "demo", local}
	if err := run(t.Context(), args, &output); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(local, "marketplace.json")
	first := read(path)
	if strings.TrimSpace(output.String()) != path || !strings.Contains(first, `"source": "dk-demo"`) || !strings.Contains(first, "0.0.0-dev") {
		t.Fatal("invalid local output", output.String(), first)
	}
	if err := run(t.Context(), args, &output); err == nil || read(path) != first {
		t.Fatal("local build overwrote its predecessor")
	}
	incomplete := filepath.Join(base, "failed output")
	if err := localBuild(t.Context(), root, "missing", incomplete); err == nil {
		t.Fatal("built missing plugin")
	}
	if _, err := os.Lstat(incomplete); !os.IsNotExist(err) {
		t.Fatal("left an incomplete local marketplace")
	}
	git("init", "--template=", "-q", "-b", "main")
	git("remote", "add", "origin", "https://github.com/example/plugins.git")
	git("add", "--all")
	git("commit", "-qm", "fixtures")
	head := git("rev-parse", "HEAD")
	put(filepath.Join(base, "head"), head)
	if e := os.Mkdir(filepath.Join(base, "assets"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"0.9.0", "1.0.0", "1.0.0+rebuilt"} {
		if _, e := release(t.Context(), root, request{ID: "demo", Version: v}); e == nil || !strings.Contains(e.Error(), "newer") {
			t.Fatal(v, e)
		}
	}
	q := request{ID: "demo", Version: "1.1.0", Public: public}
	if public {
		// Generate the catalog before publishing the snapshot. Publication must
		// leave exactly the index the user saw when reviewing the source.
		trial, e := release(t.Context(), root, q)
		if e != nil {
			t.Fatal(e)
		}
		q.Indexed = true
		if _, e = release(t.Context(), root, q); e == nil {
			t.Fatal("accepted a different version")
		}
		original = read(filepath.Join(trial.Dir, "marketplace.json"))
		put(market, strings.Replace(original, "Portable demo", "Unreviewed build", 1))
		if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "differs") {
			t.Fatal("accepted changed index", e)
		}
		put(market, original)
		git("add", "marketplace.json")
		git("commit", "-qm", "Review public index")
		head = git("rev-parse", "HEAD")
		put(filepath.Join(base, "head"), head)
		t.Setenv("DK_PRIVATE", "true")
	}
	previous := "1.0.0"
	if public {
		previous = "1.1.0"
	}
	a, e := release(t.Context(), root, q)
	if e != nil {
		t.Fatal(e)
	}
	output.Reset()
	previewArgs := []string{root, "demo", "v1.1.0", "--json"}
	expectedBundles := 1
	if public {
		previewArgs = append(previewArgs, "--public", "--indexed")
		expectedBundles++
	}
	if e = run(t.Context(), previewArgs, &output); e != nil {
		t.Fatal(e)
	}
	var b report
	if e = json.Unmarshal(output.Bytes(), &b); e != nil || a.PlanID != b.PlanID || a.Dir != b.Dir || !a.Clean || len(a.Plan.Assets) != 7 || a.Plan.Previous != previous || a.Plan.Public != public || a.Plan.Indexed != public || read(market) != original {
		t.Fatal("preview changed", e)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".releases")); err != nil || len(entries) != expectedBundles {
		t.Fatal("expected reusable review bundles", entries, err)
	}
	if read(filepath.Join(a.Dir, "LICENSE")) != "Fixture license" || read(filepath.Join(a.Dir, "THIRD_PARTY_NOTICES")) != "Fixture notices" {
		t.Fatal("distribution notices differ")
	}
	sums := read(filepath.Join(a.Dir, "SHA256SUMS"))
	for _, f := range a.Plan.Assets {
		if f.Name != "SHA256SUMS" && !strings.Contains(sums, f.SHA256+"  "+f.Name+"\n") {
			t.Fatal("missing checksum for", f.Name)
		}
		src := filepath.Join(a.Dir, f.Name)
		data := read(src)
		if digest([]byte(data)) != f.SHA256 || int64(len(data)) != f.Size {
			t.Fatal("mismatch", f.Name)
		}
		if f.Platform == runtime.GOOS+"-"+runtime.GOARCH {
			out, e := exec.CommandContext(t.Context(), src, "--version").Output()
			if e != nil || string(out) != q.Version {
				t.Fatal("version", string(out), e)
			}
		}
		dest := filepath.Join(base, "expected", f.Name)
		put(dest, data)
		if e := writeJSON(dest+".json", remoteAsset{f.Name, "uploaded", "sha256:" + f.SHA256, f.Size}); e != nil {
			t.Fatal(e)
		}
	}
	q.Publish = true
	q.Approval = strings.Repeat("a", 64)
	if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "plan changed") {
		t.Fatal("stale approval", e)
	}
	q.Approval = a.PlanID
	put(market, original+"\n")
	if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "clean") || read(market) != original+"\n" {
		t.Fatal("uncommitted user edit", e)
	}
	put(market, original)
	reviewed := filepath.Join(a.Dir, "plugin.json")
	saved := read(reviewed)
	put(reviewed, "tampered")
	if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "bundle changed") {
		t.Fatal("tampered bundle", e)
	}
	put(reviewed, saved)
	if _, e = os.Stat(filepath.Join(base, "calls")); !os.IsNotExist(e) {
		t.Fatal("unexpected gh call")
	}
	if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "private") || read(market) != original {
		t.Fatal("wrong visibility", e)
	}
	t.Setenv("DK_PRIVATE", fmt.Sprint(!public))
	put(filepath.Join(base, "head"), strings.Repeat("0", 40))
	if _, e = release(t.Context(), root, q); e == nil || !strings.Contains(e.Error(), "remote branch") || read(market) != original {
		t.Fatal("wrong remote commit", e)
	}
	put(filepath.Join(base, "head"), head)
	published, e := release(t.Context(), root, q)
	if e != nil {
		t.Fatal(e)
	}
	wantStatus := "M marketplace.json"
	if public {
		wantStatus = ""
	}
	if published.State != "published" || read(market) != read(filepath.Join(a.Dir, "marketplace.json")) || git("rev-parse", "HEAD") != head || git("status", "--porcelain") != wantStatus {
		t.Fatal("unexpected checkout changes")
	}
	var final catalog
	if e = json.Unmarshal([]byte(read(market)), &final); e != nil || len(final.Plugins) != 2 || final.Schema != 4 {
		t.Fatal("lost catalog", e)
	}
	var kept, originalPeer map[string]any
	if json.Unmarshal(final.Plugins[1], &kept) != nil || json.Unmarshal([]byte(peer), &originalPeer) != nil {
		t.Fatal("invalid peer")
	}
	got, _ := json.Marshal(kept)
	want, _ := json.Marshal(originalPeer)
	if string(got) != string(want) {
		t.Fatal("unrelated entry changed")
	}
}
