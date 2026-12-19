package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/author"
	cmd "github.com/dokix2/dk-plugins/sdk/commandv1"
)

func TestPublicCommandContract(t *testing.T) {
	// Registration is safe before any machine has been configured.
	t.Setenv("HOME", "")
	t.Setenv("PATH", "")
	d, err := plugin(t.Context(), nil).Declaration()
	want := map[string]string{"help": cmd.Read, "plugin.version": cmd.Read, "validate": cmd.Read, "version": cmd.Review, "publish": cmd.Review}
	if err != nil || d.ID != "agent" || d.Capabilities.Management == nil || d.Capabilities.Management.Version != 1 ||
		!reflect.DeepEqual(d.Capabilities.Commands.Actions, want) {
		t.Fatal("unexpected command or management registration", d, err)
	}
}

func TestPublicFailureStates(t *testing.T) {
	for _, tc := range []struct {
		err         error
		code, state string
	}{
		{author.ErrUnconfirmed, "publication_unconfirmed", "unknown"},
		{author.ErrChanged, "plan_changed", "failed"},
		{author.ErrVersionRequired, "version_required", "failed"},
		{author.ErrScope, "invalid_scope", "failed"},
		{author.ErrDestination, "invalid_destination", "failed"},
		{errors.New("sensitive diagnostic"), "local_io", "failed"},
	} {
		o := failure(tc.err)
		if o.Error == nil || o.Error.Code != tc.code || o.State != tc.state || o.ExitCode == 0 || strings.Contains(o.Error.Message, "sensitive") {
			t.Fatal(tc.code, o)
		}
	}
}
