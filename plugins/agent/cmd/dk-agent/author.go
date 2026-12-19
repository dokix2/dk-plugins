package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/author"
)

func work(ctx context.Context, publisher author.Publisher, args []string, out io.Writer) error {
	action := args[0]
	q := author.Request{Action: action}
	var approval author.Approval
	args = args[1:]
	switch action {
	case "validate":
	case "version":
		if len(args) < 2 {
			return errors.New("usage: dk agent version KIND/NAME major|minor|patch|VERSION [--dir DIR]")
		}
		q.Item, q.Bump = args[0], args[1]
		args = args[2:]
	case "publish":
		if len(args) < 1 {
			return errors.New("usage: dk agent publish KIND/NAME [--dir DIR]")
		}
		q.Item = args[0]
		args = args[1:]
	default:
		return errors.New("unknown command. See dk agent help")
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&q.Directory, "dir", ".", "content work tree")
	asJSON := flags.Bool("json", false, "JSON report")
	if action != "validate" {
		flags.BoolVar(&approval.Yes, "yes", false, "approve this plan")
		flags.StringVar(&approval.PlanID, "plan-id", "", "reviewed plan ID")
	}
	if flags.Parse(args) != nil || flags.NArg() != 0 || q.Directory == "" {
		return errors.New("invalid options. See dk agent help")
	}
	r, e := author.Run(ctx, q, publisher, approval)
	if e != nil {
		return e
	}
	if *asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	if action == "validate" {
		for _, v := range r.Offers {
			fmt.Fprintln(out, v.Item, v.Version, v.Targets)
		}
		_, e = fmt.Fprintln(out, "Valid items", len(r.Offers))
		return e
	}
	fmt.Fprintln(out, r.Action, r.Item, r.Version, r.Desired)
	for _, file := range r.Changed {
		fmt.Fprintln(out, " ", file)
	}
	if p := r.Publication; p != nil {
		fmt.Fprintln(out, " ", p.Destination, p.Branch, p.Base, "→", p.Head)
	}
	if r.State == "changes" {
		_, e = fmt.Fprintln(out, "Preview only. Repeat with --yes --plan-id", r.PlanID)
	} else {
		_, e = fmt.Fprintln(out, r.State)
	}
	return e
}
