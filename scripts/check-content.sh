#!/bin/sh
# Exercise the documented skills with three stand-in clients. No provider runs.
set -eu
umask 077
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)
dk=${1:?pass a freshly built dk}
programs=${2:?pass an absolute local programs directory}
case "$dk" in /*) test -x "$dk" ;; *) exit 2 ;; esac
case "$programs" in /*) test -d "$programs" ;; *) exit 2 ;; esac
scratch=$(mktemp -d)
scratch=$(cd "$scratch" && pwd -P)
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 1' HUP INT TERM
export HOME="$scratch/home" TMPDIR="$scratch/tmp" GIT_ALLOW_PROTOCOL=file
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0
unset CODEX_HOME CLAUDE_CONFIG_DIR GH_TOKEN GITHUB_TOKEN SSH_AUTH_SOCK
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
unset XDG_CACHE_HOME XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME
mkdir -p "$HOME/.local/bin" "$TMPDIR"
cd "$scratch"
for client in codex claude agy; do
    cat > "$HOME/.local/bin/$client" <<'STUB'
#!/bin/sh
touch "$HOME/provider-ran"
exit 1
STUB
    chmod 700 "$HOME/.local/bin/$client"
done
export PATH="$HOME/.local/bin:/usr/bin:/bin"
cp -R "$root/examples/agent-market" items
# Validate the two files a reader would copy. The manifest validator
# does not follow links inside Markdown.
extract_skill() {
    mkdir -p "$2/skills/brief/references"
    cp items/agent-market.json "$2/"
    cp items/skills/brief/skill.json "$2/skills/brief/"
    awk -v dir="$2/skills/brief/" '
        /^```markdown$/ { block++; copying=1; next }
        copying && /^```$/ { copying=0; next }
        copying { print > (dir (block==1 ? "SKILL.md" : "references/outline.md")) }
        END { if (copying || block != 2) exit 1 }
    ' "$1"
    if ! grep -Fq '](references/outline.md)' "$2/skills/brief/SKILL.md" ||
       ! test -s "$2/skills/brief/references/outline.md"; then
        echo "Broken outline link in $1" >&2
        exit 1
    fi
}
extract_skill items/README.md english
extract_skill items/README.ko.md korean
for file in SKILL.md references/outline.md; do
    cmp "items/skills/brief/$file" "english/skills/brief/$file"
done

# The dk example uses a local folder. Recreate both editions from the
# instructions a reader copies, and compare the default with the shipped file.
for language in en ko; do
    market="dk-$language"
    cp -R "$root/examples/dk-skill" "$market"
    guide="$market/README.md"
    if test "$language" = ko; then guide="$market/README.ko.md"; fi
    awk '
        /^```markdown$/ { block++; copying=1; next }
        copying && /^```$/ { copying=0; next }
        copying { print }
        END { if (copying || block != 1) exit 1 }
    ' "$guide" > "$market/skills/dk/SKILL.md"
done
cmp "$root/examples/dk-skill/skills/dk/SKILL.md" dk-en/skills/dk/SKILL.md

for market in items korean; do
    git -C "$market" init -q
    git -C "$market" add .
    git -C "$market" -c user.name=Example -c user.email=test@example.invalid commit -qm "Writing tools"
done

"$dk" marketplace add demo "$programs" --yes
"$dk" plugin install demo/agent --yes
for market in items korean dk-en dk-ko; do
    "$dk" agent validate --dir "$scratch/$market"
    "$dk" agent list --from "$scratch/$market"
done

apply() {
    plan=$("$dk" agent "$@" --json)
    id=$(printf '%s\n' "$plan" | sed -n 's/.*"plan_id":"\([a-f0-9]\{64\}\)".*/\1/p')
    test -n "$id"
    "$dk" agent "$@" --yes --plan-id "$id" --json > /dev/null
}
check_skill() {
    market=$1
    source=$2
    skill=$3
    shift 3
    targets=claude,codex,antigravity
    apply install "skill/$skill" --from "$source" --target "$targets"
    for dir in .claude .codex .gemini/antigravity-cli; do
        for file in "$@"; do
            cmp "$market/skills/$skill/$file" "$HOME/$dir/skills/$skill/$file"
        done
    done
    "$dk" agent sync "skill/$skill" --json > "$scratch/sync.json"
    test "$(grep -o '"action":"noop"' "$scratch/sync.json" | wc -l | tr -d ' ')" = 3
    apply remove "skill/$skill" --target "$targets"
    for dir in .claude .codex .gemini/antigravity-cli; do
        test ! -e "$HOME/$dir/skills/$skill"
    done
}
for market in items korean; do
    apply market add "$market" "$scratch/$market"
    check_skill "$market" "$market" brief SKILL.md references/outline.md
done
for market in dk-en dk-ko; do
    check_skill "$market" "$scratch/$market" dk SKILL.md
done
test ! -e "$HOME/provider-ran"
echo 'Verified both editions of brief and dk on three isolated targets.'
