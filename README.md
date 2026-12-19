# dk plugins

[한국어](README.ko.md) · [Install dk](https://github.com/dokix2/dk#install) ·
[Catalog](marketplace.json)

Use the `agent` plugin to share a skill between Claude Code, Codex and
Antigravity. Install the program from this marketplace and keep your
own instructions in a separate Git repository. You decide which clients
get each item.

## Install agent

Paste this into a coding assistant on the computer you're setting up.

```text
Help me install dk and its agent plugin using this guide.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/docs/agent-setup.md
Keep any existing installation. Show me the plan before making changes.
Leave my AI clients and their settings alone.
```

The [installation guide](docs/agent-setup.md) also works from a terminal.
Installing the program adds `dk agent`. Your client files stay untouched
until you [connect an item](plugins/agent/README.md#connect-one-item).

## Share a skill

For everyday requests about tool versions and machines, start with the
[dk skill](examples/dk-skill). To learn how to write your own, use the
handoff example below.

```text
Draft a handoff skill using the brief example in this guide.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/plugins/agent/README.md
Include decisions, open questions and next steps. Validate the files
and show me a sample response. Keep the draft local and uninstalled.
```

[Write a skill](plugins/agent/README.md#write-a-skill) walks through
copying `brief` from the [example collection](examples/agent-market).
Run `dk agent validate --dir .` before you commit. After the commit,
`dk agent list --from .` shows the items and clients you can choose.

| What are you changing? | Where does it belong? |
| --- | --- |
| A skill, hook or MCP connection | A content repository with `agent-market.json` |
| How a client receives that content | The [client adapters](plugins/agent/internal/targets) in `agent` |
| A new dk command | A program marketplace with `marketplace.json` and [platform releases](tools/release/README.md) |
| Tools shared across machines | An [environment repository](https://github.com/dokix2/dk/blob/main/examples/dk-env/README.md) |

## Check for updates

A new plugin release changes the program. A new skill version changes
the instructions a client reads. [Check which one needs updating](docs/agent-setup.md#check-for-updates)
before you sync anything.

## Write a plugin

With Go 1.26 installed, run the [Greeter example](examples/greeter) from
the root of this checkout.

```sh
(cd examples/greeter && go run ./cmd/dk-greeter Ada)
```

If you see `Hello, Ada!`, try calling the same action with JSON in the
[SDK guide](sdk/README.md). For a plugin written in shell, see
[how to publish a marketplace](https://github.com/dokix2/dk/blob/main/docs/publishing.md).

## Test locally

Check out dk `v0.1.0`, the [version used in CI](.github/workflows/ci.yml),
at `../dk`. With Git and Go 1.26, run these commands from this checkout.

```sh
for dir in ../dk sdk plugins/agent tools/release; do
  (cd "$dir" && go mod download)
done
./verify-local.sh ../dk
```

The verifier compares the SDK contracts with dk, runs the race detector
and checks both catalogs. It rebuilds the English and Korean `brief` and
`dk` skills from the guides, then [tests connections, sync and removal](scripts/check-content.sh)
on three stand-in clients in a temporary home.

## Contribute

[CI](.github/workflows/ci.yml) runs on Linux and macOS when a pull request
to `main` opens, reopens or receives new commits. A new run cancels the
previous run for that PR. Merging doesn't repeat the checks.

Read [Contributing](CONTRIBUTING.md) before opening a PR. Leave personal
content and credentials out of this repository. The
[release tool](tools/release/README.md)
publishes reviewed builds. Include the [third-party notices](THIRD_PARTY_NOTICES)
when distributing binaries. Authors choose a license for their own content.

[Security](SECURITY.md) · [MIT license](LICENSE)
