# Session handoff — cleanup dependency token work

Date: 2026-12-09

## Repository baseline

The active development phase is P10, focused on Host Adapter transaction safety and VBA error-handling compatibility. The language core remains independent of the user's existing Go Office document engine; Office object models belong behind adapters.

The latest cleanup work establishes conservative phase barriers in `EvaluationContext.Close`. Cleanup callbacks may enqueue obligations into an earlier phase after that phase has already drained. The current implementation stops teardown, preserves the context for retry, and requires a later `Close` call to drain the newly registered work.

Relevant current records:

- `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_QUEUE_PHASE_BACKEDGES.md`
- `docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md`
- `internal/interpreter/context_cleanup_queue_handoff_test.go`

## Next implementation batch

Continue P10-18 with explicit cleanup dependency ownership rather than adding more broad queue predicates without an ownership model.

### 1. Complete the callback-edge inventory

Build a directed matrix of every cleanup phase that can enqueue work into another phase. Include:

- Host leases, enumerators, and rejected transactions
- Class disposal and file streams
- Clone, Variant, Frame, and persistent LValue cleanup
- Context-level Static scopes
- Module Static scopes and module/root Environments

For each edge, record whether it is a forward handoff, same-phase re-enqueue, or back-edge; whether the source callback can run more than once; and which object owns the newly registered obligation.

### 2. Add the missing Static and module-variable regressions

Add failure-injection tests for:

- Context-level Static release callback registering an earlier Host lease or Enumerator obligation.
- Module-variable / module-Environment release callback registering an earlier cleanup obligation.
- Multiple independent module branches where one callback hands off work while another branch has no dependency.
- Retry after the handed-off callback itself fails once.

Assertions must cover callback invocation counts, queue ownership, parent Environment liveness, context closing/closed state, and second-Close convergence. Do not infer success from the first callback returning nil if it registered new work.

### 3. Define a dependency token contract

A token should identify the outstanding obligation and its owner, not merely mirror a queue length. Registration must be atomic with respect to owner teardown. A dependent resource must not be released while any prerequisite token is outstanding.

Required properties:

- Unique identity for each obligation, including retries.
- Idempotent completion and explicit transfer between owners.
- No loss when a callback registers a prerequisite while Close is draining.
- No deadlock or recursive Close when registration occurs from Release callbacks.
- Deterministic error aggregation and retry ordering.
- No premature parent Environment release.

### 4. Replace broad barriers incrementally

Keep the existing conservative barriers as the safety baseline. Introduce token-aware scheduling behind focused tests, phase by phase. Remove a broad barrier only after the corresponding dependency edges have positive, negative, reentrancy, failure, and retry coverage.

## Validation requirements

Recent GitHub Actions runs have reported failed jobs without usable step summaries or downloadable logs. Treat all recent source and test changes as unverified until a runner provides actionable output.

For each implementation batch:

1. Run `gofmt` on changed Go files.
2. Run focused interpreter cleanup tests.
3. Run `go test ./...`.
4. Run `go test -race ./...` where supported.
5. Run `go vet ./...`.
6. Validate Windows native Automation separately.
7. Record exact commands, results, and commit SHA. Never label an unexecuted test as passing.

## Scope guard

Do not add Office document parsing/rendering functionality to GoVBA. The project implements the VBA language runtime and a host adapter boundary; the user's existing Go Office kernel remains the future host integration target.


## Latest continuation — 2026-12-09

Two additional regression areas are now committed:

- `TestEvaluationContextCloseRetainsEnvironmentFailureAndHostLeaseIndependently` covers an Environment-owned object's Close callback registering a Host lease and then either returning an error or panicking. The Host lease itself fails once. The expected three-pass sequence retains both obligations independently and avoids replaying the Environment callback while the Host lease phase is blocked.
- `TestCleanupDependencyRegistryConcurrentRegistrationPreservesUniqueIDsAndOwnerCounts` exercises 256 concurrent registrations across four owners, verifies unique non-zero IDs and exact owner counts, then concurrently completes every token and checks that both the total ledger and owner index drain.

The next implementation batch should move beyond more queue-specific regressions: inventory every owner constant and its phase boundary, then add a registry-level immutable diagnostic snapshot that includes token IDs and owner identity (not just aggregated counts). Use that snapshot to assert that failed obligations retain the same token identity across owner transfer and retries. Do not add a graph scheduler or remove conservative barriers until the token-to-queue mapping is explicit and covered.


### Token diagnostic snapshot implemented

The planned registry diagnostic snapshot is now implemented:

- `CleanupDependencyInfo{ID, Owner}`
- `(*CleanupDependencyRegistry).PendingTokens()`

Snapshots are detached and sorted by stable token ID. The focused regression proves that an owner transfer changes only the owner field, not token identity, and that caller mutation cannot alter registry state.

New coverage also includes concurrent registration (256 registrations over four owners) and concurrent completion. These additions are committed but remain unverified by a Go runner.

Next, build an explicit queue-to-token audit for every `pending*` cleanup slice and map-backed obligation. Where a queue currently stores only a callback or Environment pointer, decide whether its token should travel in the queue entry itself or be held in a parallel identity map. Migrate one owner family at a time, preserving existing retry order and phase barriers.


### Queue-token identity audit — 2026-12-10

The first queue-to-token audit is now exposed through `CleanupDiagnostics`:

- `QueueTokenMismatches` reports missing tokens, tokens absent from the active context registry, owner/queue disagreement, and duplicate attachment across queue entries.
- Queue identity validation compares registry identity as well as token ID. This matters because token IDs are only unique within one registry; two contexts can both legitimately issue token ID 1.
- `TestCleanupDiagnosticsDetectsSwappedQueueTokenOwnership` keeps aggregate queue counts balanced while swapping Host Lease and Enumerator tokens, proving the identity audit catches a defect that count-only checks miss.
- `TestCleanupDiagnosticsRejectsForeignRegistryTokenWithCollidingID` creates same-ID, same-owner tokens in separate registries and verifies that the foreign token is rejected.

Validation note: the GitHub Actions run for commit `ea9719ff75c9a1d01e680ad3b16c9571cb99aac7` completed with failure for both Linux and Windows jobs, but GitHub returned no step summaries and no downloadable logs/artifacts. Treat that run as non-diagnostic; it does not establish whether the source or runner failed. Later commits have not yet produced a retrievable workflow result. Do not claim the new tests pass until a usable runner result is available.

Next batch:

1. Add negative tests for missing tokens and duplicate queue attachment.
2. Audit Environment-owned retry tokens and Module Static cleanup ownership, which are not represented by the ordinary `pending*` queue mapping.
3. Make the diagnostics report queue-to-token mismatches deterministically (stable queue order and entry order).
4. Add a compact invariant assertion helper for tests so every teardown regression can verify no queue/token mismatch remains after convergence.
5. Keep conservative teardown barriers until those owner families have positive, negative, reentrant, failure, and retry coverage.


### Missing and duplicate queue-token regressions — 2026-12-10

The queue identity audit now has explicit negative coverage for two previously untested failure shapes:

- A queued cleanup callback with no dependency token is reported as an untracked entry and a `missing token` mismatch, including its queue and entry index.
- Reusing the same live token in two entries of one queue is reported as a duplicate attachment, including the repeated entry index and stable token ID.

The aggregate queue-count mismatch list is built by the explicit `queueOwners` sequence, and per-entry token diagnostics walk each queue in slice order. This keeps the diagnostic slices stable; the map-valued summary fields remain maps and should be compared by key in tests.

These tests were added through the GitHub contents API. No Go runner output is available yet for the latest commits; formatting, focused tests, full tests, race tests, and vet remain unverified. Next, audit Environment retry and Module Static cleanup ownership instead of broadening queue token checks further.


### Valid Environment retry ownership in retained frame queue — 2026-12-10

A lifecycle-state mismatch was found in `CleanupDiagnostics`: a retained procedure-frame Environment remains in `pendingFrameCleanup` after `Environment.Close` fails, while its stable context token is intentionally transferred from `context:procedure-frame` to `context:environment-retry`. The queue entry is still valid and must not be reported as an owner mismatch merely because the token has entered its retry state.

`recordQueueToken` now accepts `context:environment-retry` for the `procedure-frame` queue only. Other queues and unexpected owners remain strict. `TestProcedureFrameCleanupKeepsTokenIdentityAcrossRetry` now checks the diagnostics snapshot after the first failed Close: the original token ID remains attached to the frame queue and `QueueTokenMismatches` stays empty. The existing swapped-owner test continues to cover genuinely invalid queue ownership.

Latest commits: `1d19ccc` (fix) and `cfe1f61` (regression test). No workflow run is currently associated with the latest push; gofmt, focused tests, full tests, race tests, and vet remain unverified. Next audit should extend environment-token diagnostics to Module Static and module/root scopes without treating a retry-owned Environment token as a queue entry or manufacturing a second token.


### Procedure-frame retry aggregate accounting — 2026-12-10

The previous retry-owner fix also exposed a second diagnostic inconsistency: `QueueTokenMismatches` correctly accepted the retained frame token under `context:environment-retry`, but the aggregate `QueueMismatches` calculation still counted only tokens whose current owner was `context:procedure-frame`. A valid retry therefore appeared as one queue entry and zero dependency tokens.

The aggregate comparison now adds only retry-owner tokens actually attached to `pendingFrameCleanup` (same Context registry and same Environment token pointer). It deliberately does not count unrelated module/root Environment retry tokens, so a retry token elsewhere cannot mask a missing frame token. The frame retry regression test now asserts both aggregate and per-entry diagnostics remain clean after the first failed Close.

Commit sequence: `7a1857c` (accounting fix), `30422e1` (regression assertion). Runtime tests and race/vet checks are still unverified; no Actions run is associated with the latest push at the time of this handoff.


### Isolate frame retry accounting from unrelated Environment retries — 2026-12-10

Added `TestCleanupDiagnosticsDoesNotUseUnrelatedEnvironmentRetryForFrameQueue`. It creates a pending frame queue entry with no token and a separate Environment whose token is legitimately transferred to `context:environment-retry`. The diagnostics must still report the frame queue aggregate mismatch and the missing frame token. This guards the narrow accounting rule introduced in `7a1857c`: only retry tokens attached to the exact retained frame queue may contribute to that queue's dependency count.

Commit: `9fa4c71`. No Go test execution or CI result is available for this commit yet.


### Environment-scope ownership inventory — 2026-12-10

CleanupDiagnostics now exposes Environments, a detached per-registry-slot inventory for Context root Variables (root-variables), registered module Variables (module-variables), module procedure Static scopes (module-static), and context-level procedure Static scopes (context-static).

Each entry reports its slot name, Token presence and ID, current Owner, whether both Environment and Token point to this Context's Registry, whether that token is present in the pending snapshot, and the number of discovered aliases pointing to the same Environment instance. Module and module-Static slots are traversed in sorted order. The inventory deliberately does not treat Environment Retry tokens as ordinary queue entries. Pending status is only asserted when Registry identity matches, avoiding false positives from colliding token IDs in another Context.

TestCleanupDiagnosticsInventoriesEnvironmentScopeAliases covers root/module Variables without tokens, a shared module/context Static Environment, stable token identity, pending state, alias count, and detached-snapshot mutation. Follow-up fixes moved the pending-token index before its first use and restricted pending lookup to the matching Registry.

Commits: a277ef9 (inventory), 05e4989 (test), 45c3a5c (index initialization), 380fdbb (registry-scoped pending lookup), 3b1423d (formatting).

Validation: GitHub Actions run 48354992936 for commit 05e4989 concluded failure on both Linux and Windows, but both job payloads expose empty steps arrays and no actionable log output. Later commits have no associated push run at the time of this handoff. No local Go test, gofmt, race, or vet execution is available; treat the implementation as unverified until a usable runner result is obtained.

Next: add negative coverage for foreign-registry Environment tokens and completed-but-still-attached tokens; then trace Environment slots that are not directly represented by c.Variables, moduleRuntime.variables, or Static maps (including nested/parent scopes) without inventing synthetic queue ownership.


Follow-up CI observation: push run `48355270276` for the handoff commit `4754eb6` also concluded failure on Linux and Windows with empty job `steps` arrays. This remains non-diagnostic runner output, not evidence that tests passed or evidence of a source-level failure. The latest source remains unverified.


### Foreign/completed token boundaries and root-scope correction — 2026-12-10

Added two negative diagnostics tests:
- `TestCleanupDiagnosticsMarksForeignRegistryEnvironmentToken` creates two Context registries whose first tokens have the same numeric ID, then attaches the foreign Environment to a slot in the local Context. The inventory must report the foreign token ID while keeping `RegistryMatch=false` and `TokenPending=false`. This explicitly tests that Registry identity, not ID alone, governs pending membership.
- `TestCleanupDiagnosticsMarksAttachedCompletedEnvironmentToken` completes a token while deliberately leaving its pointer attached to the Environment. The inventory must preserve visibility of the stale attachment while reporting it as non-pending and ownerless.

The inventory was also corrected after tracing `EvaluationContext`: `Variables` is the active/current variable Environment, while `rootVariables` is the project root Environment. They normally alias immediately after construction, but can diverge when the active scope changes. They are now reported independently as `context-variables` and `root-variables`, and alias counts expose the normal shared case. The alias inventory test now exercises distinct current and project-root environments.

Commits: `82fb243` (negative tests), `fac9b90` (cross-Registry ID collision), `fd864f9` (current/root scope distinction), `42e801d` (scope test update).

Validation: no local Go test execution is available. The latest commit has no associated push Actions run in the GitHub response; earlier runs on `4754eb6` and `82fb243` failed on both Linux and Windows but exposed empty job step lists, so their failure reason remains unknown. Do not treat these results as source-level test evidence.

Next: inventory Environment parent chains as explicit retained scopes, and trace the close/reset paths that clear `Variables`, `rootVariables`, module Variables, and Static maps. Add tests proving that failed closes retain the correct slot and successful retries remove it without losing aliases.


### Lexical parent Environment inventory — 2026-12-10

CleanupDiagnostics now traverses the immutable lexical parent chain of every directly registered Environment slot. Ancestors are emitted as `environment-parent` entries, named with their originating slot and depth (for example `context-variables:current/parent[2]`). AliasCount includes these discovered parent references, so a project root Environment can be recognized both as an explicit root slot and as an ancestor of a nested active scope. The traversal does not invent cleanup queue ownership and does not register new tokens.

`TestCleanupDiagnosticsInventoriesLexicalParentChain` builds root -> middle -> leaf, assigns leaf as the active Context Variables Environment and root as project root, then verifies both parent depths and alias counts.

Commits: `17afe44` (parent inventory), `31bf2ea` (parent-chain regression test). No push Actions run are associated with the latest commit in the current GitHub response. No local Go test/gofmt/race/vet execution is available; implementation remains unverified.

Next: trace the actual teardown/reset code for active and root Variables plus module Static/Variables slots, then add lifecycle tests proving that a failed Environment.Close retains the correct slot and a successful retry removes it without dropping other aliases.


### Deterministic Context Static inventory — 2026-12-10

The Context-level `staticLocals` map is now copied into a temporary slot slice and sorted before diagnostics are emitted. Ordering is by procedure name, then `ast.ProcedureKind`; a nil procedure declaration is placed after named procedures. This removes map-iteration nondeterminism, including collisions between Property Get/Let/Set declarations that share a name.

`TestCleanupDiagnosticsOrdersContextStaticSlotsDeterministically` intentionally registers tokens in an order different from declaration-kind order, then checks 20 snapshots against the expected Token ID order (Sub, Property Get, Property Let, nil declaration).

Commits: `4c2e0c0` (deterministic sort), `db45828` (ordering test), `bdeb359` and `3260cb0` (test corrections), `82a23ef` (imports).

Validation: source was reviewed through GitHub file reads, but no local Go toolchain is available in this workflow. No successful Go test result is claimed. Latest Actions status must be checked against the current HEAD before treating CI as evidence.

Latest CI follow-up: push run `48356651064` for commit `22e27e9` also failed immediately on both Linux and Windows with `steps=[]`, `runner_id=0`, and no runner name. This points to a runner/job initialization failure rather than a recorded Go test step, but the available metadata is insufficient to establish the root cause. No source-level pass/fail conclusion can be drawn.


### Stable Static cleanup execution order — 2026-12-10

A teardown audit found that Context-level `staticLocals` diagnostics were sorted, but the actual `EvaluationContext.Close()` loop still ranged directly over the map. This meant diagnostic snapshots were deterministic while real resource Release callbacks could run in randomized order. The Close path now snapshots the slots and sorts them by procedure name, then `ast.ProcedureKind`, with a nil declaration last, before closing each Environment. The sorted snapshot is used only for traversal; successful entries are still deleted from the live registry, and callback-enqueued work remains subject to the existing phase gates.

Added `TestEvaluationContextCloseOrdersContextStaticEnvironmentsByProcedure`, which registers Sub, Property Get, Property Let, and a nil-procedure slot in deliberately scrambled order, then asserts the actual object Release callback order. Also added `TestResetAllModuleStaticLocalsClosesEnvironmentsInStableRegistryOrder`, which inserts modules and Static keys in reverse order and verifies the observed Close order is module-name then key order.

Commits: `203e57f` (ResetAll execution-order test), `f10be4b` (deterministic Context Static teardown), `a649ec1` (Context Close execution-order test).

Validation: no local Go toolchain is available here, so these tests have not been executed locally. Awaiting/inspecting GitHub Actions for the latest commit; previous runs failed before recording any job steps (`runner_id=0`, empty `steps`), which is not evidence of a source test failure or pass.

Latest CI check for this work: run `48357437091` on `74bec9a` completed with Linux and Windows jobs both failing before any step was recorded (`steps=[]`, `runner_id=0`, empty runner name). This is consistent with the earlier runner initialization pattern; it does not validate or invalidate the Go source changes.
