// The same function handles terminal and structured input.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	sdk "github.com/dokix2/dk-plugins/sdk"
	cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
)

var version = "dev"

type input struct {
	Name string `json:"name"`
}

func greeting(name string) string {
	if strings.TrimSpace(name) == "" {
		name = "world"
	}
	return "Hello, " + name + "!"
}

func terminal(args []string, _ io.Reader, out, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(out, "greeter", version)
	case len(args) <= 1:
		fmt.Fprintln(out, greeting(strings.Join(args, "")))
	default:
		fmt.Fprintln(stderr, "Usage: dk greeter [NAME]")
		return 2
	}
	return 0
}

func main() {
	p := sdk.Plugin{
		Name: "greeter",
		Commands: cmd.Routes{
			"greet": cmd.Query(func(in input) cmd.Outcome {
				return cmd.OK(map[string]string{"message": greeting(in.Name)})
			}),
		},
		Terminal: terminal,
	}
	os.Exit(sdk.Run(p, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
