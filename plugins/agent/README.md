# dk agent

[한국어](README.ko.md) · [Marketplace guide](../../README.md)

A skill gives your coding assistant instructions it can reuse. The `brief`
example below turns a conversation into a short handoff. For help managing
development tools, try the [dk skill](../../examples/dk-skill).

You can [ask an assistant to draft the files](../../docs/agent-setup.md#draft-a-first-skill)
or write them yourself. Keep the source in Git. Each computer remembers
which clients should receive each item.

## Write a skill

[Install agent](../../docs/agent-setup.md#install-the-executable) and check out this repository.
From the root of `dk-plugins`, copy the market file and the skill into a
new directory. Leave the sample hook and servers behind. They require
other programs.

```sh
mkdir ../writing-tools &&
  cp -R examples/agent-market/agent-market.json examples/agent-market/skills ../writing-tools/ &&
  cd ../writing-tools &&
  git init -q &&
  dk agent validate --dir .
```

`validate` reads your working tree. If you edit the skill, run it again.
Check your Git author information, then stage and review the two paths.

```sh
git add agent-market.json skills
git diff --cached
```

Commit the files you want your clients to read. `list` should now include
`skill/brief`. Only committed changes are visible to a client.

```sh
git commit -m "Add a handoff skill"
dk agent list --from .
```

### Files in the repository

| File | What to put in it |
| --- | --- |
| [agent-market.json](../../examples/agent-market/agent-market.json) | Keep `schema` at `1` and choose a display name. Keep the program catalog `marketplace.json` in a separate repository. |
| [skills/brief/skill.json](../../examples/agent-market/skills/brief/skill.json) | Set `id` to the directory name. Declare the version and required plugins here. Clients receive the skill without this manifest. |
| [`skills/brief/SKILL.md`](../../examples/agent-market/skills/brief/SKILL.md) | Use exactly `name` and `description` in the front matter, one line each. Describe when to use the skill in words a user might say. Write the steps, limits and expected result in the body. |
| [`skills/brief/references/outline.md`](../../examples/agent-market/skills/brief/references/outline.md) | Link to this optional file from the skill using `references/outline.md`. Check the link yourself. Validation checks the file format and doesn't follow Markdown links. |

When you rename `brief`, change the directory, `id` and `name` together.
Use up to 63 lowercase letters, digits or hyphens, starting with a letter.
Keep supporting files in `references/` or `assets/` as UTF-8 text with
a `.md`, `.txt`, `.json`, `.toml` or `.csv` extension. Avoid hidden paths,
scripts, nested `SKILL.md` files and symlinks.

## Connect one item

Run this inside `writing-tools` to preview a local registration. To share
a private collection, push the reviewed commit to your own Git repository.
On each machine, substitute its accessible Git source for `"$PWD"`.

```sh
dk agent market add writing "$PWD"
```

Check the source and repeat the command with `--yes --plan-id ID`,
replacing `ID` with the value from the preview. Look up `brief` in the registered market
and choose clients you have installed. If you only use Codex, replace
`codex,claude` with `codex`.

```sh
dk agent market list
dk agent list --from writing --query brief
dk agent install skill/brief --from writing --target codex,claude
```

Match the commit, content digest, dependencies and destination paths to
what you expect. If a client is missing or a file already contains your
edits, resolve that first. Repeat the install command with `--yes --plan-id ID`
using the installation plan's ID. Check `dk agent status skill/brief` and
reload the client if necessary.

Each of these commands previews a separate change.

```sh
dk agent sync skill/brief
dk agent sync --machines laptop,desktop
dk agent remove skill/brief --target codex
```

The first updates `brief` wherever you already selected it on this machine.
The second covers **all selected items** on the two named machines. Each
machine needs access to its own sources and dependencies. `--machines` uses
names from the
[bound environment](https://github.com/dokix2/dk/blob/main/docs/machines.md#two-inventories).
A local SSH address book entry alone won't work. The last command
disconnects `brief` from Codex and leaves the Claude Code copy in place.

| Target | Client command | Skill scope | Hook and MCP scope |
| --- | --- | --- | --- |
| `claude` | `claude` | Claude Code user | Global |
| `codex` | `codex` | Codex home under `skills/` | Global. Hooks may require local trust. |
| `antigravity` | `agy` | Antigravity CLI user | Shared by CLI and app |

## Write a hook or an MCP definition

Each item has one JSON file. Keep `schema: 1`, a matching `id`, a semantic
`version` and an explicit `requires_plugins` array, even when empty.

| File | How it works |
| --- | --- |
| [hooks/save-notes/hook.json](../../examples/agent-market/hooks/save-notes/hook.json) | Maps a Claude Code `Stop` event to a declared plugin. Replace `notebook` with a plugin you trust and check the effects of running it automatically. |
| [mcps/search/mcp.json](../../examples/agent-market/mcps/search/mcp.json) | Uses `stdio` to launch a tool with a fixed array of arguments. Supply the actual managed server. |
| [mcps/library/mcp.json](../../examples/agent-market/mcps/library/mcp.json) | Uses `http` with an HTTPS URL. Replace the example address. A credential reference limits this example to Codex. |

A launch names exactly one declared `plugin` or `tool`, plus `args`.
Use an empty array when no arguments are needed. A plugin dependency uses
`from: "marketplace"` and either `exact` or an inclusive `min` and exclusive
`before`. Tools go in `requires` with `phase: "run"`. The host resolves
these names on the target machine. Do not embed shell snippets, tokens,
machine paths or account identifiers.

| Target | Hook events supported by the adapter |
| --- | --- |
| `claude` | `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `PermissionRequest`, `Stop`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `Notification` |
| `codex` | `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PermissionRequest`, `Stop`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `PreModelRequest`, `PostModelRequest` |
| `antigravity` | `SessionStart`, `PreToolUse`, `PostToolUse`, `PreInvocation`, `PostInvocation`, `Stop` |

Before enabling a hook, check what it can run without another prompt.
For an HTTP connection, use an HTTPS URL without user information, a query
or a fragment. In the Codex example, `credential_ref: "library"` refers
to `DK_AGENT_LIBRARY`. Supply its value in the client's environment and
keep it out of Git.

`dk agent validate --dir .` checks structure and supported targets. It
won't run a hook, contact a server or verify your access.

## Version and publish content

```sh
dk agent validate --dir .
dk agent version skill/brief patch --dir .
```

1. Review the proposed version. You can use `minor`, `major` or a higher
   explicit version in place of `patch`. Approving with `--yes --plan-id ID`
   edits only the manifest. Validate again and commit the changes for just
   that item.
2. If the content repository uses pull requests, open one from a topic
   branch. For a direct push, preview `dk agent publish skill/brief --dir .`.
   Check the repository, branch, remote tip and file list. Approval sends
   **one commit to the default branch** of the content repository.
3. If you get `publication_unconfirmed` or `unknown`, compare the remote
   branch with the expected commit before trying another push. After you
   confirm publication, preview `dk agent sync skill/brief` on each client
   machine.

You can disconnect a client at any time with the [remove preview](#connect-one-item).
The executable has its own [release cycle](../../tools/release/README.md).

### Calling from an application

Use `plugin.call` for `help`, `plugin.version`, `validate`, `version` and
`publish`. Set `dir` to an absolute path on the machine that runs the
request. The last two actions require review. Use the plan ID returned
through that interface for approval. The native authoring command produces
its own plan. A returned `revision` is a fingerprint.

```sh
dk plugin call agent validate --input '{"dir":"/work/writing-tools"}' --json
dk plugin call agent version --input '{"dir":"/work/writing-tools","item":"skill/brief","bump":"patch"}' --json
```

Use the host's [resource methods](https://github.com/dokix2/dk/blob/main/docs/connect.md)
to manage selections. The manager [reads the source](internal/items), describes
the requested item and [projects it into each client](internal/targets).
The host resolves dependencies, tracks ownership and obtains approval.

## Move the plugin to a different marketplace

If you see `plugin_source_conflict`, check which marketplace supplied
`agent`. Moving it will temporarily disconnect your items. Removing the
program also clears its rollback history.

Before removing anything, check that sync has no work left. Save the
following output privately, including versions, targets, sources, digests
and commit IDs. Confirm you can still get both executables and the content.

```sh
dk plugin why agent --json
dk agent market list --json
dk agent status --json
```

1. Review and apply removal of each selection.
   Stop if `dk plugin why agent` still shows users.
2. Preview `dk plugin remove agent` and apply only when it is safe.
3. Review and install the replacement with `dk plugin install releases/agent`,
   substituting your new alias for `releases`. Verify the content market registrations.
4. Install each recorded item again from its original source. Compare its
   desired settings and fingerprints before applying. Check status and sync.

If the new binary is unavailable, reinstall the verified original and
reconnect the recorded items.
If a source is unavailable, restore access before reconnecting. Avoid
overwriting client edits. See the [recovery test](integration/program_source_test.go).

## Develop the adapter

The [entry point](cmd/dk-agent/main.go) registers the native CLI,
[authoring commands](cmd/dk-agent/commands.go) and [manager](internal/manager).
Keep transport types in the [SDK](../../sdk). Test missing clients, ownership
conflicts, edited files, repeated sync, partial installation and removal of
one target. Run [the full verifier](../../README.md#test-locally) from the
repository root. It exercises files under a temporary home with stand-in
clients. Verify client reload behavior independently when adding support.
