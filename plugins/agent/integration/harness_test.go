// Package integration exercises the published process boundary. No tests
// import the dk implementation, access user profiles or contact a host.
package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type object = map[string]any

const remoteSource = "ssh://git@fixtures.invalid/items"
const fakeGit = `#!/bin/sh
set -eu
root=$(dirname "$HOME")
export GIT_ALLOW_PROTOCOL=file
case "$*" in *fixtures.invalid*) echo fetch >> "$HOME/network" ;; esac
if [ -f "$HOME/offline" ]; then
  case "$*" in *fixtures.invalid*) exit 1 ;; esac
fi
exec /usr/bin/git -c "url.$root/items.insteadOf=ssh://git@fixtures.invalid/items" "$@"
`
const fakeMise = `#!/bin/sh
set -eu
if [ "$1" = --version ]; then echo '2026.12.9'; exit; fi
[ "$1 $2 $3 $4" = 'bootstrap remote exec --host' ] || exit 65
root=$(dirname "$HOME")
case "$5" in alpha|beta|gamma) target="$5" ;; *) exit 66 ;; esac
echo "$target" >> "$root/calls"
while [ "$1" != "--" ]; do shift; done
shift
[ "$1" = /bin/sh ] && [ "$2" = -c ] && [ "$4" = dk-remote ] && [ "$5" = connect ] && [ "$#" -eq 5 ] || exit 67
if [ -f "$root/$target/wrong" ]; then target=alpha; fi
export HOME="$root/$target"
if [ -f "$HOME/disconnected" ]; then echo 'Connection timed out' >&2; exit 255; fi
export PATH="$HOME/bin:/usr/bin:/bin"
msg=$(cat)
case "$msg" in
  *fixtures.invalid*|*content_sha256*|*runtimes*|*launch*|*repository*) exit 68 ;;
  *resource.apply*)
    echo "$target" >> "$root/attempts"
    if [ -f "$HOME/drop-request" ]; then
        echo 'Connection timed out' >&2
        exit 255
    fi
    if [ -f "$HOME/lose-reply" ]; then
        printf '%s\n' "$msg" | "$@" >/dev/null
        echo 'Connection timed out' >&2
        exit 255
    fi
    ;;
  *resource.plan*) ;;
  *) exit 69 ;;
esac
printf '%s\n' "$msg" | "$@"
`

type machine struct {
	t               *testing.T
	host, home, bin string
}

func write(t *testing.T, path, s string, mode os.FileMode) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(s), mode); e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func absent(t *testing.T, p string) {
	t.Helper()
	if _, e := os.Lstat(p); !os.IsNotExist(e) {
		t.Fatalf("unexpected file %s (%v)", p, e)
	}
}
func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func decode(t *testing.T, b string) object {
	t.Helper()
	var result object
	if e := json.Unmarshal([]byte(b), &result); e != nil {
		t.Fatal(e, b)
	}
	return result
}
func (m machine) file(p string) string { return filepath.Join(m.home, p) }
func (m machine) put(p, s string)      { m.t.Helper(); write(m.t, m.file(p), s, 0600) }
func (m machine) read(p string) string { m.t.Helper(); return read(m.t, m.file(p)) }
func (m machine) command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, m.bin, args...)
	c.Dir = m.home
	c.Env = []string{"HOME=" + m.home, "PATH=" + m.file("bin") + ":/usr/bin:/bin", "TMPDIR=" + m.file("tmp"), "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0"}
	return c
}
func (m machine) exec(input string, args ...string) (string, string, int) {
	m.t.Helper()
	ctx, cancel := context.WithTimeout(m.t.Context(), 30*time.Second)
	defer cancel()
	c := m.command(ctx, args...)
	var out, stderr bytes.Buffer
	c.Stdin = strings.NewReader(input)
	c.Stdout = &out
	c.Stderr = &stderr
	err := c.Run()
	if ctx.Err() != nil {
		m.t.Fatal(ctx.Err(), args)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		m.t.Fatal(err)
	}
	return out.String(), stderr.String(), c.ProcessState.ExitCode()
}
func (m machine) run(args ...string) string {
	m.t.Helper()
	b, err, status := m.exec("", args...)
	if status != 0 {
		m.t.Fatal(m.host, args, status, err, b)
	}
	return b
}
func (m machine) json(args ...string) object {
	m.t.Helper()
	return decode(m.t, m.run(append(args, "--json")...))
}
func (m machine) reject(reason string, args ...string) {
	m.t.Helper()
	b, err, status := m.exec("", args...)
	if status == 0 || !strings.Contains(b+err, reason) {
		m.t.Fatal(m.host, args, status, "expected", reason, b, err)
	}
}
func (m machine) apply(args ...string) object {
	m.t.Helper()
	r := m.json(args...)
	id, ok := r["plan_id"].(string)
	if !ok || len(id) != 64 {
		m.t.Fatal("missing plan", r)
	}
	result := m.json(append(args, "--yes", "--plan-id", id)...)
	if result["state"] != "ok" && result["applied"] != true {
		m.t.Fatal(args, result)
	}
	return result
}
func (m machine) rpc(name string, input object) object {
	m.t.Helper()
	data := toJSON(m.t, object{"jsonrpc": "2.0", "id": "test", "method": name, "params": input})
	raw := m.run("connect", "--request", data)
	r := decode(m.t, raw)
	v, ok := r["result"].(object)
	if !ok || r["id"] != "test" {
		m.t.Fatal(name, r)
	}
	return v
}
func (m machine) parity(method string, input object, args ...string) object {
	m.t.Helper()
	a := m.json(args...)
	b := m.rpc(method, input)
	if !reflect.DeepEqual(a, b) {
		m.t.Fatal("CLI/RPC disagreement", method, a, b)
	}
	return a
}
func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	c := exec.CommandContext(t.Context(), "/usr/bin/git", append([]string{"-c", "user.name=Tests", "-c", "user.email=tests@example.invalid", "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
	c.Dir = root
	c.Env = []string{"HOME=" + root, "PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0"}
	b, e := c.CombinedOutput()
	if e != nil {
		t.Fatal(args, e, string(b))
	}
	return strings.TrimSpace(string(b))
}
func commit(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "--all")
	git(t, dir, "commit", "-qm", "fixture")
}

type lab struct{ root, dk, real, plugins, manifest string }

func compile(t *testing.T, dir, pkg, dest string, flags ...string) {
	t.Helper()
	args := []string{"build", "-mod=readonly", "-buildvcs=false", "-o", dest}
	args = append(args, flags...)
	cmd := exec.CommandContext(t.Context(), "go", append(args, pkg)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "GOPROXY=off")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(pkg, e, string(b))
	}
}

func build(t *testing.T) lab {
	t.Helper()
	core := os.Getenv("DK_CORE_ROOT")
	if !filepath.IsAbs(core) {
		t.Skip("set DK_CORE_ROOT to an adjacent dk source checkout for process tests")
	}
	agent, e := filepath.Abs("..")
	if e != nil {
		t.Fatal(e)
	}
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	program := filepath.Join(root, "built")
	f := lab{root: root, dk: filepath.Join(root, "dk"), real: filepath.Join(root, "real-dk"),
		plugins: filepath.Join(program, "dk-agent"), manifest: filepath.Join(program, "plugin.json")}
	compile(t, core, "./testdata/isolated", f.dk)
	compile(t, core, "./cmd/dk", f.real)
	repo := filepath.Clean(filepath.Join(agent, "../.."))
	for _, contract := range []string{"resourcev1", "commandv1"} {
		if read(t, filepath.Join(repo, "sdk", contract, "contract.go")) != read(t, filepath.Join(core, "protocol", contract, "contract.go")) {
			t.Fatal("protocol bindings differ", contract)
		}
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(repo, "build-local.sh"), program, "agent")
	cmd.Dir = repo
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	m := decode(t, read(t, f.manifest))
	if m["schema"] != float64(4) || m["id"] != "agent" || m["capabilities"].(object)["management"].(object)["version"] != float64(1) {
		t.Fatal("expected generated combined registration", m)
	}
	return f
}

func (f lab) setup(t *testing.T, host string, remote bool) machine {
	t.Helper()
	m := machine{t, host, filepath.Join(f.root, host), f.real}
	if remote {
		m.bin = f.dk
	}
	m.put(".dk-integration-test", "isolated\n")
	if e := os.MkdirAll(m.file("tmp"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.MkdirAll(m.file(".local/bin"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(m.bin, m.file(".local/bin/dk")); e != nil {
		t.Fatal(e)
	}
	for name, code := range map[string]string{
		"git": fakeGit, "mise": fakeMise, "ssh": "#!/bin/sh\nexit 90\n",
		"claude": "#!/bin/sh\nexit 91\n", "codex": "#!/bin/sh\nexit 92\n", "agy": "#!/bin/sh\nexit 93\n",
		"search-server": "#!/bin/sh\nprintf '%s\\n' \"$*\"\ncat\nexit 9\n",
	} {
		write(t, m.file("bin/"+name), code, 0700)
	}
	binary := read(t, f.plugins)
	commands := m.file("programs")
	artifact := func(id, code string) object {
		name := "dk-" + id
		write(t, filepath.Join(commands, name), code, 0700)
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(code)))
		return object{runtime.GOOS + "-" + runtime.GOARCH: object{"source": name, "sha256": hash}}
	}
	agent := decode(t, read(t, f.manifest))
	agent["platforms"] = artifact("agent", binary)
	provider := "#!/bin/sh\nprintf '%s\\n' \"$*\"\ncat\nexit 7\n"
	wiki := object{"schema": 1, "id": "wiki", "version": "1.8.0", "protocol": 1, "description": "Example", "platforms": artifact("wiki", provider)}
	index := object{"schema": 4, "name": "Programs", "plugins": []any{agent, wiki}}
	write(t, filepath.Join(commands, "marketplace.json"), toJSON(t, index), 0600)
	m.apply("marketplace", "add", "personal", commands)
	m.apply("plugin", "install", "personal/agent")
	return m
}
