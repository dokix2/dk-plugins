// Package fault restricts diagnostics on the management channel to stable
// codes. Files, paths, tool output and credential values stay on the machine.
package fault

import wire "github.com/dokix2/dk-plugins/sdk/resourcev1"

type Code = wire.Code

const (
	Invalid          = wire.Invalid
	Market      Code = "invalid_market"
	Mixed       Code = "mixed_market"
	Item        Code = "invalid_item"
	Missing     Code = "item_missing"
	Selection   Code = "invalid_selection"
	Unsupported Code = "unsupported_target"
	Unavailable Code = "target_missing"
	Unsafe      Code = "unsafe_path"
	Conflict    Code = "local_edits"
	Ambiguous   Code = "ambiguous_setting"
	Format      Code = "unsupported_format"
	Stale       Code = "precondition_changed"
	UnsafeURL   Code = "invalid_endpoint"
	Credential  Code = "credential_unsupported"
	TooLarge         = wire.TooLarge
)
