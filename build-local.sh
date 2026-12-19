#!/bin/sh
# Build a host-only marketplace. The optional second argument selects another plugin.
set -eu
if [ "$#" -gt 2 ] && { [ "$#" -ne 4 ] || [ "$3" != --optional ]; }; then
    echo 'Usage: ./build-local.sh [NEW_DIRECTORY [PLUGIN [--optional ID,...]]]' >&2
    exit 2
fi
root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
out=${1:-"$root/dist"}
case "$out" in /*) ;; *) out="$(pwd -P)/$out" ;; esac
plugin=${2:-agent}
if [ "$#" -ge 2 ]; then shift 2; else set --; fi
exec "$root/release.sh" --local "$plugin" "$out" "$@"
