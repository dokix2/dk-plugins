# Contributing to dk-plugins

[한국어](CONTRIBUTING.ko.md) · [Marketplace guide](README.md)

Describe what you tried, what happened and what you expected. Include the
smallest example that shows the problem. Replace client settings, transcripts
and private sources with fictional data. Keep tokens out of reports and
patches. For sensitive issues, follow [Security](SECURITY.md).

## What to test

| Change | Include |
| --- | --- |
| Client adapter | Tests for a fresh install, sync, user edits, duplicate paths and selective removal |
| Content kind | Validation and examples, target support, source fingerprints and safe recovery |
| Command | A typed route with the right approval mode, plus terminal and structured request checks |
| SDK or wire type | Tests against both the SDK and a compatible [dk](https://github.com/dokix2/dk) checkout |
| Build or release | Invalid metadata tests, deterministic outputs and recovery after interrupted publication |

Run [the local checks](README.md#test-locally). The verifier uses cached
modules after the initial download and uses stand-in clients. CI checks
the marketplace against the host release pinned in the workflow.

In your PR, describe the change a user will see, list the tests you ran
and flag any failure you couldn’t reproduce. Follow the
[release guide](tools/release/README.md) for distribution. A contribution
does not require publishing an executable or pushing a content market.

## Pull request checks

Work on a topic branch and open a pull request against `main`.
[CI](.github/workflows/ci.yml) runs on Linux and macOS when the pull
request opens, reopens or receives new commits. A newer run cancels the
previous run for that pull request. Check both results before merging.
CI skips pushes without an open PR and the merge itself.

## Documentation

Keep the English guide and its sibling `*.ko.md` in sync. Link the two
languages at the top of each page. In Korean guides, use Korean headings
and link directly to `README.ko.md` when a directory has a guide.
Check both paths from the repository README, including section links
and links to other repositories.

For [skill examples](examples/dk-skill), check the files a reader will
copy, including relative links and translations. Try the example with
stand-in clients and verify that a second sync leaves the files unchanged.
Check the [setup instructions](docs/agent-setup.md) from a fresh home.

For coding assistants, see [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md).

Contributions are accepted under [MIT](LICENSE). Include the applicable
notices when adding a dependency.
