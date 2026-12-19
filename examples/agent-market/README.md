# Writing tools

[한국어](README.ko.md) ·
[Authoring guide](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.md)

The `brief` skill turns a conversation into a handoff. It's the one item
you can use as written. To try it,
[copy just the skill and the market file](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.md#write-a-skill)
into a new Git repository. Keep `agent-market.json` at the root and set
`name` to a title you'll recognize.

To adapt `brief`, tell your assistant who will read the handoff and what
they need next. Ask it to show the draft and one sample response before
connecting a client. For a skill that manages tools, see the
[dk example](https://github.com/dokix2/dk-plugins/blob/main/examples/dk-skill/README.md).

| Item | What to check before you connect it |
| --- | --- |
| [skill/brief](#handoff-skill) | Read the instructions and the [outline](#reference-file) they refer to. The skill needs no extra tools. |
| [hook/save-notes](hooks/save-notes/hook.json) | Claude Code can run `notebook save-notes` automatically on `Stop`. Choose a real plugin and check what it writes. |
| [mcp/search](mcps/search/mcp.json) | Replace `search-server` with a managed server. Check the arguments it needs to serve over standard input and output. |
| [mcp/library](mcps/library/mcp.json) | Replace the example HTTPS address. Only Codex accepts this credential reference. Keep the value out of Git. |

## Handoff skill

The example already contains these two files. If you're writing a new skill,
keep the [version and dependencies](skills/brief/skill.json) alongside it.
Start with [`skills/brief/SKILL.md`](skills/brief/SKILL.md).

```markdown
---
name: brief
description: Summarizes decisions and open questions from the current conversation. Use when someone asks for a short handoff, meeting recap, or summary of what was agreed.
---

# Write a handoff

Use only information from the conversation. Lead with the decision the next
reader needs. List open questions and their owners if anyone volunteered.
Keep tentative proposals separate from agreed decisions. Omit credentials
and personal contact details.

Use [the outline](references/outline.md) for longer discussions. Drop empty
sections. Return the handoff in the chat without sending it anywhere.
```

### Reference file

Save the outline at
[`skills/brief/references/outline.md`](skills/brief/references/outline.md).

```markdown
# Handoff

## Decision

State the agreed outcome and the constraint behind it.

## Open questions

List only unresolved points that affect the next step.

## Next steps

For each action include its owner and due date when provided.
```

## Check what you'll share

Leave scripts, tokens, client settings and program catalogs out of the
repository. Bump the version in each manifest you changed.

```sh
dk agent validate --dir .
```

Validation reads the working tree. Review the files and commit them.
Now list the items and targets a client can actually select.

```sh
dk agent list --from .
```

[Connect a skill](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.md#connect-one-item)
or
[publish an update](https://github.com/dokix2/dk-plugins/blob/main/plugins/agent/README.md#version-and-publish-content).
