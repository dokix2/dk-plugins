# Use dk from your coding assistant

[한국어](README.ko.md) · [Marketplace guide](https://github.com/dokix2/dk-plugins)

This optional skill helps an assistant recognize requests like “Why does
Node.js work here but not on my laptop?” It assumes [dk is installed](https://github.com/dokix2/dk#install).
For a single conversation, you can just [share the setup guide](https://github.com/dokix2/dk/blob/main/docs/agent-setup.md).

## Ask for a connection

```text
Help me use this dk skill in Codex.
https://raw.githubusercontent.com/dokix2/dk-plugins/main/examples/dk-skill/README.md
Check for an existing skill first. Show me the source and destination
and wait for my approval before connecting it. Leave other clients alone.
```

## Try the skill

With [the agent plugin](https://github.com/dokix2/dk-plugins/blob/main/docs/agent-setup.md)
installed, copy this example from a `dk-plugins` checkout. Choose an
unused directory that you can keep as the source of the skill.

```sh
mkdir ../my-dk-skill && cp -R examples/dk-skill/. ../my-dk-skill/
```

The copy contains the [content catalog](agent-market.json),
[manifest](skills/dk/skill.json) and [instructions](#what-the-client-reads).
Review them before connecting. To share the skill across computers, put
the copy in its own Git repository and [connect the committed source](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.md#connect-one-item).
The program catalog at the root of `dk-plugins` can't serve as a content market.

For a local folder, check the item and preview a connection to Codex.
Replace `codex` with `claude` or `antigravity` to target another client.

```sh
cd ../my-dk-skill &&
  dk agent validate --dir . &&
  dk agent list --from ./ &&
  dk agent install skill/dk --from ./ --target codex
```

A new skill should show `connect`. For `target_missing`, check that this
session can find the client. If an existing skill has the same name,
preserve it and inspect the conflict. After reviewing the destination,
repeat the install command with `--yes --plan-id ID` and that plan's ID.
Check `dk agent status skill/dk`.

## What the client reads

You can review the instructions below before connecting the skill.
Edit the copy in `skills/dk/SKILL.md` to fit your workflow. Run the
validation command again after editing.

```markdown
---
name: dk
description: Use dk to compare Mac or Linux development environments, diagnose tool versions, and manage shared tools or optional apps. Use for requests like “match my laptop to my desktop” even when the user doesn't mention dk. Keep project-only dependencies in the project.
---

# Manage a development environment with dk

Check `command -v dk` and `dk version` if the installation is uncertain.
For first-time setup, follow the [setup guide](https://github.com/dokix2/dk/blob/main/docs/agent-setup.md).
Check `dk env show --json` on each requested machine. Compare the source,
machine and revision before assuming two computers share a configuration.

- For a version mismatch, compare `dk status --select tool:node --json`,
  `dk env exec node --version` and `node --version` in the same directory.
  Substitute the requested tool. Check shell paths and project overrides.
- For an optional app, look up its ID with `dk env choices --json`.
  Preview just that app with `dk plan --only browser --json`, replacing
  `browser` with its ID. Adding an app to the shared list is a separate edit.
- For a shared change, edit the source checkout. Keep machine exceptions
  in profiles. A push leaves other computers on their last applied commit.
  Report unreachable machines separately.

For a comparison, report the differences and stop. For a change, show the
affected paths and tools. Apply only the requested, approved plan with
`dk setup`, the same selectors and `--yes --plan-id` followed by that
machine's `plan_id`. For a remote source use the reviewed `--revision` too.
If the plan changes, show the difference before continuing. Repeat the
original check and report any remaining work.
```

Try a comparison first. Ask “Which copy of Node.js is my terminal using?”
and check that the answer includes the paths and versions on this machine.
