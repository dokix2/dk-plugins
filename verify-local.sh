#!/bin/sh
# The only network-dependent step is fetching modules before this script.
set -eu
umask 077
if test "$#" -gt 1; then
    echo 'Usage: ./verify-local.sh [PATH_TO_DK_SOURCE]' >&2
    exit 2
fi
root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
core=${1:-${DK_CORE_ROOT:-"$root/../dk"}}
core=$(CDPATH='' cd -- "$core" && pwd -P)
test -f "$core/protocol/resourcev1/contract.go" || { echo 'Expected a dk source checkout.' >&2; exit 2; }
cd "$root"
export GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOPROXY=off GOSUMDB=off
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
export GOCACHE GOMODCACHE
tmp=$(mktemp -d)
tmp=$(cd "$tmp" && pwd -P)
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
export HOME="$tmp/home" TMPDIR="$tmp/tmp"
mkdir "$HOME" "$TMPDIR"
unset XDG_CONFIG_HOME XDG_CACHE_HOME XDG_DATA_HOME XDG_STATE_HOME
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_OBJECT_DIRECTORY
unset GH_TOKEN GITHUB_TOKEN SSH_AUTH_SOCK CLAUDE_CONFIG_DIR CODEX_HOME DK_CALL_PATH DK_CALL_RELEASE DK_EXECUTABLE DK_ENABLED_OPTIONAL
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=file
export DK_CORE_ROOT="$core" DK_RELEASE_DK="$tmp/dk"
for file in commandv1/contract.go commandv1/input.go commandv1/schedule.go resourcev1/contract.go; do
    cmp "sdk/$file" "$core/protocol/$file"
done
(cd "$core" && go build -trimpath -buildvcs=false -o "$tmp/dk" ./cmd/dk)
gofmt -l sdk plugins tools examples/greeter > "$tmp/format"
if test -s "$tmp/format"; then
    cat "$tmp/format" >&2
    exit 1
fi
for dir in sdk plugins/agent tools/release examples/greeter; do
    (cd "$dir" && go mod verify && go vet ./... && go test -race -count=1 ./...)
done
"$tmp/dk" marketplace validate marketplace.json
./build-local.sh "$tmp/programs" agent
"$tmp/dk" marketplace validate "$tmp/programs" --local
./scripts/check-content.sh "$tmp/dk" "$tmp/programs"

# Exercise the SDK tutorial in a disposable copy, outside the public catalog.
mkdir -p "$tmp/tutorial/plugins"
cp -R sdk tools release.sh build-local.sh "$tmp/tutorial/"
cp -R examples/greeter "$tmp/tutorial/plugins/"
(
    cd "$tmp/tutorial"
    ./build-local.sh "$tmp/demo" greeter
    "$tmp/dk" marketplace add tutorial "$tmp/demo" --yes
    "$tmp/dk" plugin install tutorial/greeter --yes
    test "$("$tmp/dk" greeter Ada)" = 'Hello, Ada!'
    "$tmp/dk" plugin call greeter greet --input '{"name":"Ada"}' --json > "$tmp/reply.json"
    grep -q '"message":"Hello, Ada!"' "$tmp/reply.json"
    if "$tmp/dk" plugin call greeter greet --input '{"unexpected":true}' --json > "$tmp/rejected.json"; then
        echo 'Unexpected input was accepted' >&2
        exit 1
    fi
    grep -q 'invalid_input' "$tmp/rejected.json"
    echo 'Verified the SDK tutorial through terminal and structured calls.'
)
