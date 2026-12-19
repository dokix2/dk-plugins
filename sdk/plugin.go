// Package sdk registers a plugin's entry points once. The same registration
// drives publication and runtime dispatch. There is no host or RPC client.
package sdk

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"

	cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
	resource "github.com/dokix2/dk-plugins/sdk/resourcev1"
	"github.com/dokix2/dk-plugins/sdk/strictjson"
)

type Terminal func(args []string, in io.Reader, out, stderr io.Writer) int

type Plugin struct {
	Name          string
	Commands      cmd.Routes
	ScheduledJobs map[string]cmd.ScheduledJob // optional, keyed by stable job ID
	Manager       resource.Manager            // optional, all five operations or none
	Terminal      Terminal                    // optional native CLI
}

type Capabilities struct {
	Commands   cmd.Declaration       `json:"commands"`
	Management *resource.Declaration `json:"management,omitempty"`
}

// Declaration contains only values generated from code. The release builder
// supplies the version, distribution metadata, dependencies and artifact hashes.
type Declaration struct {
	ID           string       `json:"id"`
	Capabilities Capabilities `json:"capabilities"`
}

var ErrRegistration = errors.New("invalid plugin registration")

func (d Declaration) valid() bool {
	c := d.Capabilities
	return cmd.ValidName(d.ID) && c.Commands.Valid() && c.Management.Compatible(c.Commands.Actions)
}

func ParseDeclaration(data []byte) (Declaration, error) {
	var d Declaration
	if !strictjson.Decode(data, &d) || !d.valid() {
		return Declaration{}, ErrRegistration
	}
	return d, nil
}

func (p Plugin) Declaration() (Declaration, error) {
	c := Capabilities{Commands: p.Commands.Declaration()}
	c.Commands.ScheduledJobs = p.ScheduledJobs
	if p.Manager != nil {
		// A typed nil is a broken opt-in, never permission to drop management.
		v := reflect.ValueOf(p.Manager)
		switch v.Kind() {
		case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan, reflect.Interface:
			if v.IsNil() {
				return Declaration{}, ErrRegistration
			}
		}
		c.Management = &resource.Declaration{Version: resource.Version}
	}
	d := Declaration{ID: p.Name, Capabilities: c}
	if !d.valid() {
		return Declaration{}, ErrRegistration
	}
	return d, nil
}

// Run chooses a single entry point. The host independently checks the signed-off
// release and origin. These markers are protocol guards, not a process sandbox.
func Run(p Plugin, args []string, in io.Reader, out, stderr io.Writer) int {
	d, err := p.Declaration()
	if err != nil {
		return 2
	}
	if declarationBuild {
		if json.NewEncoder(out).Encode(d) != nil {
			return 1
		}
		return 0
	}

	origin := os.Getenv("DK_CALL_PATH")
	if origin == "@manager" {
		if p.Manager == nil || len(args) != 3 || args[0] != "resource" || args[1] != "v1" {
			return 2
		}
		server := resource.Server{Name: p.Name, Manager: p.Manager}
		if server.ServeOne(args[2], in, out) != nil {
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == cmd.Argument {
		if !cmd.IsRequest(args) || origin != p.Name {
			return 2
		}
		return p.Commands.Serve(p.Name, in, out)
	}
	if p.Terminal == nil || p.Manager != nil && len(args) > 0 && resource.Reserved(args[0]) {
		return 2
	}
	return p.Terminal(args, in, out, stderr)
}
