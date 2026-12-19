// The publisher runs in the developer's checkout, independently of dk and
// of the plugins it packages. No release command commits or pushes changes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/dokix2/dk-plugins/sdk/commandv1"
	"golang.org/x/mod/semver"
)

const usage = `Usage:
  ./release.sh PLUGIN VERSION [--public] [--indexed] [--json]
  ./release.sh PLUGIN VERSION [--public] [--indexed] --publish --yes --plan-id ID [--json]

The default is an offline preview. It builds the four supported platforms,
validates the proposed index with dk and saves a review bundle in .releases/.
Publish from a clean checkout of the default branch. The default destination
is private. Pass --public in both steps to target a public repository.
Use --indexed to require a byte-for-byte match with the committed index.
Otherwise publication updates marketplace.json locally after verifying assets.
No automatic commit, push or installation. See tools/release/README.md.`

type request struct {
	ID, Version, Approval          string
	Publish, JSON, Public, Indexed bool
}

var planRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

func parse(args []string) (request, error) {
	var r request
	if len(args) < 2 || !commandv1.ValidName(args[0]) {
		return r, errors.New(usage)
	}
	r.ID = args[0]
	r.Version = strings.TrimPrefix(args[1], "v")
	v := "v" + r.Version
	base, _, _ := strings.Cut(r.Version, "+")
	base, _, _ = strings.Cut(base, "-")
	if len(args[1]) > 100 || !semver.IsValid(v) || strings.Count(base, ".") != 2 || len(r.ID+"-"+v) > 150 {
		return r, errors.New("supply an exact SemVer and a release tag of at most 150 characters")
	}
	fs := flag.NewFlagSet("release", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var yes bool
	fs.BoolVar(&r.Public, "public", false, "")
	fs.BoolVar(&r.Indexed, "indexed", false, "")
	fs.BoolVar(&r.JSON, "json", false, "")
	fs.BoolVar(&r.Publish, "publish", false, "")
	fs.BoolVar(&yes, "yes", false, "")
	fs.StringVar(&r.Approval, "plan-id", "", "")
	if err := fs.Parse(args[2:]); err != nil || fs.NArg() != 0 {
		return r, errors.New(usage)
	}
	if r.Publish != yes || r.Publish != (r.Approval != "") || r.Publish && !planRE.MatchString(r.Approval) {
		return r, errors.New("publication requires --publish --yes --plan-id ID together; omit all three to preview")
	}
	return r, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) < 2 || args[1] == "-h" || args[1] == "--help" {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	root := args[0]
	if !filepath.IsAbs(root) {
		return errors.New("run ./release.sh from the plugin repository")
	}
	if args[1] == "--local" {
		var optional []string
		if len(args) == 6 && args[4] == "--optional" {
			optional = strings.Split(args[5], ",")
		}
		if (len(args) != 4 && len(optional) == 0) || !commandv1.ValidName(args[2]) || !filepath.IsAbs(args[3]) {
			return errors.New("use ./build-local.sh [NEW_DIRECTORY [PLUGIN [--optional ID,...]]]")
		}
		if err := localBuild(ctx, root, args[2], args[3], optional...); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, filepath.Join(args[3], "marketplace.json"))
		return err
	}
	r, err := parse(args[1:])
	if err != nil {
		return err
	}
	res, err := release(ctx, root, r)
	if err != nil {
		return err
	}
	if r.JSON {
		return json.NewEncoder(out).Encode(res)
	}
	return show(out, res)
}

func show(out io.Writer, res report) error {
	var msg strings.Builder
	p := res.Plan
	fmt.Fprintf(&msg, "%s  %s  %s  commit %s\n", res.State, p.Repo, p.Tag, p.Commit)
	options := ""
	if p.Public {
		options += " --public"
	}
	if p.Indexed {
		options += " --indexed"
	}
	fmt.Fprintf(&msg, "  public: %t  indexed: %t\n", p.Public, p.Indexed)
	previous := p.Previous
	if previous == "" {
		previous = "(new)"
	}
	fmt.Fprintf(&msg, "  %s  %s -> %s\n", p.ID, previous, p.Version)
	for _, a := range p.Assets {
		fmt.Fprintf(&msg, "  %-24s  %s\n", a.Name, a.SHA256)
	}
	fmt.Fprintf(&msg, "  review  %s\n  plan    %s\n", res.Dir, res.PlanID)
	switch res.State {
	case "preview":
		fmt.Fprintln(&msg, "Local preview only. Review plugin.json, marketplace.json and SHA256SUMS.")
		if !res.Clean {
			fmt.Fprintln(&msg, "Uncommitted changes: preview again after committing the reviewed source.")
		} else if p.Branch == "" {
			fmt.Fprintln(&msg, "Detached HEAD: preview again from the default branch.")
		} else {
			fmt.Fprintf(&msg, "To publish this release after approval:\n  ./release.sh %s %s%s --publish --yes --plan-id %s\n", p.ID, p.Version, options, res.PlanID)
		}
	case "published":
		if p.Indexed {
			fmt.Fprintln(&msg, "Verified release against the committed marketplace.json.")
		} else {
			fmt.Fprintln(&msg, "Verified release. Review the local marketplace.json diff before committing and pushing it separately.")
		}
	}
	_, err := io.WriteString(out, msg.String())
	return err
}
