#!/bin/sh
# Keep release tooling in a module separate from the plugins.
set -eu
umask 077
root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
cd "$root/tools/release"
export GOWORK=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOTELEMETRY=off
export GOPROXY=off GOSUMDB=off
unset GOOS GOARCH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
unset GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
exec go run -trimpath -buildvcs=false . "$root" "$@"
