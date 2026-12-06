#!/usr/bin/env bash
# One-use compatibility bridge. Unknown inputs leave the merge conflicted.
set -euo pipefail

path=sdk/cliproxy/auth/conductor_stream.go
patch=.github/fork-sync/cliproxyapi-v8.1.17-stream.patch
fork_base=500051617b79e19adc415ddce5d827b0e03890b6
upstream=b2e9927fc1f8be7e4c801f1bec58a8fe6c2a3f00
merge_base=720de54a1f26acd9dc50b08ae7132ba5ba2fbc80
expected_result=e5f8fdf9f344a283bebf4b843d5dd17a47eb4f4a

[[ ${GITHUB_REPOSITORY:-} == hirsaeki/CLIProxyAPI ]]
[[ ${UPSTREAM_REPO:-} == router-for-me/CLIProxyAPI ]]
[[ ${TARGET_BRANCH:-} == main ]]
[[ $(git rev-parse --verify MERGE_HEAD) == "$upstream" ]]
git merge-base --is-ancestor "$fork_base" HEAD
# The tested application tree must also be unchanged on the fork side.
git diff --quiet "$fork_base" HEAD -- . \
    ':(exclude).github/workflows/sync-upstream.yml' \
    ':(exclude).github/fork-sync/cliproxyapi-v8.1.17-stream.sh' \
    ':(exclude).github/fork-sync/cliproxyapi-v8.1.17-stream.patch' \
    ':(exclude)internal/util/nocopy_invariant_test.go' \
    ':(exclude)internal/runtime/executor/aistudio_executor_test.go' \
    ':(exclude)sdk/cliproxy/auth/conductor_stream.go' \
    ':(exclude)sdk/cliproxy/auth/conductor_stream_cancel_snapshot_fork_test.go' \
    ':(exclude)sdk/cliproxy/auth/conductor_stream_observed_failure_fork.go' \
    ':(exclude)sdk/cliproxy/auth/conductor_stream_observed_failure_fork_test.go'
# This exact test-only blob reviews the existing local Claude UUID copy.
[[ $(git rev-parse HEAD:internal/util/nocopy_invariant_test.go) == 23f2299fe546a5ad5990413c55e95b5a4acf061d ]]
[[ $(git rev-parse HEAD:internal/runtime/executor/aistudio_executor_test.go) == ab18f9f3ff43a2e96fbf431ea4c342851e43845d ]]
# Pin the cancellation fix and its focused regression, not an entire directory.
[[ $(git rev-parse "HEAD:$path") == d0bff87f29720aaf3457151bbf3f52c72b89ed8e ]]
[[ $(git rev-parse HEAD:sdk/cliproxy/auth/conductor_stream_cancel_snapshot_fork_test.go) == 69e2bb530fd8eb1a8d3cef41b083318f2e7cba8b ]]
[[ $(git rev-parse HEAD:sdk/cliproxy/auth/conductor_stream_observed_failure_fork.go) == 7aa7a842474b8fcde141eb38af1fe42fd22c8cac ]]
[[ $(git rev-parse HEAD:sdk/cliproxy/auth/conductor_stream_observed_failure_fork_test.go) == 4511f8cfddf88fd64f40bc6e173026b3945fdc18 ]]
[[ $(git merge-base HEAD "$upstream") == "$merge_base" ]]
[[ $(git diff --name-only --diff-filter=U) == "$path" ]]
[[ $(git rev-parse ":1:$path") == 5b83dfbd20148bfaf5af9ce8c66fb81e230f11cb ]]
[[ $(git rev-parse ":2:$path") == d0bff87f29720aaf3457151bbf3f52c72b89ed8e ]]
[[ $(git rev-parse ":3:$path") == c25725c24fe8308c37375f10ffe14109c20a0b1b ]]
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
echo 'Applied the reviewed v8.1.17 stream resolution to the exact conflict.'
