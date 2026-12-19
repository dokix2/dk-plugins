# Release a program

[한국어](README.ko.md) · [Marketplace guide](../../README.md)

Choose the build by what you intend to test. Use `build-local.sh` for
one machine and `release.sh` to prepare binaries for all four platforms.
A local trial can end after checking the files. Publishing requires a
separate review of the repository, tag and digests.

Changes to a skill, hook or MCP definition follow the
[content publishing guide](../../plugins/agent/README.md#version-and-publish-content).

## Prepare

Review the Go sources under `plugins/` **before building**. The builder
compiles and runs a temporary executable with `-tags=dk_declaration` to
read its SDK registration. The distributed binaries omit that tag and use
`CGO_ENABLED=0`. Keep the declaration identical across macOS and Linux on
arm64 and amd64.

Run [the repository checks](../../README.md#test-locally) with Go 1.26
and Git. Use fetch and push URLs for `origin` that point to the same GitHub
repository and contain no credentials. The builder looks for a compatible
dk validator in this order.

1. Set `DK_RELEASE_DK` to an absolute executable path.
2. Set `DK_CORE_ROOT` to the dk source tree.
3. Put the dk checkout next to this repository as `../dk`.

## Try the program locally

Run this at the marketplace root. Choose an unused path for `dist`. The builder
combines the registration with [release.json](../../plugins/agent/release.json)
and writes the local catalog to `dist/marketplace.json`.

```sh
./build-local.sh "$PWD/dist" agent
```

This catalog pins required `from: self` dependencies to `0.0.0-dev`.
Use `--optional ID,...` to include selected direct optional dependencies.
They stay optional at install time. Distribution builds keep the published
version bounds. Release required providers first.

## Preview a distribution

Choose a higher semantic version for `NEXT_VERSION`. Preview works offline
with the modules cached. It does not change the root catalog or contact
GitHub. For a public destination, use `--public` in every step.

```sh
./release.sh agent "$NEXT_VERSION" --public --json
```

Open the directory under `.releases/` shown in the result. Compare the
repository, branch, commit, visibility, tag and previous version with the
release you intended. Check the generated declarations in `marketplace.json`
against all four binaries and their digests. Inspect the license, notices
and checksums. Keep this directory for approval and retries. Generate a
fresh plan after any new source commit.

### Commit the catalog before the first release

When preparing a first release, you may want the initial source snapshot to
contain the final catalog. Start with a valid catalog and build an ordinary
preview. Verify its output. Include the proposed `marketplace.json` in the
source snapshot, then rebuild at the exact indexed version with `--indexed`.

```sh
./release.sh agent "$INDEXED_VERSION" --public --indexed --json
```

This mode requires a byte-for-byte match. It never rewrites the catalog.
Use the same Go toolchain, build environment and source tree. If the binary
hashes differ, stop and investigate. A precommitted entry can be visible
before its assets are available. Verify downloads before announcing it.

## Publish a reviewed plan

This step changes GitHub. Use `gh` with write access. The checkout must be
clean at the current tip of the remote default branch. The publisher checks
repository visibility. Omit `--public` for a private destination in both
preview and publish. Set `PLAN_ID` to the reviewed 64-character ID.

```sh
./release.sh agent "$NEXT_VERSION" --public --publish --yes --plan-id "$PLAN_ID"
```

If the catalog is already committed, substitute `"$INDEXED_VERSION"` for
`"$NEXT_VERSION"` and repeat `--indexed` as in the preview.
The publisher rebuilds the candidate, verifies the reviewed files and
checks the remote tag and release. It uploads four binaries, `LICENSE`,
`THIRD_PARTY_NOTICES` and `SHA256SUMS` to a draft. It checks file names,
sizes and digests before publishing, then checks the tag and assets again.

Ordinary publication updates the local `marketplace.json` only after
verification. Review `git diff -- marketplace.json`. Create a topic branch
for the catalog change and open a pull request against `main`. Check both
[CI results](../../CONTRIBUTING.md#pull-request-checks) before merging.
The builder never commits, pushes or updates a client. An indexed
publication requires no follow-up catalog commit.

## Recover from interruption

Inspect the remote tag, draft, assets and local diff first. When the same
reviewed plan and sources are intact, retrying the approval can reuse a
matching draft and verified assets. A mismatched asset, unrelated draft,
or existing tag without a matching release requires investigation. Keep the
remote files intact while you investigate.

[Build](build.go) · [Validation](catalog.go) · [Approval](plan.go) ·
[Publication](publish.go) · [GitHub operations](github.go) ·
[Local flow tests](flow_test.go)
