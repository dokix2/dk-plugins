# Install the agent plugin

[한국어](agent-setup.ko.md) · [Marketplace guide](../README.md)

Follow these steps in a terminal or [give them to a coding assistant](../README.md#install-agent).
Stop when you've completed the requested step. Installing the plugin,
writing a skill and connecting a client are separate decisions.

## Check what's already installed

Start with `command -v dk` and `dk version`. If dk is missing, use
[the dk installer](https://github.com/dokix2/dk/blob/main/docs/installation.md).
A GitHub source such as `github:dokix2/dk-plugins` needs a GitHub CLI
session that can read the repository and release assets.

```sh
dk marketplace list
dk plugin list
```

If this source already has a local name, use that name in place of
`official` below. If `agent` is already installed from the expected source,
check `dk agent --version` and `dk agent status`. For a different source,
[review the migration first](../plugins/agent/README.md#move-the-plugin-to-a-different-marketplace).

If `gh` is missing, preview `dk setup --core --github --json` and
[review the required tools](https://github.com/dokix2/dk/blob/main/docs/core.md).
If access fails, check the session and repository permissions before
asking the user to sign in. Never put a token in the chat.

When assisting, read the plan IDs yourself. Ask the user about the source
and changes, then supply the ID from that step. In a terminal, replace
each `ID` below with the value printed next to `plan`.

## Register the marketplace

Skip this step if the source is already registered. Preview the name and
repository on this computer.

```sh
dk marketplace add official github:dokix2/dk-plugins
```

To register this source, use the ID from the preview above. The catalog
lists programs available to install.

```sh
dk marketplace add official github:dokix2/dk-plugins --yes --plan-id ID
```

## Install the executable

```sh
dk plugin info official/agent
dk plugin install official/agent
```

The program runs with your account's privileges. Check the publisher,
platform, version, SHA-256 digest and dependencies. After approval, use
the **new ID** from the installation plan. If the plan changes, review
the difference before continuing.

```sh
dk plugin install official/agent --yes --plan-id ID
dk agent --version
dk agent status
```

You should see the plugin version and the current selections. For an
installation request, finish here.

## Draft a first skill

Ask when the skill should run and what it should return. For a handoff,
start with [`brief`](../examples/agent-market/README.md#handoff-skill).
Follow [Write a skill](../plugins/agent/README.md#write-a-skill) to copy
only the market file and the skill. Validate the draft with
`dk agent validate --dir .` and show the files. Keep drafts local.

When the user wants to connect it, review the commit, selected clients
and destination paths. [Connect one item](../plugins/agent/README.md#connect-one-item)
explains registration and installation. Check `dk agent status skill/brief`
afterwards. Leave other clients, hooks and MCP servers untouched.

If the user wants help managing their development tools in future sessions,
offer the [dk skill](../examples/dk-skill) as a separate choice.

## Check for updates

1. Run `dk marketplace update official`. Check the source, then use that
   plan's `--yes --plan-id ID` to refresh the catalog.
2. Run `dk plugin outdated`. If `agent` appears, preview
   `dk plugin update official/agent`. Review and approve that executable
   separately with its own ID.
3. To update the instructions instead, preview `dk agent sync skill/brief`
   on each computer where you selected the skill. Check the source commit
   and client files before approving the sync.
