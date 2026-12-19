# Write a dk plugin in Go

[한국어](README.ko.md) · [Marketplace guide](../README.md)

Greeter returns a greeting for a name. A person can run `dk greeter Ada`
in the terminal. An editor or coding assistant can call the same Go
function with JSON. Start with the [example](../examples/greeter) and
compare both results before adding your own command.

## Build the example

[Download the modules](../README.md#test-locally) and put a compatible
dk checkout at `../dk`. Run the complete block from the `dk-plugins` root.
It builds [Greeter](../examples/greeter) and dk, creates a local marketplace
and installs Greeter in a temporary home. The subshell deletes the temporary
files when it exits.

The example uses `--yes` twice inside the temporary home. Review each plan
first for any installation you intend to keep.

```sh
(
  set -eu
  tmp=$(mktemp -d)
  tmp=$(cd "$tmp" && pwd -P)
  trap 'rm -rf "$tmp"' EXIT
  mkdir -p "$tmp/tutorial/plugins" "$tmp/home"
  cp -R sdk tools release.sh build-local.sh "$tmp/tutorial/"
  cp -R examples/greeter "$tmp/tutorial/plugins/"
  (cd ../dk && go build -trimpath -buildvcs=false -o "$tmp/dk" ./cmd/dk)
  DK_RELEASE_DK="$tmp/dk" "$tmp/tutorial/build-local.sh" "$tmp/market" greeter
  export HOME="$tmp/home"
  unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_CACHE_HOME XDG_STATE_HOME
  "$tmp/dk" marketplace add tutorial "$tmp/market" --yes
  "$tmp/dk" plugin install tutorial/greeter --yes
  "$tmp/dk" greeter Ada
  "$tmp/dk" plugin call greeter greet --input '{"name":"Ada"}' --json
)
```

Look for `Hello, Ada!` on its own line and again in the JSON `message`
field. The [verifier](../verify-local.sh) also checks that an unknown input
field produces `invalid_input`.

## Register a new program

Copy `examples/greeter` to `plugins/your-id`. In [go.mod](../examples/greeter/go.mod),
rename the module but keep `replace github.com/dokix2/dk-plugins/sdk => ../../sdk`
for this layout. The SDK compiles into the executable.

In [main.go](../examples/greeter/cmd/dk-greeter/main.go), register public
actions once with `sdk.Plugin`. The builder reads this declaration from
a separate build. At runtime dk verifies the release, resolves dependencies
and checks approval. Keep [release.json](../examples/greeter/release.json)
and the registration in sync.

- Check the ID with [ValidName](commandv1/contract.go). Put the source for
  `dk-your-id` in `cmd/dk-your-id`. Leave a package-level `var version = "dev"`
  in `main` for
  the builder. Use the same capabilities on every build target.
- Put `id`, `description` and `requires_plugins` in `release.json`. Optional
  fields include `keywords` and `requires`. The builder supplies schema,
  protocol, version, capabilities and platform assets.
- Attach a `Terminal` function to handle native arguments and streams.
  Use `sdk.Run` in `main` so special host requests reach the SDK first.
  Never print progress to a structured output stream.
- Register `cmd.Query` for side-effect-free reads. It decodes a JSON object
  into the declared Go input type. Validate values inside the handler.
  Return `cmd.OK` or `cmd.Fail` with a stable error code and safe message.

## Review a write

Use `cmd.Change` for writes, network sends or operations that can incur
costs. For example, the following route assumes a store that checks the
expected revision under the same lock as its write.

```go
type Add struct {
    Title string `json:"title"`
}

route := cmd.Change(func(in Add) cmd.Proposal {
    title := strings.TrimSpace(in.Title)
    if title == "" {
        return cmd.Reject(cmd.Fail("invalid_input", "Provide a title."))
    }
    rev, err := store.Revision()
    if err != nil {
        return cmd.Reject(cmd.Fail("store_unavailable", "Check the store."))
    }
    review := map[string]string{"title": title, "revision": rev}
    return cmd.Propose(review, func() cmd.Outcome {
        return store.AddIfCurrent(title, rev)
    })
})
```

The callback passed to `cmd.Change` runs twice, once to preview and once
to apply. It must only read. Give the reviewer the title and revision
in both runs. For other writes, include the destination, affected records
and configuration that could change the result. Leave out secrets and
values such as the current time that would make every preview different.

The SDK compares the review before it calls the inner function. Another
writer could still change the store in the meantime. That's why
`AddIfCurrent` must check `rev` and add the title under one lock.
Report partial writes and uncertain outcomes explicitly.

The host exposes the action through `dk plugin call ID ACTION --input JSON
--json` and `plugin.call`. Confirm through the same host with the reviewed
plan ID. A terminal handler is responsible for its own user interaction.
See [agent's authoring routes](../plugins/agent/cmd/dk-agent/commands.go)
and [integration tests](../plugins/agent/integration/commands_test.go).

## Declare dependencies and recurring work

Put program dependencies in the release input. The host can supply a path
to `DK_EXECUTABLE` for calling declared direct dependencies. When a dependency
is optional, first check that its full ID appears in the comma-separated
`DK_ENABLED_OPTIONAL` list. An installed binary alone does not grant selection.
Keep approval with the caller. Avoid nested management and structured calls.

For an `export` action that accepts a format, add this field to `sdk.Plugin`
to suggest a Markdown export every six hours.

```go
ScheduledJobs: map[string]cmd.ScheduledJob{
    "export": {
        Title: "Export notes", Action: "export",
        Input: json.RawMessage(`{"format":"markdown"}`), Every: "6h",
    },
},
```

Use a stable job ID and public defaults. For wall-clock time use `At` and
`Timezone: "local"` in place of `Every`. The host shows the candidate before
a separate enable approval. The plugin must keep its review repeatable,
recheck external effects and handle retries. See
[the schedule contract](commandv1/schedule.go).

## Manage a collection

If users can select items individually, implement all five methods of
[Manager](resourcev1/serve.go). For example, a user can install `agent`
once and connect a single skill to two clients.

| Method | What the manager does for a skill |
| --- | --- |
| `Describe` | List available skills or return a selected skill's definition and dependencies. |
| `Inspect` | Check the client's current files. |
| `Prepare` | Check the proposed change and return a fingerprint without writing client files. |
| `Activate` | Put the prepared skill in place. |
| `Detach` | Remove only the files this selection owns. |

The host calls `Inspect` again after a change. Preserve unrelated edits and
keep skill dependencies separate from those of the executable. See the
[agent manager](../plugins/agent/internal/manager).

The host and SDK share [command](commandv1/contract.go) and
[resource](resourcev1/contract.go) types. Check both sides when evolving the
wire format. Package your program with the [release guide](../tools/release/README.md).
