# Working in dk-plugins

[한국어](AGENTS.ko.md) · [Marketplace guide](README.md)

For installation and skill drafts, follow the [assistant setup guide](docs/agent-setup.md).
Discuss the intended clients before connecting content. For a change
to this repository, start with the development steps below.

Read the [overview](README.md) and [contribution guide](CONTRIBUTING.md)
before making changes.

- Keep program releases, source content and each client's selections
  separate. Register actions with the [SDK](sdk/README.md). Keep shared
  command and resource types in sync with the compatible dk checkout.
  Let dk resolve dependencies, check ownership and obtain host approval.
- Preserve unrelated user settings. Test missing clients, overlapping
  paths, stale approvals, retries, user edits and partial failures.
- Run [the verifier](verify-local.sh) with temporary homes, stand-in
  providers and local Git remotes. Keep installed programs, real clients,
  credentials, live services and device settings out of development tests.
- Use fictional fixtures. Review release inputs, metadata and notices.
  Submit changes through a PR to `main`. CI only runs for these PRs.
  Check both platforms before merging.
- Publish, push or modify real installations only on explicit request
  from the operator. Local verification requires no release or CI run.
