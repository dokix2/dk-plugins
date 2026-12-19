// dk-agent combines native authoring commands with a host-managed lifecycle.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/author"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/manager"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/targets"
	sdk "github.com/dokix2/dk-plugins/sdk"
)

// Release builds set this value independently of dk and the content catalog.
var version = "dev"

const help = `dk agent --version
dk agent market add ALIAS SOURCE
dk agent market list | market remove ALIAS
dk agent list [--from ALIAS|SOURCE] [--query WORD]
dk agent install skill/NAME|hook/NAME|mcp/NAME --target claude,codex,antigravity --from ALIAS|SOURCE
dk agent status [KIND/NAME]
dk agent sync [KIND/NAME] [--target NAME,...] [--machines NAME,...]
dk agent remove KIND/NAME --target NAME,...
dk agent validate [--dir DIR]
dk agent version KIND/NAME major|minor|patch|VERSION [--dir DIR]
dk agent publish KIND/NAME [--dir DIR]
Run without approval to preview. Review the output, then repeat with --yes --plan-id ID.
The content marketplace is independent of the plugin marketplace.`

func plugin(ctx context.Context, publisher author.Publisher) sdk.Plugin {
	return sdk.Plugin{
		Name:     "agent",
		Commands: commands(ctx, publisher),
		Manager: manager.Service{
			Open:  func(root string) manager.Source { return items.Catalog{Root: root} },
			Local: func() (manager.Target, error) { return targets.FromEnvironment() },
		},
		Terminal: func(args []string, _ io.Reader, out, stderr io.Writer) int {
			return terminal(ctx, publisher, args, out, stderr)
		},
	}
}

func terminal(ctx context.Context, publisher author.Publisher, args []string, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, help)
		return 0
	}
	if origin := os.Getenv("DK_CALL_PATH"); origin != "" && origin != "agent" {
		fmt.Fprintln(stderr, "author commands require a direct invocation")
		return 1
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, "dk-agent", version)
		return 0
	}
	if err := work(ctx, publisher, args, out); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := sdk.Run(plugin(ctx, author.Git{}), os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
