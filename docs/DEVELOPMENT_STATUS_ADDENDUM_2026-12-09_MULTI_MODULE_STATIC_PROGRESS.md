# Development status addendum — multi-module Static partial progress

Date: 2026-12-09

## Completed

- Reordered the mixed Static cleanup regression so deterministic module sorting closes the successful module first and encounters the injected failure in the later module.
- The test now uses cross-module aliases for both successful and failed Static Environments, plus context-level procedure Static aliases.
- Stable ordering closes the successful Environment first; its aliases are removed from every Module and Context registry. The later failure retains all of its aliases and both parent module environments.
- Retry closes only the failed Environment, removes all remaining cross-module aliases, and then closes both parents.
- Test commits: `47167e0f` (partial progress ordering), `fb7576b4` (cross-module aliases), `ac7a2e19` (retained-alias assertion correction), `a1844c59` (all aliases cleared after retry).

## Verification

- Latest test commit `a1844c59` has no workflow/status record. The earlier workflow #17889 was re-run (attempt 2); both jobs failed almost immediately, with empty step lists and unavailable BlobNotFound logs. This points to a CI execution/diagnostic problem but does not prove the code passes. Local Go test execution is unavailable in this task context.

## Next

- Add an explicit case with multiple aliases for the earlier successful Environment and the later failed Environment, including a cross-module alias, to verify the partial-progress cleanup removes all aliases globally.
- Continue investigating unavailable GitHub Actions logs and obtain usable Go 1.23 test output.

## Follow-up — multiple aliases across partial progress

- Added `TestResetAllModuleStaticLocalsRemovesAllAliasesAfterPartialProgress`.
- The regression registers multiple aliases for both a successful and a later failing Static Environment across three modules, plus context-level procedure Static aliases.
- It verifies that partial progress removes every alias of the successfully closed Environment, preserves every alias of the failed Environment, and removes all remaining aliases after retry.
- Test commit: `d4e72c0aa92b5f1a1cc147c3917b7010f0091b9e`.
- Validation is pending: the GitHub contents API can commit the regression, but this session has not executed Go tests. Do not treat the test as passing until focused, race, and full-suite runs produce actionable results.

## Follow-up — deduplicate shared cleanup diagnostics

- Corrected both module-scoped and all-module Static reset paths so a shared Environment contributes its cleanup failure only on its first visit.
- Additional aliases remain registered after failure for retry; they no longer duplicate the same underlying failure in the returned joined error.
- Added `TestSharedStaticCleanupFailureIsReportedOnceAcrossAliases`, covering duplicate aliases within one module, cross-module aliases, and the Context procedure-Static registry for both reset APIs.
- Implementation commit: `7429ba022adaa3f8b7cc9db6dde768b6598cd494`.
- Regression commit: `eabf054e6b1b8baf2ee256fdb751ffd4c3f1e0b4`.
- CI/test execution remains unverified in this session; the latest Actions runs have been failing before exposing job steps/logs, so no passing result is claimed.

## Follow-up — shared Static cleanup coordinator

- Extracted the duplicated module-scoped and context-wide Static cleanup loops into `resetModuleStaticEnvironmentEntries`.
- Both public reset APIs now share the same deterministic key ordering, shared-Environment deduplication, alias removal/retention rules, and Host-cleanup handoff behavior.
- The coordinator retains the selected module pointer for the module-scoped pending check, avoiding a second registry lookup while evaluating completion.
- This is an internal refactor: public API behavior remains unchanged; module reset checks only its selected module, while reset-all checks every module.
- Implementation commits: `f96814146d16ab6d66b5b0bf4211f1e07553ba26` and `a0f34d9ff9f84b57d8103b85231dc08897a767da`.
- CI for the previous coordinator commit failed with jobs exposing no steps/logs through the available GitHub Actions endpoints. The latest commit's CI run is queued at the time of this update; test, race, vet, and Windows results are not yet verified.

## Follow-up — Cleanup Dependency registry integrity validation

- Added `CleanupDependencyRegistry.Validate()` and the `ErrCleanupDependencyInvariant` sentinel.
- Validation checks that every pending token has a valid stable ID, points back to the registry, is incomplete, has a non-empty owner, and is not newer than the registry's ID watermark.
- It reconstructs owner counts from the token ledger and verifies the owner index has neither missing, stale, zero, nor mismatched entries. It also verifies the sticky ID-exhaustion state.
- Added tests for registration → ownership transfer → completion, nil registry handling, and deliberate owner-index drift.
- Commits: `c8f055af7076ba1801c9320dd42e9e9039ebe765`, `48e1a4fdb166cf1deab12fbea1bccc9da552215d`, `0649d14ce2ac25eca5524bfc9d55371af8b0cc23`.
- Validation is not yet confirmed by CI. Recent Actions runs fail immediately and GitHub returns empty job steps; downloading the job logs also returns BlobNotFound, so no Go test, race, vet, or Windows result can be asserted.

## Follow-up — expose dependency-registry integrity in context diagnostics

- Extended `CleanupDiagnostics` with `DependencyInvariantError`.
- Every diagnostics snapshot now runs the registry's read-only `Validate()` and exposes an invariant violation alongside the pending-token snapshot. This makes ledger/index drift visible to callers without requiring access to internal registry fields.
- Added `TestEvaluationContextCleanupDiagnosticsExposesDependencyRegistryInvariantFailure`, which deliberately corrupts the owner index and verifies the context-level diagnostics surface the invariant sentinel while preserving the token-ledger snapshot.
- Commits: `97cd37eb5e631456cb55edc0fef1e6b6b1bf38cf`, `be8e2a133ae01d5b7ed2b734b0f922cb2bca6638`.
- The validation field is nil for a healthy or absent registry. Validation is read-only and does not attempt automatic repair.

## Follow-up — stricter dependency ID watermark validation

- Context cleanup diagnostics now expose `DependencyInvariantError`, populated from the registry's read-only `Validate()` result. Callers can inspect integrity drift without reaching into private registry fields.
- Tightened the ID watermark invariant: `exhausted` must be true if and only if `nextID` has reached `math.MaxUint64`. This detects both premature exhaustion and a missing sticky exhaustion flag that could otherwise permit ID wraparound.
- Added context-level diagnostic coverage and tests for both inconsistent watermark states.
- Commits: `84641f5aa8bb69df4bcc09d9a0ab116f33a786d7`, `1c2b4baf8421a347579f6115cfaaf220b26a15eb`.
- Latest Actions run `48272642811` reports both jobs failed but provides neither step metadata nor downloadable logs (`logs_url: null`). No test result can be verified from that run.

## Follow-up — atomic cleanup dependency diagnostics

- Added `CleanupDependencyRegistry.Snapshot()`: it returns an ID-ordered, detached token snapshot and validates the owner index / ID watermark while holding one registry lock. On invariant failure it still returns best-effort token ownership data alongside the error.
- Refactored validation into a lock-held helper and reused a lock-held token snapshot helper. Existing `Validate()` and `PendingTokens()` APIs remain available.
- Updated `EvaluationContext.CleanupDiagnostics()` to consume the atomic snapshot, eliminating the previous gap between separately locking token enumeration and invariant validation.
- Added concurrent transfer/snapshot stress coverage (32 tokens, repeated ownership transfers and 300 diagnostic snapshots) and coverage that corrupt registries still return useful token data with the invariant error.
- Commits: `9c232fc816c490335827398943fb4a1a8cb202f4`, `8a087895fb5dc9f19e73dfec11ae1834fe2bdeb5`, `59f7c5723f43e0b2a9367bd71d4b835fab7d269a`.

## Follow-up — reconcile cleanup queues with dependency tokens

- Added the public diagnostic record `CleanupQueueMismatch` and `CleanupDiagnostics.QueueMismatches`.
- Context diagnostics now compare each tracked queue's retained entry count with the dependency-token count for its corresponding owner: host lease, enumerator, transaction, clone rollback, Variant, procedure frame, and persistent LValue.
- Reports both directions of drift: queue entries without tokens (including token-registration degradation) and tokens whose corresponding queue has no retained entry.
- Mismatch records are emitted in a fixed queue order and are detached as part of the diagnostics snapshot.
- Added a regression test that injects both a queue-only obligation and an orphan token, checks exact counts/order, and verifies snapshot isolation.
- Commits: `943cffdf5d1c45ce85cc4cb27861d0ffb9c6960b`, `6bf60e3702e0b38b541c0ad3dfabe32ad535cc41`.
- Note: queue/token equality is an audit signal, not a cleanup gate. Registration failures intentionally leave queue entries as the fallback ownership record and are surfaced alongside this mismatch.

- CI check after these commits: Actions run `48273224215` completed with both Go 1.23 jobs marked failed. The Jobs API returned empty step lists; downloading either job log returned Azure `BlobNotFound`. This is insufficient evidence to attribute the failure to source code or to claim the tests passed.

## Follow-up — identify the tokens retained by each cleanup queue

- Extended `CleanupDiagnostics` with `QueueTokenIDs` and `QueueUntrackedEntries`.
- Each tracked queue now reports the stable IDs of its retained dependency tokens. Callers can join these IDs to `PendingDependencies` to identify which exact ledger entries back a queue.
- Queue entries without a token are counted separately, making registration-degraded fallback ownership explicit rather than exposing only aggregate queue/token mismatch counts.
- Procedure-frame token lookup is guarded by the Environment's cleanup-token mutex and only reports a token attached to this context's registry.
- Added tests for untracked fallback visibility, token-ID correlation, and detached token-ID slices.
- Commits: `bcfe9035b6a23eb2070aae8059e22a1e4554ba43`, `aad6108c450b73119ab2fe08a193f6fda93c9cbf`.

- CI follow-up for commit `f45320edb310`: run `48273576518` again reports both jobs failed, but the Jobs API exposes no steps and the run has no uploaded diagnostic artifacts. This remains an execution/diagnostic gap; source tests and race checks have not been independently verified in this session.

## Follow-up — bounded cleanup dependency lifecycle history

- Added `CleanupDependencyEvent` records for successful registration, successful owner transfer, successful completion, rejected stale/invalid-owner transfers, and repeated/invalid completion attempts.
- Events carry a monotonic per-registry sequence, stable Token ID, action, source/destination owner, and rejection reason.
- Registry retains only the latest 256 events. `Events()` returns a detached snapshot; `CleanupDiagnostics.DependencyEvents` exposes that history to callers.
- Added tests for event order and owner transitions, rejected-transfer reason, repeated completion, snapshot isolation, bounded retention, and Context diagnostics integration.
- Commits: `6d059b5f862b8de4a958c9b5f474ae79d920d9dd`, `671116f5d81e7e3a2a259450b5a7ca9dc5f0bb27`, `8c769801bc981fbd2a20b2c7f8156c9f97987b27`, `ec289271c3644bf5fff0955bc53023556105a968`, `865e85877fdb8dcd0e8f6e3f1d3cd8d0a8e80446`.
- Event history is intentionally bounded and records dependency-ledger transitions, not arbitrary callback retry internals. Retry attempt/error instrumentation belongs at the cleanup callback execution boundary, where the actual callback result is known.

- Atomicity follow-up: added `SnapshotWithEvents()` so pending Token ownership and lifecycle events are copied under the same registry lock; `CleanupDiagnostics` now uses this single snapshot rather than two separately locked reads.
- Added a concurrent transfer/snapshot regression test asserting the latest event destination always agrees with the token owner in the same snapshot.
- Commits: `1a05f45670d348ba6cce91de7588ddc9703b23ec`, `2fd6652d99cd7c020788ac9592e47b82e0e17113`, `4abc483a54ff606ab5e0bfe49873eb76e04bfc1d`.

- Registration failure coverage: exhausted token-ID allocation now emits a `registration-rejected` lifecycle event (with requested owner and reason); the sticky-exhaustion test verifies every rejected registration is retained in history.
- Commits: `dc3038b01447438b9e77c1fd71c53a5c399ac5aa`, `205f1579339eada65df89ab4d36688a6887a19cc`.

## Follow-up — correlate callback retry failures with dependency tokens

- Added `CleanupDependencyToken.RecordFailure(error)`. A failure is recorded only while the token is still pending in its registry; the event carries the stable Token ID, current owner, and error text.
- Wired failure recording into the generic tracked cleanup wrapper and the Host lease, Enumerator, Transaction, Clone Rollback, Variant, and persistent LValue retry boundaries. Successful retry continues to complete the same token, so the event stream shows failure(s) followed by completion without changing identity.
- Extended the Host lease close/retry regression test to assert the failure event and the later completion event against the same Token ID.
- Commits: `4ffe1688b43a01b824b06e5adf683b3f4f7745fc`, `879d1aec2ad693325b69e3bb3263504f465f69eb`, `1fe9cc4000eaba669a172b91cba824883da61931`.

- Expanded the Host lease retry regression to fail twice before succeeding on the third Close. It verifies two distinct `cleanup-failed` events and one final `completed` event, all tied to the original stable Token ID.
- Commit: `ef4cabd5cde069ec14705d59d237a4336da45815`.
