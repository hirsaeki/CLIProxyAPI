#!/usr/bin/env bash
# One-use compatibility bridge. Unknown inputs leave the merge conflicted.
set -euo pipefail

path=sdk/cliproxy/service_executors.go
patch=.github/fork-sync/cliproxyapi-v8.1.19-plugin-models.patch
fork_base=857542f7e0e86ca992beb8217d350bc23cb2e283
upstream=44c9b4e06f50259502dde8ff106c9614b35180b4
merge_base=4b6f627dd4bd86c76248fd5f3e1fbbc01545bdc2
expected_result=ed1cbb32fa95cb9746c2b6b151f391cbe3c5e336

[[ ${GITHUB_REPOSITORY:-} == hirsaeki/CLIProxyAPI ]]
[[ ${UPSTREAM_REPO:-} == router-for-me/CLIProxyAPI ]]
[[ ${TARGET_BRANCH:-} == main ]]
[[ $(git rev-parse --verify MERGE_HEAD) == "$upstream" ]]
git merge-base --is-ancestor "$fork_base" HEAD
# Verify the fork tree used during validation; only bridge files may differ.
git diff --quiet "$fork_base" HEAD -- . \
    ':(exclude).github/workflows/sync-upstream.yml' \
    ':(exclude).github/fork-sync/cliproxyapi-v8.1.19-plugin-models.sh' \
    ':(exclude).github/fork-sync/cliproxyapi-v8.1.19-plugin-models.patch'
[[ $(git merge-base HEAD "$upstream") == "$merge_base" ]]
[[ $(git diff --name-only --diff-filter=U) == "$path" ]]
[[ $(git rev-parse ":1:$path") == e2a5af99f288b94cc071f5a7e844d5b912146aae ]]
[[ $(git rev-parse ":2:$path") == 5620793b7f33ce30b04fed7cc99de29d46235c25 ]]
[[ $(git rev-parse ":3:$path") == 4c49c8013072cd70c36693374ae85450df967d27 ]]
[[ $(git ls-files -u -- "$path" | awk '{print $1}' | sort -u) == 100644 ]]

# Resolve in scratch so a failed verification leaves the real index untouched.
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/${path%/*}"
git show ":3:$path" > "$tmp/$path"
git show "HEAD:$patch" > "$tmp/resolution.patch"
(
    cd "$tmp"
    git apply --unidiff-zero --include="$path" --check resolution.patch
    git apply --unidiff-zero --include="$path" resolution.patch
)
[[ $(git hash-object "$tmp/$path") == "$expected_result" ]]
cat "$tmp/$path" > "$path"
git add -- "$path"
[[ $(git rev-parse ":$path") == "$expected_result" ]]
[[ -z $(git ls-files -u) ]]
echo 'Applied the reviewed v8.1.19 plugin model resolution to the exact conflict.'
