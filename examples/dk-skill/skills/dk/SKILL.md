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
