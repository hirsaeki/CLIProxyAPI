# Fork Maintenance Guide

This fork adds release automation, local model overlays, OAuth model availability,
and plugin capabilities that are not all available upstream. The maintenance goal
is to preserve those features while keeping routine upstream merges small and
reviewable.

## Core Rules

1. Treat the current upstream layout as authoritative. If upstream splits or
   relocates a file, port the fork integration to the new layout instead of
   retaining the old implementation.
2. Put fork behavior in fork-owned files. Modify upstream-owned files only at
   narrow construction, lifecycle, or data-flow seams.
3. Never resolve a structural conflict by selecting the complete `ours` or
   `theirs` version without reviewing the fork delta against the merge base.
4. Preserve behavior with focused tests before changing an integration seam.
5. Prefer a small, generally useful upstream hook over a growing fork patch.

## Fork Maintenance and Upstream Compatibility
- Treat upstream file structure and responsibility boundaries as authoritative.
- Keep fork-specific behavior in dedicated fork-owned files whenever possible; changes to upstream-owned files must be limited to the smallest required integration seams.
- Do not retain obsolete upstream monolith implementations after upstream splits or relocates them, and do not resolve structural conflicts by blindly choosing all of `ours` or `theirs`.
- Before patching an upstream-owned file, prefer an existing hook, interface, builder option, or dedicated extension file.
- Keep model availability and native plugin-candidate behavior behind the integration points documented in `docs/fork-maintenance.md`.
- When a small generic upstream hook could eliminate a recurring fork patch, keep the local seam minimal and record the upstream contribution candidate in `docs/fork-maintenance.md`.
- Follow `docs/fork-maintenance.md` for upstream sync conflict resolution, fork-owned file boundaries, and required regression checks.

## Ownership Boundaries

Historical Codex capability tests use the scoped fixture in
`internal/testutil/forkcatalog/` when they require retired model templates.
The helper preserves other current entries and restores the exact prior catalog
with a deferred function before test cleanup. Keep it limited to serial tests
without an active service catalog updater. Do not pin the live refresh step or
replace its complete regression suite with the historical fixture.

Fork-owned files contain the implementation and most tests for fork features.
They may be changed freely when the feature requires it, while still following
the repository's compatibility rules.

For new fork-owned Go files, use a feature-specific name ending in `_fork.go`
(or `_fork_test.go` for tests) to reduce collisions with future upstream files.
Keep any Go platform suffix last, for example `feature_fork_windows.go` or
`feature_fork_windows_test.go`, so build selection remains correct. Other
fork-owned files should use an explicit `fork-` prefix where practical.
Do not rename upstream-owned integration seams or bulk-rename existing files;
rename an existing fork-owned file when a collision occurs.

Upstream owns content-addressed plugin shadow copies and resident native-image
lifetime handling in `shadow*.go` and the platform loaders. Keep the fork's two
Windows integration points limited to the synchronous loader wrapper and host
callback bridge; do not restore the shadow-copy helpers to `loader_windows.go`.
Validate resident host blocks, detached callbacks, source replacement, and shadow
reuse alongside the fork's synchronous-call and Vertex plugin runtime checks.

The Vertex multi-region endpoint regression test is fork-owned:
`internal/runtime/executor/gemini_vertex_endpoint_fork_test.go`. Keep it separate
from upstream's `gemini_vertex_executor_test.go`, including its test function name.
Upstream now supports case-insensitive global and us/eu multi-region endpoints;
use that implementation without a fork production delta and retain the fork
regression for default, trimmed, global, and ordinary regional locations.

Current model-discovery and availability files include:

- `sdk/pluginabi/model_provider_native_candidates.go`
- `internal/pluginhost/rpc_native_model_candidates_test.go`
- `sdk/cliproxy/oauth_model_availability.go`
- `sdk/cliproxy/oauth_model_availability_test.go`
- `sdk/cliproxy/model_registration_extensions.go`
- `sdk/cliproxy/service_plugin_models_test.go`
- `cmd/sync_oauth_model_availability/`
- `examples/plugin/vertex-region-models/`
- `docs/oauth-model-availability.md`
- `docs/vertex-region-model-discovery-implementation.md`

The following upstream-owned files are approved integration seams. Changes in
them must stay local to the listed responsibility.

| File | Allowed fork integration |
| --- | --- |
| `internal/config/config.go` | The `OAuthModelAvailabilityFile` configuration field and source-provenance contract |
| `internal/config/config_load.go` | Advance source provenance only for exact successful loader-owned rewrites |
| `internal/config/config_defaults.go`, `internal/managementasset/updater.go`, `config.example.yaml` | Use the fork Management Center release only as the default source; preserve explicitly configured repositories and existing last-good/fallback behavior |
| `internal/registry/model_updater.go` | Apply the local Google model overlay when loading the startup catalog |
| `internal/registry/catalog_sources.go` | Apply the same overlay before change detection and publication for refreshed catalog sources |
| `sdk/cliproxy/service.go` | Immutable OAuth availability state fields only |
| `sdk/cliproxy/auth/conductor_lifecycle.go` | Preserve canonical file provenance validation for direct `Manager.Register` callers, even though the watcher now uses upstream's conditional registration path |
| `sdk/cliproxy/service_auth.go` | Use the committed/current auth returned by manager reconciliation |
| `sdk/cliproxy/builder.go` | Load and inject the startup availability snapshot |
| `sdk/cliproxy/service_config.go` | Warn when a startup-only availability path changes |
| `sdk/cliproxy/service_models.go` | Pass native candidates through the fork model-registration seam and preserve static-plugin exclusions in compatible-provider branches |
| `sdk/cliproxy/service.go`, `service_lifecycle.go`, `service_executors.go` | Start the shared Vertex public location inventory before request serving and bind one service-owned snapshot source to each native Vertex executor (including rebinds); inventory, validation, and logging implementations remain fork-owned |
| `internal/runtime/executor/gemini_vertex_executor.go` | Delegate the final ordinary service-account HTTP request to the opt-in [regional capacity router](vertex-regional-capacity-failover.md) while retaining native payload, auth and stream handling |
| `sdk/cliproxy/auth/conductor_execution.go` | Respect explicit executor request-stop after recording its native result, as the stream path does, so regional routing does not stack with generic credential retry |
| `internal/runtime/executor/claude_executor_stream.go` | Bound complete native and translated Claude SSE events through the fork-owned helper before appending, preserving failed usage on overflow and observing upstream stream usage before resetting each event |
| `internal/runtime/executor/helps/claude_thread.go` | Apply the same pre-append bounds and drained-buffer release inside the upstream Thread reader; reject scanner errors before terminal parsing or continuity publication |
| `sdk/api/handlers/claude/code_handlers.go` | Construct the fork-owned bounded observer and wrap upstream stream callbacks, including first-chunk preflight before headers |
| `internal/discovery/zeroconf.go` | Keep the host-conflict probe receive buffer large enough for complete mDNS datagrams until the upstream buffer fix lands |
| `sdk/cliproxy/service_executors.go` | Pass candidates to per-auth plugin model resolution |
| `internal/util/gemini_schema.go` | Preserve explicit all-false unions and scope union traversal to schema positions until the generic upstream fix lands |
| `internal/runtime/executor/antigravity_executor_request.go`, `antigravity_executor_tokens.go` | Reject unsupported false schemas after the final payload rules and before generation/count transport |
| `internal/pluginhost/client_guard.go` | Keep native synchronous clients on the caller goroutine while claiming and releasing upstream call-completion hooks exactly once |
| `internal/home/cluster_balance.go`, `cluster_latency.go` | Bind dedicated operation dial and TLS handshake cancellation to the owner context through the fork dial helper |
| `internal/pluginhost/loader_windows.go` | Wrap the native loader with synchronous calls and route host callbacks through the fork bridge |
| `internal/translator/openai/openai/chat-completions/openai_openai_response.go`, `internal/translator/gemini/gemini/gemini_gemini_response.go` | Extract per-event SSE data through the shared fork-owned helper, excluding metadata from same-format payloads |
| `internal/pluginhost/adapters_executors_deframe.go` | Recognize leading SSE `id:` and `retry:` fields and their split prefixes in same-format plugin streams |
| `internal/pluginhost/adapters.go` | Match explicit model-provider identifiers and transport candidate models |
| `internal/pluginhost/rpc_schema.go` | Transport host features and model-provider identifiers over RPC |
| `internal/api/handlers/management/auth_files_v8.go` | Bound OAuth-start and credential-verification control request bodies to 1 MiB while preserving stricter outer limits and error status mapping |
| `internal/api/handlers/management/auth_files_provider_oauth.go` | Restore exact preexisting auth-file bytes, including empty files, when plugin-login batch persistence rolls back |
| `internal/api/middleware/request_logging.go` | Keep deferred error-body capture within the 1 MiB memory threshold when no file-source factory is available; do not limit bytes delivered to the handler |
| `internal/api/response_compression.go` | Reject an unacceptable fallback representation when a supported encoding was selected and identity was excluded |
| `internal/api/server.go`, `server_reload.go`, `server_routes.go`, `sdk/api/handlers/openai/openai_responses_handlers.go`, `openai_responses_websocket.go` | Read WebSocket compression policy from the owning Server at upgrade time rather than process-global state |
| `internal/discovery/browse_queries.go`, `browse_resolver.go` | Enforce known-answer datagram size and use the fork-owned packet index for bounded cache processing |
| `internal/discovery/spec.go`, `types.go` | Preserve received legacy feature hints without adding them to draft-format advertisements |
| `internal/pluginhost/rpc_client.go` | Advertise native-candidate support and preserve model-provider identifiers |
| `sdk/pluginapi/types.go` | Candidate-model and provider-identifier API fields |
| `.github/workflows/{agents-md-guard,pr-path-guard,auto-retarget-main-pr-to-dev,docker-image}.yml` | Exclude `hirsaeki/CLIProxyAPI` from upstream-only contribution policies and Docker Hub publication |

Explicit `ModelProviderIdentifiers` remain authoritative for per-auth model
discovery, even when a plugin also advertises multiple OAuth login providers.
Without explicit model identifiers, use upstream's complete auth-provider lookup
and static/executor fallback. RPC must advertise auth support for either the
singular or plural capability while copying the model identifiers and preserving
native-candidate negotiation. Registration and reconfiguration must advertise
upstream `multi_auth_providers` alongside the fork `host_features`; neither
replaces the other, including when a plugin replies with an older schema.
`rpc_lifecycle_features_fork_test.go` covers the wire keys and entries-only OAuth
metadata combined with explicit model identifiers and native candidates. Keep `multi_auth_model_candidates_fork_test.go`
alongside the upstream multi-portal tests to cover both native and RPC paths.

Adding another upstream-owned integration file requires documenting why an
existing seam cannot support the feature.

The panel uses the latest published, non-prerelease GitHub Release and requires
an asset named `management.html`. Verify that asset on the fork before shipping
the default change. The config default covers omitted or blank repository values;
the updater default covers calls without a usable repository URL. Existing
configs that explicitly pin the upstream panel keep that choice. To opt in to the
fork after its first release, remove the explicit value or set
`remote-management.panel-github-repository` to
`https://github.com/hirsaeki/Cli-Proxy-API-Management-Center`.

Catalog refresh publication now lives in `catalog_sources.go`; the startup loader
in `model_updater.go` is not used for remote, configured local, or embedded-source
refreshes. Keep the overlay hook in both loaders, after validation and before
publication. Do not restore the obsolete updater implementation to retain the hook.

## Fork Branch and Workflow Policy

`main` is the integration and release branch for this fork. Open maintenance and
feature pull requests against `main`; do not automatically retarget them to `dev`.
The existing `dev` branch is retained for historical work, not as a required
promotion stage. Do not merge its unrelated history into `main` to land a fix.

The inherited Docker Hub publisher, AGENTS.md auto-close rule, translator-path
rejection rule, and main-to-dev retarget rule do not run jobs in
`hirsaeki/CLIProxyAPI`. Keep their files and job identifiers with explicit fork
exclusions to minimize upstream merge conflicts and preserve historical check
names. These exclusions do not change upstream behavior in other repositories.
They are not a replacement for reviewing sensitive source or instruction changes.

Keep the four-hour upstream sync, fork GHCR publisher, release builds (including
plugins and the optional OAuth helper), WinGet validation, and on-demand repository
bundle. WinGet publication waits for build validation, not the upstream
translator contribution policy. Preserve its version guard before generation,
generator-level downgrade protection, pre-merge version recheck, and serialized
publication job.

Review workflow changes during every upstream merge. Retain these exclusions and
check for newly introduced upstream workflows before enabling them in the fork.
Deleting inherited files instead can create modify/delete conflicts on a later
upstream change. Repository-level Actions enablement is a separate owner action;
committing these policies does not re-enable Actions.

For changes confined to the three repository-local WinGet manifests, PR CI
validates the manifests with `winget validate` and does not compile Go binaries or
Windows plugins. The classifier uses the actual base-to-head PR diff, not the
branch name; mixed changes, renamed source files, and unknown paths retain the
full build path. The historical `build` and `build Windows plugin (amd64/arm64)`
check names remain registered for release workflows stored in older tags. In the
manifest-only path the amd64 job performs validation, and the other two names are
lightweight Linux checks. A classification error fails those checks.

Jobs have explicit time bounds: PR builds 15 minutes, sync 10 minutes, release
builds 15-30 minutes, and WinGet publication 30 minutes with a 20-minute check
wait. FreeBSD package installation is limited to 5 minutes. PR concurrency can
cancel superseded verification; release concurrency only serializes the same
tag and does not cancel another version's publication. Keep network dependency
steps bounded so a stalled mirror cannot consume a runner for the six-hour
GitHub default.

## Model Registration Contract

The model registration order is intentional:

1. Resolve the provider's native catalog and configuration overrides.
2. Apply the authoritative per-credential OAuth availability snapshot.
3. Apply excluded-model rules.
4. Allow a matching plugin to filter or enrich the native candidates.
5. Apply OAuth model aliases and model prefixes.
6. Do not append static plugin models when an authoritative OAuth availability
   entry exists.

Keep the caller's immutable configuration snapshot through plugin discovery,
including native candidates and cached Antigravity catalogs. The per-auth
`WithConfig` registration path must not reacquire current configuration for
exclusions, aliases, OAuth settings, or forced prefixes midway through a batch.
`model_registration_config_snapshot_fork_test.go` covers these integration seams
with different captured and current configurations. Upstream's global-exclusion
fence must still reject obsolete exclusions; captured aliases, settings and
prefixes remain consistent when the exclusion policy is current.

Upstream config commits clone the caller's input before assigning connection-pool
generations. `service_config_sync_fork_test.go` checks the shared service/commit
snapshot, caller isolation, availability warning and stale-probe cancellation;
do not require the committed snapshot to reuse the caller's pointer.

Keep the entry-captured publication fence through all three plugin paths and the
cached Antigravity fallback. Do not reacquire the registry epoch after runtime
reads or plugin discovery. A plugin-returned auth update may refresh the fence's
auth inputs only after the upstream conditional identity update succeeds; its
original registry epoch must survive. `model_registration_publication_fork_test.go`
covers newer publications, handled-empty results, cached fallback, re-registered
auth identities, and publication from an auth-update hook without sleeps.
Propagate upstream's handled/publication result through plugin-only, native and
cached Antigravity discovery. A rejected result must reach the completion pass,
which recomputes once from the latest auth instead of publishing stale models or
leaving a client empty after an in-flight plugin save. Static plugin models remain
subject to upstream exclusions and the authoritative OAuth availability guard.

Providers without a native catalog must still allow plugin model discovery with
an empty candidate list. OAuth availability is startup-only: a configured
missing or invalid file prevents startup, and a path change requires restart.

RPC schema upgrades must preserve both the fork model-provider identifiers and
upstream request-interceptor body-delivery capabilities. Keep the schema-v7
omit-body negotiation (including frontend-auth aliases) and schema-v8 body-patch
gating unchanged; transport identifiers with a copied slice and continue
advertising native-candidate host support. Schema v7 must not acquire patch
adapters advertised by a newer capability set. The combined registration
regression is `internal/pluginhost/rpc_schema_merge_fork_test.go`.

The response-compression and discovery corrections above are generic upstream
contribution candidates introduced while reviewing schema-v7 integration. No
existing extension hook controls response commitment, WebSocket upgrade policy,
known-answer packetization, or cache admission, so keep these integration seams
small and remove them when equivalent upstream fixes land. Keep packet-local
cache indexing in its fork-owned helper and regression tests in `_fork_test.go`
files. Legacy discovery features are receive-only compatibility data. Preserve
the upstream no-supported-encoding passthrough policy; the response guard only
changes an unacceptable fallback after selecting a supported compression codec.
Keep upstream encoder pooling and its lower-memory zstd options. If pooled encoder
creation fails, preserve the identity-exclusion guard before falling back to the
original response; `response_compression_pool_failure_fork_test.go` covers both
codecs with identity allowed and forbidden.

The Responses and image SSE accumulators use the fork-owned
`sse_json_scan_fork.go` to incrementally track JSON string boundaries when a
fragment starts with an SSE-looking field. Reset this state whenever pending
bytes are cleared or a frame prefix is consumed. This removes repeated scans
from the string-boundary guard, not from every framing/validation pass. Keep
parity tests against the stateless guard and both accumulators' reset coverage;
remove the seam when upstream provides equivalent incremental tracking.

## Upstream Sync Procedure

1. Start from a clean fork branch and fetch both `origin` and upstream.
2. Record the fork head, upstream head, and merge base.
3. Inspect fork-only changes with `git diff <merge-base>..HEAD` before merging.
4. Merge upstream without committing automatically when conflicts are expected.
5. For an upstream file split, restore the upstream version and port only the
   documented seam to its new responsibility file.
6. Inspect automatically merged former monoliths as carefully as textual
   conflicts. A clean textual merge can still leave duplicated or misplaced
   declarations after a split.
7. Run the focused fork regression tests before broad repository tests.
8. Review the final diff against upstream and confirm that fork behavior remains
   concentrated in fork-owned files and documented seams.

The scheduled sync workflow intentionally fails on conflicts. Resolve the merge
locally, test it, and push the resulting merge commit; do not weaken the workflow
to hide conflicts.

The owner can also open a new Issue in `hirsaeki/CLIProxyAPI` with the exact,
case-sensitive title `[sync-upstream]` to request the same sync. Only Issues
authored and opened by `hirsaeki` are accepted; edits, reopened Issues, comments,
and other users cannot request a sync. The body is ignored, including any refs,
tags, repository names, or commands. Issue-triggered sync checks out trusted
`main` and uses the existing upstream detection and release behavior. Rerunning
an Issue-triggered job also requires `hirsaeki` as the triggering actor.

The read-only Issue authorization job has no checkout or sync token. Only an
authorized sync enters the shared concurrency group, so rejected Issues cannot
replace a pending scheduled, manual, or owner-requested sync. The four-hour cron
and manual dispatch remain available; this alternate entry point does not fix
or diagnose missed scheduled runs. Validate the gate without opening a real
trigger Issue with `python3 scripts/tests/fork-sync-issue_test.py`.

## Required Regression Checks

For model availability or plugin candidate changes, verify at least:

- valid, missing, malformed, and unsupported availability documents;
- authoritative Claude and xAI OAuth model filtering;
- API-key and unmatched-credential fallback to the native catalog;
- exclusion and alias ordering;
- native Vertex candidates passed to a matching plugin with metadata intact;
- plugin-only providers receiving an empty native candidate list;
- plugin ABI/RPC feature negotiation and candidate cloning;
- Windows synchronous plugin calls and callback lifetime tests.

After focused tests, run:

```bash
gofmt -w .
go test ./...
go build -o test-output ./cmd/server && rm test-output
```

## Upstream Contribution Candidates

The upstream bbolt envelope encoder copies into a fresh allocation before
returning it. `kvstore_nocopy_review_fork_test.go` records that exact one-write
ownership review for the existing no-copy guard without changing its scanner or
count assertions. `envelope_ownership_fork_test.go` verifies source preservation
and non-aliasing in both directions, including caller capacity that could be
reused. Retire the fork review entry when upstream records the same write.

Upstream now captures the streaming log queue and writer at worker launch and
owns panic-safe, idempotent request-log finalization. The duplicate fork production
seam in `internal/api/middleware/response_writer.go` is retired. Keep
`response_writer_worker_lifetime_fork_test.go` to verify delayed workers drain
their captured queue after the owner's fields are cleared, alongside upstream's
handler-panic finalization regression. The separate 1 MiB no-file-factory request
capture bound and per-server WebSocket compression policy remain necessary.

The highest-value upstream contribution is a generic per-auth model candidate
resolver seam. It should let a model provider receive the native candidates and
return a filtered or enriched list without requiring provider-specific logic in
`Service.registerModelsForAuthWithCache`.

Upstream now records the source hash of the bytes actually parsed by the config
loader and serializes watcher reloads. This supersedes the fork's temporary
observed-hash acknowledgment fix. The remaining watcher seam rejects an empty
parsed snapshot by its source hash: a concurrent save may truncate the file after
the initial nonempty hash read but before the loader's separate read. Checking
the file again would miss this race if the save has already restored it. This
preserves the existing empty-file-ignore policy without changing startup loading
or accepting an empty snapshot as applied; it does not reject arbitrary nonempty
partial YAML. The generic empty-snapshot guard is an upstream contribution candidate.
Keep the deterministic callback-write and empty-second-read regressions in
`internal/watcher/config_reload_hash_fork_test.go` alongside upstream's
management-save, hash/load ordering, and concurrent-reload tests. The runtime-only
config source hash is separate from the fork's auth-file snapshot provenance;
both protections must survive future syncs.

The loader's bcrypt and legacy-layout writebacks can change the file before the
management handler receives the loaded snapshot. Retaining only the pre-write
hash makes the handler reject that snapshot; a management save before the next
reload can then overwrite the external edit with old state. The loader advances
provenance only to its exact successful transformation of the originally parsed
bytes. It never acknowledges an arbitrary later read, and layout cleanup advances
provenance only when its input matches those represented bytes. Keep the
normalization/publication and stale-rejection tests in
`config_source_rewrite_fork_test.go`. This generic loader correction is an upstream
contribution candidate; remove the production delta when upstream adopts it.

The AI Studio thinking-level and Antigravity Interactions executor tests require
known level-capable models, even after those model IDs leave the rolling catalog.
Their only local changes register deterministic capability fixtures through
`internal/runtime/executor/thinking_level_fixture_fork_test.go`. These generic
upstream test corrections preserve every assertion and avoid changing production
thinking behavior, model catalogs, or local overlays. Remove the helper and its
two call sites when upstream makes the tests independent of catalog retirement.

The Vertex synthesized-auth model test writes its source fixture into a temporary
file before registration. The fork's new-registration provenance fence must be
able to validate the same bytes supplied to the synthesizer. Keep the production
fence and all alias assertions; this test-only fixture correction can be removed
when upstream adopts it.

Upstream now closes the Git-store corruption fixture's repack repository before
deleting packfiles and verifies corruption through a newly opened repository.
Use the upstream implementation without a fork test delta; it supersedes the
fork correction for go-git's cached handles keeping unlinked packs readable.
Preserve every fail-closed recovery and file-preservation assertion.

Upstream now owns the request-read barriers in all three WebSocket
keepalive-during-upload fixtures. Use its `payloadReceived` synchronization and
idempotent hook signals without a fork test delta. Preserve the Pong-during-write
assertions, wait for the complete request before the terminal response, and keep
the server connection alive until the test completes. CI repeats these tests with
the race detector to protect the ordering under scheduler contention.

The WebSocket retry-bind test assigns server connection ordinals before sending
the upgrade handshake. This prevents a fast retry from being mistaken for the
connection the fixture intentionally closes. The test-only correction retains
all lifecycle and connection-count assertions and changes no executor behavior.

Local HTTP interrupt eligibility must end before a terminal response becomes
visible to a WebSocket client, rather than waiting for the upstream data channel
to close. A later `response.created` reopens eligibility for the next turn.
This temporary generic fix belongs in the response forwarder because it owns
publication ordering; service and plugin registration seams cannot enforce it.
`openai_responses_interrupt_lifecycle_fork_test.go` verifies completed, done, and
incomplete events while both source channels remain open, including next-turn
reactivation. Upstream now owns this behavior through `deactivate` and
`reactivate`, preserving turn ownership and already-claimed interrupt frames.
The duplicate fork calls have been removed; keep the fork regression coverage.

The upstream contribution-policy workflows could support a configurable opt-out
for maintained forks. Until then, keep the repository-specific job exclusions
small. The existing same-repository `automation/winget-*` exemption inside the
retarget script remains for compatibility outside this fork.

Until such a hook is accepted upstream:

- keep `model_registration_extensions.go` as the fork-owned policy boundary;
- keep call-site changes in upstream-owned service files minimal;
- avoid adding sidecar knowledge to `internal/pluginhost` or provider executors;
- update this section when a recurring patch can be removed or submitted
  upstream.

If upstream accepts an equivalent hook, migrate the fork implementation to it,
remove redundant call-site patches, retain the behavior tests, and update the
ownership table in the same change.


### Explicit all-false schema unions

The upstream union cleaner can erase `anyOf: [false]` or `oneOf: [false]`,
turning an unsatisfiable schema into a permissive one. There is no extension hook
inside that cleaner, so the fork keeps a narrow preservation guard and schema-only
union traversal in the existing function. Supporting logic and regressions live in
`gemini_schema_false_fork.go` and its test file.

Preserve the original union object, including either all-false sibling, so JSON
Schema carriers and the tool-search object-root path retain its semantics.
Transport representability does not guarantee that every upstream model accepts
an impossible schema. Antigravity's compatibility path conservatively rejects
false schemas locally with HTTP 400 rather than broadening them or sending an
unsupported native Schema value. Its validation runs after payload rules, does
not rewrite their output, and covers generation, streaming/rebuilt requests and
counting. The generation path validates the replayable HTTP body at the request
construction seam, after the upstream byte or Doc finalizer has finished. The
fork-owned request helper synchronously validates a `bytes.Reader` snapshot
without consuming or copying its transport bytes; an unexpected writer shape or
another replayable reader falls back to validating a body copy. The count-token
path validates finalized payload bytes after request construction, before logging
or transport. Neither path reruns payload rules. Schema helpers use the existing
JSON compatibility utilities and preserve ordered, duplicate-key traversal rather
than depending on concrete parser result types.

Claude's bounded event storage and line parsing live in the fork-owned
`claudeSSEStreamStateFork` wrapper in `stream_buffer_bounds_fork.go`. It embeds
upstream's unchanged state and delegates JSON classification to that state, so
new refusal/error fields remain authoritative. The live handler uses the bounded
wrapper; its upstream `eventData` slice stays empty. Keep the upstream observer
methods intact rather than reintroducing bounds into their state layout.

First-chunk preflight must not observe accepted bytes or commit headers. The
upstream first-chunk path then observes accepted bytes once through the bounded
wrapper. Later chunks use the options wrapper, which invokes upstream's original
terminal-error callback on overflow before `ChunkError` cancels. This preserves
upstream logging and duplicate-error suppression while withholding rejected
bytes. Preflight reuse is scoped to the exact slice consumed once by the
synchronous callback; it is cleared on observation, flush, rejection, and callback
exit. Do not mutate those bytes or parser state before observation. Keep callback-delegation, observer-parity, multiline, boundary, flush, and
rejection regressions; never add an unbounded parallel buffer or observe a
payload twice.

JSON-shaped conversation data and native response
`additionalProperties: false` remain unaffected. This is an upstream contribution
candidate; no general schema satisfiability solver is introduced. The existing
approximate `allOf`/conditional reductions are outside this narrow union-rewrite
fix and may still simplify constraints before union cleaning.

Upstream now owns the HTTP-interrupt fixture's cancellation channel and
idempotent signal, so the duplicate fork test delta is retired. Keep its atomic
cancellation assertion and cancel-before-incomplete-frame regression alongside
the separate fork terminal-event lifecycle tests. CI repeats these tests twenty
times with the race detector.

The server WebSocket reauthorization fixture joins its hijacked request handler
before temporary-directory cleanup, preserving all authentication assertions
while allowing request logging to finish. The targeted OAuth registration
fixture uses pending in-memory Kimi, xAI, and Meta services and joins their
cancellation before restoring factories; it must not restore a global HTTP mock
while device polling is still active. These are fork-owned test helpers, not
production authentication or transport changes. Retire them when upstream owns
equivalent deterministic cleanup.

The fork SSE-overflow fixture captures usage only for its own unique auth ID.
The shared asynchronous usage dispatcher may deliver queued records from other
tests after plugin registration; those records must not displace the overflow
record or satisfy its failure-status and buffered-token assertions.

### Persisted auth and queued file snapshots

An unversioned file snapshot can be consumed after a newer management save but
before its post-persist hook. Previously the old snapshot replaced the manager
and advanced its generation, causing that hook to reject the saved state.
`persisted_auth_ordering_fork_test.go` reproduces the completed ordering without
sleeps; the original concurrent Issue6559 assertions remain unchanged.

Upstream now owns canonical file-snapshot provenance, synthesis binding, watcher
equality, and replacement-update validation. Use that single mechanism rather
than retaining the fork's raw-byte marker: formatting-only rewrites must not
create spurious updates or reject current snapshots. The fork's
`SetSourceFileSnapshot` API delegates to upstream `BindFileSnapshot` for compatibility.
The redundant `auth/types.go` and synthesizer production deltas are removed.

Use upstream's `RegisterFileSnapshotIfAbsent` for watcher-driven new auths.
It checks existence and file freshness under one mutation gate, returning the
current auth for update if a registration raced, or requesting a reread through
the service when a stale snapshot is discarded. Direct `Manager.Register`
callers still need the fork's freshness guard under the same gate, before
generation/registration-epoch changes or persistence. Both paths use upstream
`FileSnapshotMatchesDisk` and accept formatting-only rewrites. Runtime commits
clear the observation marker.

Service model registration uses the manager's returned committed/current snapshot,
including rejected updates. Executor binding occurs only after reconciliation,
so rejected plugin snapshots cannot remove a current compatibility executor.
Stale-generation inputs return before executor side effects. Keep this ordering
when adopting upstream's same-generation early return and completion retry.

No source bytes or digest are logged or serialized. File I/O stays outside the
manager mutex, and plugin parsing never runs inside the mutation gate. The guard
serializes manager-mediated changes for the same auth; it does not lock out
arbitrary external file writers. Regressions cover real save ordering, accounting,
clone/serialization behavior, canonical formatting equivalence, and
full-scan/single-file/plugin synthesis paths. Retire the remaining Register seam
when upstream adds equivalent validation to direct registration.

## Claude SSE event bounds

The scanner's per-line limit does not bound an event containing many short lines.
Keep the 50 MiB whole-event limit in `helps/claude_sse_limit_fork.go`, matching the
existing scanner ceiling. Native and translated executor paths must reject before
appending, report failed usage, close the body, and skip successful continuity
publication. The handler observer uses a single bounded data buffer plus a bounded
partial line; per-line slices would retain unbounded allocation overhead. Completed
line/event buffers above 64 KiB are released rather than retained for a long-lived
stream; small buffers remain reusable. Its
fork-owned helper rejects the first chunk before committing headers and later
chunks through the existing `ChunkError` hook. A withheld chunk must not advance
written-newline or terminal state. Overflow emits one sanitized error, never a
synthetic successful terminator. These narrow upstream-file seams are needed
because the existing scanner and forwarder hooks alone do not bound parsing state.

`TestClaudeExecutorSSEEventLimitFork` exercises native and translated overflow, with
and without Thread requests, while the upstream stays open, including body closure
and failed token accounting. The
fork-owned helper/handler tests cover exact limits, resets, many short lines,
unterminated lines, first-chunk handling, and single-error cancellation. Keep these
alongside the upstream multiline, truncation, and terminal-state regressions.

Upstream's Thread reader now runs before the executor scanners. Its internal event
and deferred-completion buffers must use the same pre-append limit and release
large drained buffers. Propagate scanner failures before parsing a partial terminal
event, so a failed transport cannot publish a successful Thread profile or routing
state. The outer scanners cannot enforce these guarantees after the inner reader
has buffered or committed state. `claude_thread_bounds_fork_test.go` covers partial
terminal transport failures, callback/profile suppression, and drained-buffer
release. Retire these narrow helper seams when upstream supplies equivalent
behavior, retaining the regressions.

## Native plugin completion and Home cancellation

The synchronous native plugin path cannot use the guard's worker goroutine: the
Windows ABI and host callbacks require caller-goroutine execution. Claim upstream's
call-completion hook before either dispatch path and defer its execution in the
synchronous path, including error and panic exits. Cancellation or the adapter's
fallback must not release decoded-auth body slots before the native call finishes.
`client_guard_finish_fork_test.go` covers same-goroutine execution, exactly-once
completion, cancellation, panic, errors, and rejected calls. The loader seam cannot
perform this lifecycle work because the guard owns acquisition and completion.

Upstream owns Home's established-connection cancellation wrapper and its TLS close
ordering fix. Keep that implementation instead of a parallel fork transport
registry. The dedicated rebalance and latency dial paths still need owner-bound
TCP/TLS establishment: Redis may supply a detached dial context, and its default
TLS dialer does not honor that context. The fork-owned helper uses the existing
context-aware plugin sync dialer without adding post-connection deadlines. These
local transport fixes do not change the Home wire protocol or require a matching
CLIProxyAPIHome server change. Retire the two construction seams when upstream
provides equivalent owner-bound handshake cancellation.


## OAuth start validation

Plugin-login batch rollback must distinguish an empty preexisting file from an
absent file. Use the captured existence flag to restore exact bytes and prevent
the file token store from replacing that restoration with runtime metadata.
The rollback helper owns both operations, so no existing external hook can
preserve this invariant. `plugin_login_rollback_empty_fork_test.go` covers absent
and existing runtime auth, a handler without a manager, and concurrent winners.
Retire these two guards when upstream provides equivalent empty-file handling.

Keep the `StartOAuthV8` JSON request bounded to 1 MiB, including plugin-specific
metadata. Oversized bodies receive HTTP 413 before parsing or provider dispatch,
even when the optional global request limit is disabled; a stricter configured
global limit still applies. This is an endpoint-specific resource bound, not a
change to credentials, login permissions, or stored proxy configuration.

The minimal seams in `auth_files_v8.go` also let a blank domain fall back to the
channel alias while preserving nonblank-domain precedence and type validation.
`auth_files_devin_oauth.go` checks its receiver before taking a configuration
snapshot so a nil receiver returns the existing configuration error. These
upstream contribution candidates have fork-owned regression coverage in
`oauth_start_validation_fork_test.go`; retire redundant seams when upstream
adopts equivalent validation.

### Home heartbeat retry fixture compatibility

The blocking-scope failover fixture in `sdk/cliproxy/service_executionregistry_test.go` uses the same three-initial-retry observation budget as upstream's adjacent failover tests. Upstream `ce433b37` introduced a 0.5–1 second first retry after heartbeat detection, so the former one-second total budget could reject correct behavior. The fixture keeps the resource blocked through replacement acknowledgment and additionally rejects any drain throughout that interval; cleanup releases it even after a test failure. No production retry or lifecycle behavior is changed. This small test seam is an upstream contribution candidate.

## Plugin SSE metadata framing

Same-format plugin streams may begin with `id:` or `retry:` before their data
line. The deframer's initial and buffered detectors share the same complete/partial
field recognition, including colonless empty-value fields terminated by LF or
CRLF, so arbitrary HTTP chunk boundaries do not leak framing into the
translated payload. No outer hook can reconstruct bytes already emitted by the
parser. `executor_sse_metadata_fork_test.go` covers coalesced events, every split
position, bytewise delivery, LF/CRLF boundaries, same-format adapter output, and
metadata-like bare payloads. EOF/error flushing retains the terminator of a
field-only metadata line, without treating genuine bare field names as SSE. The same-format OpenAI/Gemini translators then use
`common/sse_payload_fork.go` to extract only data lines, including metadata-led
terminal markers, while dropping metadata-only frames and preserving bare input.
This companion seam is required because detecting event boundaries alone leaves
metadata in the translated payload. Retire these upstream contribution candidates
when upstream provides equivalent framing and payload normalization.

### Codex refresh receipt review regressions

Keep refresh-grant coalescing global across authoritative journals: splitting the
singleflight key by journal could consume the same one-use grant twice. The
fork-owned `refresh_journal_shared_fork.go` records a successful shared result in
each caller's journal before returning, without overwriting existing pending
claims. This shared-journal seam remains a fork contribution candidate.

Upstream now supplies the cancellation-independent receipt context and the
macOS probe error wrapping that preserves `ErrSIWCRefreshDeferred`. Use the
upstream implementations without the former fork patches. Keep the fork receipt
and Darwin regressions: they verify that completed rotations survive caller
cancellation and that an unavailable power-state probe causes no token request
or retry. The macOS Codex refresh CI job also covers these guarantees.
