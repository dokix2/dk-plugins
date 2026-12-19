# Security

[한국어](SECURITY.ko.md) · [Marketplace guide](README.md)

## Report a vulnerability

Open **Security → Report a vulnerability** on GitHub if the option is
available. Otherwise, ask a maintainer how to contact them privately.
Keep details out of public issues and pull requests.

In the private report, include the dk and plugin versions, OS, expected
and actual results, and a small example with dummy data. Remove tokens,
personal paths and client configuration.

## Before you install or connect anything

Plugins run with your account's privileges. The SDK and digest checks
provide no sandbox. Review the executable's source and the content you
select separately. In particular, check what a hook can run automatically,
where an MCP connection goes and which arguments the client will pass.
Some clients ask for local approval too. Keep credentials out of Git.

If an assistant writes a skill, read its trigger description, instructions
and linked files before you connect it. Validate the draft in a separate
directory and check the exact targets. [The dk example](examples/dk-skill)
only needs a skill. Leave sample hooks and servers out of that setup.

## If a change stops halfway

Save any edits to managed settings and check `dk agent status` before
retrying. If a push has an uncertain outcome, check the commit on the
remote branch first. To change the source of `agent`, follow the
[marketplace migration steps](plugins/agent/README.md#move-the-plugin-to-a-different-marketplace).
