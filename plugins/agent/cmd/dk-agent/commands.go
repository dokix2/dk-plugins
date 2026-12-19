package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/author"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
)

type directory struct {
	Dir string `json:"dir"`
}
type publication struct {
	directory
	Item string `json:"item"`
}
type versionChange struct {
	publication
	Bump string `json:"bump"`
}

// A remote caller must choose a work tree on the executing machine. It
// cannot inherit the host's working directory or send native approval flags.
func commands(ctx context.Context, publisher author.Publisher) cmd.Routes {
	prepare := func(q author.Request) (author.Plan, error) {
		if !filepath.IsAbs(q.Directory) || filepath.Clean(q.Directory) == "/" || strings.ContainsRune(q.Directory, 0) {
			return author.Plan{}, fault.Invalid
		}
		return author.Prepare(ctx, q, publisher)
	}
	change := func(q author.Request) cmd.Proposal {
		plan, err := prepare(q)
		if err != nil {
			return cmd.Reject(failure(err))
		}
		return cmd.Propose(plan, func() cmd.Outcome {
			result, err := plan.Apply(ctx)
			if err != nil {
				return failure(err)
			}
			return cmd.OK(result)
		})
	}
	return cmd.Routes{
		"help":           cmd.Query(func(struct{}) cmd.Outcome { return cmd.OK(map[string]string{"usage": help}) }),
		"plugin.version": cmd.Query(func(struct{}) cmd.Outcome { return cmd.OK(map[string]string{"version": version}) }),
		"validate": cmd.Query(func(in directory) cmd.Outcome {
			plan, err := prepare(author.Request{Action: "validate", Directory: in.Dir})
			if err != nil {
				return failure(err)
			}
			return cmd.OK(plan.Report)
		}),
		"version": cmd.Change(func(in versionChange) cmd.Proposal {
			return change(author.Request{Action: "version", Directory: in.Dir, Item: in.Item, Bump: in.Bump})
		}),
		"publish": cmd.Change(func(in publication) cmd.Proposal {
			return change(author.Request{Action: "publish", Directory: in.Dir, Item: in.Item})
		}),
	}
}

// No process output, destination credentials or raw filesystem errors are
// included in structured failures. A lost push result is never a safe retry.
func failure(err error) cmd.Outcome {
	switch {
	case errors.Is(err, author.ErrUnconfirmed):
		return cmd.Outcome{State: "unknown", ExitCode: 1, Error: &cmd.Problem{Code: "publication_unconfirmed", Message: author.ErrUnconfirmed.Error()}}
	case errors.Is(err, author.ErrChanged):
		return cmd.Fail("plan_changed", author.ErrChanged.Error())
	case errors.Is(err, author.ErrBump), errors.Is(err, fault.Invalid):
		return cmd.Fail("invalid_input", "Check the item, directory and requested version.")
	case errors.Is(err, author.ErrWorktree):
		return cmd.Fail("invalid_worktree", author.ErrWorktree.Error())
	case errors.Is(err, author.ErrDestination):
		return cmd.Fail("invalid_destination", author.ErrDestination.Error())
	case errors.Is(err, author.ErrScope):
		return cmd.Fail("invalid_scope", author.ErrScope.Error())
	case errors.Is(err, author.ErrVersionRequired):
		return cmd.Fail("version_required", author.ErrVersionRequired.Error())
	case errors.Is(err, author.ErrGit):
		return cmd.Fail("git_unavailable", author.ErrGit.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return cmd.Fail("interrupted", "The operation was interrupted.")
	}
	var code fault.Code
	if errors.As(err, &code) {
		return cmd.Fail(string(code), "Check the selected content marketplace and item.")
	}
	return cmd.Fail("local_io", "Could not read or update the selected work tree.")
}
