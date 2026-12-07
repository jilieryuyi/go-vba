# GoVBA session handoff — WAL append validation — 2026-12-07

## Current code state

The WAL append path validates a new record against `currentRecords` instead of making a second full-history candidate copy and validation pass. In addition, unchanged on-disk generations are served from the loaded in-memory history/projection; size/modification-time and snapshot identity/metadata changes trigger a full validated refresh. This preserves same-process multi-instance coherence while avoiding replay on cache hits.

Key commits:
- `16334326c23a2197aabce9fa630890247d94ed89`
- `343b79be379373d675c5ae2ea97d0cb6077c2da4`
- `1b1bbd9b2c12866fd31555a64e3a8c864bd6dc0b`
- `2c8aac8bef5fe6016a0225f7428e6e901c8dcc95`
- `a649fe3b20b2bfb2a3c87668c3aeb670cffed92b`
- `bce3c8d8fc4cad2a95bade25a7204e4ca34e9a72`
- `7d8e4986abd1a0c3c52de900d46567739aff2e38`

## Verification blocker

Actions runs `47719619730` and `47719786565` had failed jobs with no steps and no runner assignment (`runner_id=0`). No gofmt, go test, race, or vet result exists. Do not claim this batch is validated.

## Next work

- First obtain an actual Go 1.23 runner and run gofmt, focused WAL tests, full `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- Add transition-parity/property tests, append/CurrentRecords benchmarks, and same-size snapshot replacement invalidation coverage.
- Only then proceed to snapshot v2 integration. Snapshot v2 codec/digest helpers currently exist, but Checkpoint/Open still use snapshot v1 and complete history; preserve crash-safe overlap semantics during migration.

## Architecture constraint

GoVBA remains the VBA interpreter/runtime and Host Adapter boundary. It must not reimplement the user's existing Go Office kernel; Office integration remains behind adapters.


## Latest continuation — 2026-12-07

- Added compact-baseline/full-history validator parity coverage for the Prepared → CommitDecided → Committed and Prepared → Unknown → Aborted paths. The test checks structurally valid candidate states at every prefix.
- Added append benchmarks with 100, 1,000, and 10,000 pre-seeded history entries; seed creation is outside the timed region.
- Commits: `8a9f538d`, `3ec08042`, `9e608aa3`, `9329deb1`, `4f1512e4`.
- Latest Actions run `47720116055` failed before any steps on both Linux and Windows (`runner_id=0`, `steps=[]`). Tests and benchmarks remain unverified.
- Next: get a functioning runner, then address v2 checkpoint/recovery integration. Do not compact or truncate history as part of v2 until baseline-tail validation, digest chaining, crash overlap, and rollback behavior are tested end-to-end.


## Latest continuation — checkpoint publication durability and Snapshot v2 contract

- Unix snapshot publication now syncs the containing directory after rename and before Checkpoint truncates the WAL. Non-Unix builds use an explicit portable fallback; this is not a claim of Windows directory-entry durability.
- The Snapshot v2 integration contract is recorded in `docs/WAL_SNAPSHOT_V2_INTEGRATION.md`. Important compatibility constraint: current `Entries()` returns complete history, so compaction must be explicit and must never silently return a partial history.
- Commits: `e4dfc757`, `9066a7f8`, `e6c4f126`, `3dbe1a8a`, `e14e7342`.
- No tests are claimed as passing. Run Go 1.23 Linux and Windows tests, checkpoint fault tests, race detector, and vet on allocated runners.
- Next: add fault injection for directory-sync failure; then implement the explicit compact-checkpoint API and recovery dispatch while retaining v1 read compatibility and exact crash-overlap verification.


- Added `TestSyncWALSnapshotDirectory` in commit `8ed36341`; latest CI run `47720529573` still had no allocated runners (`runner_id=0`, no steps) on both Linux and Windows. The test has not executed.


## Latest continuation — v2 snapshot overlap verifier

- Added `ValidateHostArgumentTransactionRegistryWALSnapshotV2Overlap` in `host_argument_transaction_registry_wal_digest.go`. It verifies complete history and both digest boundaries against the full pre-truncation WAL prefix.
- Added `host_argument_transaction_registry_wal_snapshot_v2_overlap_test.go` for valid overlap, truncation rejection, and same-sequence content substitution.
- Commits: `3160b46a`, `bc27da0d`.
- This helper is not yet connected to Open/replay. The existing v1 path remains the only active snapshot recovery path.
- No tests are claimed as passing; CI runner allocation remains unresolved.
- Next: integrate version-dispatched snapshot loading, baseline + tail replay, and history-compacted API semantics. Do not truncate WAL based on v2 until overlap verification is wired into recovery.


- Snapshot v2 payload construction now recomputes the supplied complete history's digest at `PreviousSequence` and rejects a mismatched prior digest, even if that digest is syntactically valid. Regression coverage is in `host_argument_transaction_registry_wal_snapshot_v2_test.go`.
- Overlap verifier is package-private; it remains groundwork until Open/replay is version-dispatched.


- Latest Actions run `47720856255` for the v2 overlap tests again failed before executing steps: Linux and Windows both had `runner_id=0`, `steps=[]`. Treat all new tests as unexecuted.


## Latest continuation — repeated compact-baseline primitives

- Added `ExtendHostArgumentTransactionRegistryWALBaseline` and `BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail`. Together they validate a tail against compact state, produce the next baseline, and advance the digest without old history.
- Regression tests compare incremental re-compaction with a full-history rebuild and reject invalid transitions.
- Commits: `271cd0bb`, `3248d27e`, `b81e4164`, `e5cf2fa2`, `4d12c790`.
- Fixed the overlap verifier declaration to match its package-private test call.
- No test result is claimed. Actions still has no allocated Linux/Windows runners.
- Do not treat this as integrated compaction: v1 remains active; next task is version-dispatched Open/replay plus explicit history-unavailable API semantics. Avoid destructive truncation until crash-window recovery is implemented.


- Latest Actions run `47721172958` for the baseline-extension tests again failed before any steps: both Windows and Linux jobs had `runner_id=0`, `steps=[]`. Do not report these tests as passing.


## Latest handoff — Snapshot v2 lifecycle is now wired into WAL

- `loadWALSnapshot()` dispatches v1/v2. V1 remains full-history; v2 restores compact baseline and disables complete `Entries()` enumeration.
- `replayAndRepairTail()` uses `replayCompactSnapshotTail()` for v2. The v2 payload now stores `PreviousBaseline`, enabling validation of a repeated compact checkpoint's prior WAL tail before truncation.
- `CompactCheckpoint()` is implemented and repeatable. `Entries()` returns `ErrHostArgumentTransactionWALHistoryUnavailable`; `CurrentRecords()` and `Append()` continue from baseline + tail. `Checkpoint()` rejects compact history rather than writing a false full-history v1 snapshot.
- New integration tests cover first/repeated compaction, reopen, and a crash after publishing a repeated compact snapshot but before truncating the old tail.
- Commits: `7498c00b`, `cc13b8e3`, `66a977b8`, `a6d6ecaa`, `ef3f589f`, `aa85bd5d`, `ea3128f7`, `18586c2d`, `d613d76b`, `9da983f9`.
- Do not claim tests pass until Actions actually executes Go steps. Remaining work: fault injection for publish/dirsync/partial truncate/WAL sync; Windows and Linux runner execution.


## Safety status after lifecycle wiring

- `CompactCheckpoint()` is deliberately gated off by default with `ErrHostArgumentTransactionWALCompactCheckpointUnverified`. The package tests explicitly enable the internal gate to exercise destructive-path behavior; ordinary callers cannot trigger WAL truncation yet.
- Added tests for the initial full-history overlap, a post-baseline append tail after reopen, and proof that the default gate leaves the WAL and `Entries()` history untouched.
- Keep the gate closed until Linux and Windows execute and pass the compact recovery suite. Latest Actions runner allocation remains unavailable.


- Latest test commit `7c8ede4a` adds initial full-overlap and post-baseline tail-replay coverage. Actions run `47722204826` again failed before steps (`runner_id=0`, empty steps for both platforms); keep the compact checkpoint gate closed.


## Latest handoff — partial WAL truncation crash windows

- `replayCompactSnapshotTail()` now accepts a shorter contiguous old-WAL prefix at sequence one or at the previous compact baseline boundary. This handles partial truncation after durable snapshot publication; full overlaps remain digest-verified and malformed complete frames remain fatal.
- Tests added for initial and repeated partial truncation, snapshot publish failure, partial truncate failure, and WAL Sync failure after truncation.
- Commits: `c1a3e35d`, `958051fd`, `f6b5edbf`, `e908ffe7`, `9e3c1798`.
- Production compact gate remains closed until supported-platform test execution passes. The latest Actions run must be checked; do not infer test success from commits.


- Additional hardening `bc0a4ddb`: partial initial prefixes are transition-validated from genesis; partial prior-baseline tails are transition-validated against `PreviousBaseline` before being discarded. Latest Actions run `47722599942` still had `runner_id=0` and empty steps for both platforms.



## Latest continuation — multi-instance compact checkpoint

- Partial initial overlap now validates the complete surviving prefix with `ValidateHostArgumentTransactionRegistryWALEntries` before discarding it (`b29fd1f7`). This closes the gap where structurally valid but illegal transitions could otherwise be hidden by a truncated prefix.
- Added tests for stale open handles refreshing a compact v2 snapshot before append and for two concurrent compact checkpoints serializing through the shared path lock (`6de19cbd`).
- CI run `47722874599` failed at runner allocation: both jobs had `runner_id=0`, `steps=[]`. Tests remain unexecuted in CI. Keep `compactCheckpointEnabled` disabled for production callers.


## Latest continuation — canonical WAL path locking

- Resolved an in-process lock identity hole: lexical absolute paths can differ while resolving to the same journal through a symlinked directory.
- `OpenHostArgumentTransactionRegistryWAL` now canonicalizes the path before acquiring the shared path lock. Existing WAL symlinks resolve to their target; for a new WAL, its parent directory is resolved.
- The adapter now derives its higher-level registry lock key from the resolved `wal.path`, so alias paths share reservation and read/modify/write serialization.
- Added low-level and adapter tests asserting real-path and symlink-path opens share lock objects and can append sequentially.
- Commits: `7da3f337`, `753e4b24`, `5f0b245e`.
- Cross-process locking remains explicitly unsupported; compact-checkpoint gate remains closed until CI actually runs the Linux and Windows suites.


## Latest continuation — partial initial-overlap semantic validation

- Corrected compact replay's sequence-one short-prefix branch: it now validates the complete surviving prefix against the registry transition state machine before discarding it as a crash-truncation residue.
- Added regression coverage for a checksum-valid, individually valid record that illegally skips `CommitDecided` and attempts `Prepared -> Committed` in a partial overlap.
- Commits: `bc08389f`, `b86285e6`, `953aa296`.
- CI has not executed the tests because runners are not assigned. Keep the compact-checkpoint production gate disabled.
