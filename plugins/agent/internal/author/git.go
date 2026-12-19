package author

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/codec"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
)

type Publication struct {
	Destination string   `json:"destination"`
	Branch      string   `json:"branch"`
	Head        string   `json:"commit"`
	Base        string   `json:"remote_commit"`
	Files       []string `json:"-"`
}

// Git publishes only an existing, clean, single-parent item commit to the
// checked-out default branch. Repository creation, staging and tagging are
// deliberately separate operations.
type Git struct{}
type repository struct{ root, bin string }

var gitID = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var remoteAddress = regexp.MustCompile(`^((ssh://(git@)?|https://)[A-Za-z0-9][A-Za-z0-9._-]*(:[0-9]+)?/|git@[A-Za-z0-9][A-Za-z0-9._-]*:)[A-Za-z0-9._/-]+$`)
var branchName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./-]{0,127}$`)
var ErrWorktree = errors.New("expected a clean content market at the Git repository root")
var ErrDestination = errors.New("expected a single origin URL and its checked-out default branch")
var ErrScope = errors.New("publish only one existing commit containing changes to the named item")
var ErrGit = errors.New("could not verify the local repository or origin")
var ErrUnconfirmed = errors.New("publication unconfirmed. Review the remote branch before retrying")
var ErrVersionRequired = errors.New("increment the item's version before publishing")

func openRepo(root string) (repository, error) {
	bin, err := exec.LookPath("git")
	if err != nil || !filepath.IsAbs(bin) {
		return repository{}, ErrGit
	}
	return repository{root, bin}, nil
}

type bounded struct {
	buf  bytes.Buffer
	full bool
}

func (b *bounded) Write(data []byte) (int, error) {
	if len(data) > 8<<20-b.buf.Len() {
		b.full = true
		return 0, ErrGit
	}
	return b.buf.Write(data)
}

// Use the author's existing Git authentication. Never print remote output
// or change credentials. Restrict writes to the selected repository and ref.
func (g repository) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	options := []string{"--no-pager", "--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "submodule.recurse=false", "-c", "push.followTags=false", "-c", "http.followRedirects=false"}
	cmd := exec.CommandContext(ctx, g.bin, append(options, args...)...)
	cmd.Dir = g.root
	cmd.Env = []string{"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_ALLOW_PROTOCOL=file:https:ssh", "GIT_SSH_COMMAND=ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ForwardAgent=no -o ClearAllForwardings=yes -o ConnectTimeout=8", "LC_ALL=C", "DK_CALL_PATH=agent"}
	for _, key := range []string{"HOME", "PATH", "TMPDIR", "SSH_AUTH_SOCK", "USER", "LOGNAME", "XDG_CONFIG_HOME", "SSL_CERT_DIR", "SSL_CERT_FILE"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	var out bounded
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 2 * time.Second
	if e := cmd.Run(); e != nil || out.full {
		return nil, ErrGit
	}
	return out.buf.Bytes(), nil
}
func (g repository) line(ctx context.Context, args ...string) string {
	b, e := g.run(ctx, args...)
	if e != nil {
		return ""
	}
	return strings.TrimSuffix(string(b), "\n")
}

func (g repository) head(ctx context.Context) (Publication, error) {
	var r Publication
	if g.line(ctx, "rev-parse", "--show-toplevel") != g.root {
		return r, ErrWorktree
	}
	status, e := g.run(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if e != nil || len(status) != 0 {
		return r, ErrWorktree
	}
	r.Branch = g.line(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	r.Head = g.line(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	r.Destination = g.line(ctx, "remote", "get-url", "--push", "--all", "origin")
	if !gitID.MatchString(r.Head) || !branchName.MatchString(r.Branch) || strings.Contains(r.Branch, "..") {
		return r, ErrWorktree
	}
	if !safeDestination(r.Destination) || r.Destination != g.line(ctx, "remote", "get-url", "--all", "origin") {
		return r, ErrDestination
	}
	ref := "refs/heads/" + r.Branch
	output, e := g.run(ctx, "ls-remote", "--symref", "--", "origin", "HEAD", ref)
	if e != nil {
		return r, ErrGit
	}
	prefix := "ref: " + ref + "\tHEAD\n"
	if !bytes.HasPrefix(output, []byte(prefix)) {
		return r, ErrDestination
	}
	var head string
	for _, l := range strings.Split(string(output), "\n") {
		sha, name, _ := strings.Cut(l, "\t")
		if name == "HEAD" && gitID.MatchString(sha) {
			head = sha
		}
		if name == ref {
			r.Base = sha
		}
	}
	if head == "" || head != r.Base {
		return r, ErrDestination
	}
	return r, nil
}

func safeDestination(dest string) bool {
	if !items.SingleLine(dest, 2048) || dest == "/" {
		return false
	}
	if filepath.IsAbs(dest) {
		return filepath.Clean(dest) == dest
	}
	return remoteAddress.MatchString(dest) && !strings.Contains(dest, "..")
}

func (Git) Review(ctx context.Context, root, key string, item items.Item) (Publication, error) {
	var empty Publication
	g, e := openRepo(root)
	if e != nil {
		return empty, e
	}
	p, e := g.head(ctx)
	if e != nil {
		return empty, e
	}
	if p.Head == p.Base {
		return p, nil
	}
	if g.line(ctx, "rev-list", "--parents", "-n", "1", p.Head) != p.Head+" "+p.Base {
		return empty, ErrScope
	}
	kind, _, dir, e := items.Split(key)
	if e != nil {
		return empty, e
	}
	changed, e := g.run(ctx, "diff-tree", "--no-commit-id", "--no-renames", "--name-only", "-r", "-z", p.Base, p.Head)
	if e != nil || len(changed) == 0 {
		return empty, ErrScope
	}
	for _, file := range strings.Split(strings.TrimSuffix(string(changed), "\x00"), "\x00") {
		if !strings.HasPrefix(file, dir+"/") || !items.SingleLine(file, 512) {
			return empty, ErrScope
		}
		p.Files = append(p.Files, file)
	}
	manifest := dir + "/" + kind + ".json"
	before, e := g.run(ctx, "ls-tree", p.Base, "--", manifest)
	if e != nil {
		return empty, ErrGit
	}
	if len(before) > 0 {
		prev, e := g.run(ctx, "cat-file", "blob", p.Base+":"+manifest)
		var m items.Manifest
		if e != nil || codec.Decode(prev, &m) != nil || m.ID != item.ID || !items.Version(m.Version) || semver.Compare("v"+strings.TrimPrefix(item.Version, "v"), "v"+strings.TrimPrefix(m.Version, "v")) <= 0 {
			return empty, ErrVersionRequired
		}
	}
	// Use committed bytes, including the exact manifest whitespace. Git
	// filters or ignored local files cannot silently change the reviewed item.
	files, e := g.run(ctx, "ls-tree", "-rlz", "--full-tree", p.Head)
	if e != nil {
		return empty, ErrGit
	}
	var catalog marketTree
	tree := storage.Tree{}
	header := false
	remaining := 8 << 20
	for _, entry := range strings.Split(strings.TrimSuffix(string(files), "\x00"), "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 || fields[0] != "100644" || fields[1] != "blob" || !gitID.MatchString(fields[2]) {
			return empty, ErrWorktree
		}
		size, e := strconv.ParseInt(fields[3], 10, 64)
		if e != nil || catalog.add(name, size) != nil {
			return empty, ErrWorktree
		}
		if name == "agent-market.json" {
			header = true
		}
		rel, ok := strings.CutPrefix(name, dir+"/")
		if !ok {
			continue
		}
		content, e := g.run(ctx, "cat-file", "blob", p.Head+":"+name)
		if e != nil || len(content) > remaining || len(tree) >= 256 {
			return empty, ErrWorktree
		}
		tree[rel] = content
		remaining -= len(content)
	}
	if !header || tree.Digest() != item.Content {
		return empty, ErrWorktree
	}
	return p, nil
}

func (Git) Send(ctx context.Context, root string, p Publication) error {
	g, e := openRepo(root)
	if e != nil {
		return e
	}
	now, e := g.head(ctx)
	if e != nil || now.Head != p.Head || now.Branch != p.Branch || now.Base != p.Base || now.Destination != p.Destination || p.Base == p.Head || g.line(ctx, "rev-list", "--parents", "-n", "1", p.Head) != p.Head+" "+p.Base {
		return ErrChanged
	}
	// The approved commit's only parent is the remote tip. The lease also
	// rejects a deleted or rewound branch, unlike a plain fast-forward check.
	ref := "refs/heads/" + p.Branch
	_, e = g.run(ctx, "push", "--porcelain", "--no-follow-tags", "--recurse-submodules=no", "--force-with-lease="+ref+":"+p.Base, "--", p.Destination, p.Head+":"+ref)
	if e != nil {
		return ErrUnconfirmed
	}
	after, e := g.head(ctx)
	if e != nil || after.Base != p.Head || after.Destination != p.Destination {
		return ErrUnconfirmed
	}
	return nil
}
