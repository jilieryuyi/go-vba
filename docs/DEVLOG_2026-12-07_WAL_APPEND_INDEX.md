# 2026-12-07 — Indexed WAL append transition validation

## Delivery

- Replaced the per-append full-history slice copy and `ValidateHostArgumentTransactionRegistryWALEntries(candidate)` scan with a validation against the existing `currentRecords` projection.
- Added `validateHostArgumentTransactionWALNextRecord`, shared by the full-history validator and the append fast path. It validates the record, enforces first-event Prepared state, preserves the request fingerprint, and checks the legal transition from the operation's latest state.
- The append path still performs full-history validation when the journal or snapshot has changed. A new disk-generation cache now skips snapshot reload and WAL replay while the file size/modification time and snapshot file identity/metadata remain unchanged. Cross-instance appends and checkpoints invalidate the cache and trigger a full refresh. Recovery validation remains unchanged.
- The projection is updated only after the frame has been written and synced. A rejected transition therefore cannot advance the sequence or mutate the in-memory current-state index.
- Added `TestHostArgumentTransactionRegistryWALAppendValidatesAgainstCurrentIndex`: an evidence-backed but illegal Prepared -> Aborted transition is rejected, history and projection remain unchanged, and a subsequent valid Prepared -> Unknown transition succeeds.

## Commits

- Indexed transition validator: `16334326c23a2197aabce9fa630890247d94ed89`
- WAL append fast path: `343b79be379373d675c5ae2ea97d0cb6077c2da4`
- Append regression test: `1b1bbd9b2c12866fd31555a64e3a8c864bd6dc0b`
- Cached WAL refresh: `2c8aac8bef5fe6016a0225f7428e6e901c8dcc95`
- Checkpoint cache refresh: `a649fe3b20b2bfb2a3c87668c3aeb670cffed92b`
- Cross-instance refresh regression: `bce3c8d8fc4cad2a95bade25a7204e4ca34e9a72`
- Formatting follow-up: `7d8e4986abd1a0c3c52de900d46567739aff2e38`
- Plan update: `4929f2bad24ac8e2cb37358035f5f426e4ccd528`

## Validation

Actions runs `47719619730` and `47719786565` failed before executing any job steps. Both Go 1.23 Linux and Windows Automation jobs reported `runner_id=0` and `steps=[]`; no compiler, formatter, test, race, or vet command ran. No passing validation is claimed. The repository has not been checked out in the local execution container, so local Go validation is also unavailable.

## Remaining boundary

- Full history is still retained in memory and on disk; this change is not WAL compaction.
- Snapshot v2 remains codec/digest groundwork and is not yet wired into Checkpoint/Open/replay.
- The append fast path relies on the projection being initialized by snapshot load/replay and kept in sync after successful durable append; cross-instance refresh continues to reload and replay under the shared path lock.

## Next batch

1. Add property-style transition parity tests comparing indexed single-event validation with full-history validation over valid and invalid operation histories.
2. Add large-history benchmarks for append and CurrentRecords to quantify the benefit of skipping unchanged journal replay and using the per-operation index.
3. Extend the cross-instance tests to cover same-size snapshot replacement and external tail repair; document the metadata-based invalidation boundary (cross-process writers remain unsupported).
4. Investigate runner allocation and obtain actual Go 1.23 Linux/Windows execution evidence before treating this batch as accepted.
5. Then wire compact snapshot v2 into checkpoint and recovery with an explicit trusted baseline and digest boundary; do not truncate history until crash-overlap and rollback cases are covered.

 
## Follow-up: baseline parity and append benchmark coverage

- Added `TestHostArgumentTransactionRegistryWALBaselineTailMatchesFullHistoryValidation`. It exercises both supported multi-step resolution paths and compares compact-baseline tail validation with full-history validation for each structurally valid candidate transition at every history prefix.
- Added `BenchmarkHostArgumentTransactionRegistryWALAppendWithExistingHistory`, with 100, 1,000, and 10,000 pre-seeded records. Seed construction is outside the timed region; measured operations append unique Prepared records.
- Commits: `8a9f538d` (validator parity test), `3ec08042` (benchmark), `9e608aa3` (benchmark record construction).
- No test or benchmark result is claimed: no Actions workflow run was returned for the latest commit, and the previously observed runner-allocation failures remain unresolved.


## Follow-up: checkpoint snapshot publication durability

- Added Unix directory synchronization after the snapshot temp file is synced and atomically renamed. Checkpoint therefore does not proceed to truncate the WAL until the directory entry has also been synced on Unix.
- Added a focused directory-sync helper test. It verifies that the platform implementation can sync a temporary directory without error.
- Added a non-Unix fallback because Go's portable `os.File` API does not provide a portable directory-fsync guarantee on all non-Unix targets. This fallback does not claim Windows directory-entry durability; a native Windows implementation remains a separate requirement.
- Added [the Snapshot v2 integration contract](WAL_SNAPSHOT_V2_INTEGRATION.md). It explicitly preserves the existing full-history semantics of `Checkpoint()` and `Entries()`, and requires compact checkpointing to be opt-in with an explicit unavailable-history signal after compaction.
- Commits: `e4dfc757` (Unix directory sync), `9066a7f8` (non-Unix fallback), `e6c4f126` (checkpoint ordering), `3dbe1a8a` (v2 integration contract), `e14e7342` (plan).
- Validation is not yet claimed. Actions run `47720529573` for the directory-sync test commit also failed before any steps: both Linux and Windows jobs reported `runner_id=0` and `steps=[]`. No Go command ran. This change still requires Linux and Windows execution, including checkpoint fault tests and the race suite.


## Follow-up: verify v2 snapshot against the pre-truncation WAL

- Added `ValidateHostArgumentTransactionRegistryWALSnapshotV2Overlap`. It accepts only the complete contiguous WAL prefix from sequence one through the v2 baseline high-watermark, validates the full transaction history, recomputes the digest at the previous checkpoint boundary, then verifies the final snapshot prefix digest.
- This explicitly rejects suffix-only/truncated overlap and same-sequence content substitution. It provides the verification primitive needed for the crash window after snapshot publication but before WAL truncation; it is not yet wired into Open/replay.
- Added regression tests for a valid complete overlap, a truncated overlap, and changed record content at an unchanged sequence.
- Commits: `3160b46a` (overlap verifier), `bc27da0d` (tests).
- Actions run `47720856255` for the latest overlap-verifier test commit failed before job steps: Linux and Windows both reported `runner_id=0` and `steps=[]`. No Go test command ran; no passing result is claimed.


- Hardened v2 payload construction: when a previous checkpoint boundary is supplied, the builder now recomputes the digest of the corresponding prefix in the supplied complete history and rejects a well-formed but unrelated prior digest. Added a regression test for this case.
- Kept the overlap verifier package-private because its payload type is intentionally internal.
- Commits: `9b75c8b8` (prior-boundary verification), `fe112fa1` (test), `9d4c7769` / `e5a0e679` (internal verifier naming).


## Follow-up: repeatable compact-baseline advancement

- Added `ExtendHostArgumentTransactionRegistryWALBaseline`: it validates a contiguous tail against the existing compact state, applies the latest operation states, preserves the global high-watermark, and returns a deterministic compact baseline.
- Added `BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail`: it advances the prefix digest from the previously trusted baseline boundary and constructs the next v2 payload without requiring discarded historical entries. This is the required primitive for repeated compaction.
- Added tests for valid Prepared → CommitDecided → Committed advancement, invalid transitions, and equivalence between incremental compaction and a full-history rebuild.
- Fixed a visibility mismatch between the package-private overlap verifier and its tests.
- Commits: `271cd0bb`, `3248d27e`, `b81e4164`, `e5cf2fa2`, `4d12c790`.
- Important limitation: these are compact-state and digest-chain primitives only. They are not yet wired into `Open`, `replayAndRepairTail`, `Entries`, or a destructive compact-checkpoint operation. The existing v1 lifecycle remains active.
- Tests remain unexecuted; latest Actions run `47721172958` for this batch failed before job steps. Both Linux and Windows reported `runner_id=0` and `steps=[]`; no Go command ran.


## Snapshot v2 lifecycle integration

- Added `PreviousBaseline` to the v2 payload. This preserves the prior trusted compact state needed to validate the old WAL tail when a repeated compact snapshot is published before truncation.
- `loadWALSnapshot()` now dispatches v1/v2. V1 restores full history; v2 restores the compact projection and marks `Entries()` history unavailable.
- Added `replayCompactSnapshotTail()` to recover empty WAL, complete sequence-one overlap, prior-baseline overlap, and post-baseline tail. It checks transitions, digest, and exact rebuilt baseline before accepting the published snapshot.
- Added explicit `CompactCheckpoint()`. It can compact from full v1 history or from a prior v2 baseline plus tail. `Checkpoint()` remains history-preserving and now refuses to serialize a compact tail as complete history.
- Added `ErrHostArgumentTransactionWALHistoryUnavailable`; `Entries()` returns it after compaction while `CurrentRecords()` and append remain supported.
- Added integration tests for first/repeated compaction, reopen, API semantics, and the crash window after publishing a repeated compact snapshot but before truncating its prior tail.
- Commits: `7498c00b` (prior baseline in v2 payload), `cc13b8e3` (WAL state boundary), `66a977b8` (v2 loading), `a6d6ecaa` (compact replay), `ef3f589f` (CompactCheckpoint), `aa85bd5d` (tests), `ea3128f7` / `18586c2d` (preserve/test v1 Checkpoint semantics).
- Tests remain unverified: GitHub Actions runner allocation has repeatedly failed before steps. Do not claim tests passed.


## Safety gate pending supported-platform test execution

- `CompactCheckpoint()` now fails closed by default with `ErrHostArgumentTransactionWALCompactCheckpointUnverified`. The destructive implementation is exercised only by package tests that explicitly enable its internal gate.
- Added a regression test proving the default call does not truncate WAL or alter full-history `Entries()`.
- Expanded recovery tests to cover initial sequence-one overlap and a post-baseline append tail after reopen.
- The latest Actions run still has no allocated runners; keep the gate closed until Linux and Windows actually execute and pass the recovery suite.


- Added further integration coverage for the initial full sequence-one overlap and for replaying an appended tail after reopening a compact snapshot. Fixed the first/repeated compact test setup to explicitly enable the internal test-only gate.
- Latest Actions run `47722204826` for commit `7c8ede4a` failed before executing any steps: Linux and Windows both reported `runner_id=0`, `steps=[]`. No Go tests ran.


## Partial WAL truncation recovery and fault injection

- Updated `replayCompactSnapshotTail()` to accept and discard a shorter, contiguous old-WAL prefix when it starts at sequence one or at the prior compact baseline boundary. This models a crash during destructive truncation after the new snapshot and its directory entry have already been durably published.
- Full overlaps are still digest-verified; complete malformed frames, invalid records, unexpected sequence boundaries, and digest mismatches remain fatal corruption.
- Added tests for partial initial and repeated truncation, snapshot publish failure (WAL remains intact), partial truncate failure (new snapshot restores current state), and WAL Sync failure after truncation (new snapshot restores current state).
- The production `CompactCheckpoint()` gate remains closed. These tests are committed but not yet executed successfully in CI.
- Commits: `c1a3e35d` (partial-truncate recovery), `958051fd` (partial-truncate tests), `f6b5edbf` (publish/truncate/sync fault injection).


- Tightened the partial-prefix rule: before discarding a truncated initial prefix, recovery validates its complete transition sequence from genesis; before discarding a truncated prior-baseline tail, it validates every surviving transition against `PreviousBaseline`. A recognized start boundary alone is not sufficient.
- Latest Actions run `47722599942` again failed before executing steps (`runner_id=0`, empty steps on both Linux and Windows). No Go test has run successfully in this validation window.
- Follow-up hardening commit: `bc0a4ddb`.



## Multi-instance compact checkpoint coverage

- Corrected initial sequence-one partial-overlap recovery to validate all surviving events as a legal genesis-based history before discarding the missing suffix.
- Added multi-instance lifecycle coverage: a stale open handle appends after another instance compacts, refreshes its v2 snapshot boundary, and observes a subsequent compact checkpoint.
- Added concurrent compact-checkpoint coverage across two handles to verify path-lock serialization and final projection consistency.
- Commits: `b29fd1f7` (partial-overlap transition validation), `6de19cbd` (multi-instance and concurrent compact tests).
- Latest Actions run `47722874599` failed before runner allocation (`runner_id=0`, empty steps for Linux and Windows). No tests executed in CI.


## Canonical WAL path locking

- Found that `filepath.Abs` alone does not canonicalize symlinked parent directories. Two handles could therefore refer to the same journal while receiving different process-local locks.
- Added `canonicalHostArgumentTransactionWALPath`: resolve the existing WAL symlink when present; otherwise resolve its parent directory and retain the new filename.
- `OpenHostArgumentTransactionRegistryWAL` now uses the canonical path for file locking and snapshot naming. The WAL registry adapter uses `wal.path` for its higher-level read/modify/write lock, preventing symlink aliases from bypassing reservation serialization.
- Added tests that open the same WAL through real and symlinked directory paths and assert both low-level and registry-level locks are shared. Symlink tests skip where the OS/user cannot create directory symlinks.
- Commits: `7da3f337` (canonical WAL path), `753e4b24` (adapter lock identity), `5f0b245e` (symlink alias tests).
- This does not add cross-process locking. CI still needs to execute the tests on Linux and Windows before compact checkpoint is enabled.


## Partial initial overlap validation regression

- Re-inspection of compact replay found the sequence-one short-prefix branch still discarded complete surviving frames without running registry transition validation. This contradicted the intended recovery invariant and could mask a checksum-valid but semantically impossible history prefix.
- Added `ValidateHostArgumentTransactionRegistryWALEntries(diskEntries)` before accepting/discarding the short initial overlap.
- Added a regression fixture with a valid snapshot baseline and a two-frame residue whose second frame is individually valid but attempts an illegal `Prepared -> Committed` transition. Recovery must return `ErrHostArgumentTransactionWALCorrupt`.
- Commits: `bc08389f` (replay validation), `b86285e6` (regression test), `953aa296` (fixture correction).
- Test execution remains pending because GitHub Actions has not assigned runners; do not treat workflow creation as a passing test.
