# Session handoff — immutable store durability

Date: 2026-12-11

## Latest changes

- Added durability capability structs and methods for immutable mutation manifests and Host commit evidence.
- Added `InspectHostArgumentTransactionDurabilityWithStores` to report Receipt Journal, Recovery Lease, optional WAL, Manifest, and Commit Evidence.
- Unified the directory-sync support predicate across receipt-backed immutable stores.
- The extended inspection is read-only and performs no filesystem I/O.
- Commits: capability methods `f561106e57598c92a78d3fbaa10a79ebaf588d91`, `4d611ea7f7611347e7434f3e0151ebab6f004046`; shared predicate `178a2b5c449cddaa84bdb7666415f2cec7aeb4cf`; diagnostics `1637f531e3b159e0087cb34abe73f068033af91b`; tests `ce59f4decf7e04da9986e72c2c8801fd02cb0749`.
- Validation has not been run.

## Next

1. Distinguish configured, open/closed, and implementation-capability state.
2. Review behavior when the backing directory is externally removed after open.
3. Add explicit platform-specific capability tests.
4. Run formatting, compilation, full tests, race, vet, and cross-platform builds.


## Configured-state semantics regression

- Added `TestDurabilityInspectionKeepsConfiguredCapabilitiesAfterBackingRootsDisappear`.
- The test captures diagnostics for Receipt Journal, Recovery Lease, immutable Manifest, and Host Commit Evidence stores, removes their backing directories, and verifies that configured flags and implementation-capability fields remain stable.
- This is intentional: the diagnostics API performs no filesystem I/O. Configured state is not a live availability probe, and capability flags are not a durability guarantee for a particular filesystem.
- Commit: `519dbc0ee58e0f3110afdbfc159f1fdb5e134d45` (test); `4713647e3978602bd80e1db7618d1e2a44c28ccd` (devlog).
- Validation not run; no test pass is claimed.
- Next: add build-tagged Unix / !unix directory-sync capability assertions.


## Platform-specific WAL directory-sync capability tests

- Added `host_argument_transaction_registry_wal_dirsync_unix_test.go` with a Unix build-tagged assertion that directory fsync is advertised, the directory Sync operation succeeds on the test filesystem, and WAL diagnostics expose the matching capability/mode.
- Added `host_argument_transaction_registry_wal_dirsync_other_test.go` with a `!unix` build-tagged assertion that the portable fallback does not advertise directory fsync and WAL diagnostics report the matching unsupported mode.
- Commits: Unix test `565c65f241e32442f3ef081682e4685049b92a2d`; !unix test `a25885a2c8fafb3d82a0b6bb772afcd0f6e09820`.
- Validation: workflow run status is checked separately; no passing test is claimed while jobs expose no steps or logs.
- Next: inspect whether receipt, lease, manifest, and evidence capability helpers use the same platform predicate on every supported GOOS; retain separate flags if their actual OS operations differ.


## Unified directory-sync capability implementation

- Confirmed the previous mismatch: Receipt Journal advertised directory sync for every non-Windows GOOS using `runtime.GOOS != "windows"`, while WAL and Recovery Lease used the `unix` build-tag implementation. On non-Unix, non-Windows targets this could report a capability that the shared WAL helper does not provide.
- Changed `syncHostArgumentTransactionReceiptDirectory` to delegate to `syncWALSnapshotDirectory`, and changed `hostArgumentTransactionReceiptDirectorySyncSupported` to use `walSnapshotDirectorySyncSupported`. The Receipt Journal, Manifest, Commit Evidence, Recovery Lease, and WAL now derive their advertised directory-sync support from the same build-specific implementation.
- Expanded `TestDirectorySyncModeIsExplicitAcrossDurableStores` to assert cross-store equality against the WAL predicate, not merely bool/mode self-consistency.
- Commits: implementation `83f5265956a7c2456ef38abb46ac304d554216cf`; cross-store regression `ee464b4a61119901491b0d19ed78e3f8adbd51e1`.
- Validation: no Actions run was visible immediately after the latest test commit; compilation and tests remain unverified. No pass is claimed.
- Next: inspect Windows and non-Unix build-tag coverage for all directory-sync callers, then obtain actual runner output for Linux and Windows before claiming validation.


## Directory handle close-error propagation

- Updated the Unix implementation of `syncWALSnapshotDirectory` to close the directory handle explicitly and propagate a close error after a successful Sync. Sync errors remain primary if both operations fail.
- This preserves error visibility now that Receipt Journal delegates to the shared WAL directory-sync helper; previously the receipt-specific implementation also surfaced directory Close errors.
- Commit: `ca8ec531d29a48626b3129335a39077b288b901c`.
- Validation remains unverified: Actions jobs complete as failures with `steps=null` and no job log URL, so the failure stage cannot be attributed to source or runner setup.


## Concurrent WAL Close regression

- Added `TestHostArgumentTransactionRegistryWALConcurrentEntriesAndClose` to the lifecycle suite.
- Sixteen readers race `Entries` against `Close`. Each read must either return the complete validated prefix or the documented closed error; unexpected I/O/state errors and partial prefixes fail the test.
- The test then verifies the terminal state snapshot (`Configured=true`, `Closed=true`, `Open=false`) and that subsequent reads return `ErrHostArgumentTransactionWALClosed`.
- Commit: `d67600f6975bb6d531c76317b18ef540747ad478`.
- Validation: not run locally in this session. Previous GitHub Actions runs returned failed jobs with `steps=null` and no job log URL, so no source-level diagnosis is available yet.
- Next: run the focused lifecycle test under `-race` and the full suite once a runner with usable logs is available; then extend the same race matrix to Append/Checkpoint/Close and verify path replacement behavior on Windows.


## WAL Append/Close race recovery

- Added `TestHostArgumentTransactionRegistryWALConcurrentAppendAndCloseIsRecoverable`.
- The test races one append against `Close` on the same handle. The append is allowed to either complete durably before close or return the explicit closed error; no other result is accepted.
- It reopens the journal and verifies the recovery outcome matches the append acknowledgement: an acknowledged sequence-1 record must be present; a rejected append must not appear.
- This complements the 16-reader Entries/Close race test and checks that lifecycle serialization also preserves the durable acknowledgement boundary.
- Commits: `038ff7bccb0d83129e7044db4f61418eba03cff3` (test), `28bfd25226bc30d009a7e16b169db36efeb30f68` (import normalization).
- Validation: source changes are committed, but no local Go test or race run was available. The retry of the previous Actions run was accepted; the run's final result still needs to be checked. A new push workflow was not returned for the latest commit at the time this note was written.


## WAL Append/Checkpoint concurrency

- Added `TestHostArgumentTransactionRegistryWALConcurrentAppendAndCheckpointPreservesHistory`.
- It races append of sequence 2 against checkpoint of sequence 1. Both operations must complete successfully; the checkpoint may validly capture either sequence 1 or sequence 2 depending on lock acquisition order.
- After close and reopen, the test requires both records to be recovered exactly once and in sequence order. This checks that snapshot publication/truncation cannot discard an append acknowledged concurrently on the same handle.
- Commit: `ddc1518ce224946bb1005beda20feaff52c9f96f`.
- Latest branch commit at the time of this note: `ddc1518ce224946bb1005beda20feaff52c9f96f`.
- CI caveat: the earlier Actions retry (run 21970, attempt 2) completed as failure with job metadata still lacking steps and per-job log URLs. No workflow run was returned for the subsequent commits, and the latest commit status endpoint reports pending with no status entries. Do not interpret this as a passing test run.


## Cross-instance Append/Checkpoint race

- Added `TestHostArgumentTransactionRegistryWALConcurrentInstancesAppendAndCheckpointPreservesHistory`.
- Unlike the same-handle race, this uses two independently opened WAL handles sharing one canonical path lock and writer lease. One handle appends sequence 2 while the other checkpoints.
- The checkpoint may capture sequence 1 or 2 depending on lock order. The pre-existing checkpointer must subsequently refresh and expose both records in order; no acknowledged append may disappear behind a checkpoint from another handle.
- Commit: `5fa617d258225a0952375b53a3dbdb38c42a1820`.
- Validation: no local Go test or race run performed. Prior CI retry on run 21970 ended in failure; the available job metadata did not include usable step/log details. The latest commit's CI state must be checked separately.


## Subprocess crash after acknowledged WAL append

- Added `TestWALWriterLeaseProcessCrashPreservesAcknowledgedAppend`.
- A child process opens the WAL, appends sequence 1, receives the successful append acknowledgement, and exits via `os.Exit` without calling `Close`.
- The parent verifies the stale writer lease blocks reopening, removes it only after observing the child process exit and supplying explicit verification evidence, then reopens the WAL and checks that the acknowledged sequence-1 record survived.
- This exercises a real process boundary rather than simulating a crash by returning from a test helper. It validates append durability and the intentional fail-closed stale-lease recovery procedure together.
- Commit: `7e6831f77368cf80a71d8f9c99526521381175fe`.
- Validation: not run locally; GitHub Actions status is checked separately. No test pass is claimed.


## Subprocess crash after snapshot publication, before WAL truncation

- Added `TestHostArgumentTransactionRegistryWALProcessCrashAfterSnapshotPublishBeforeTruncate`.
- A child process appends sequence 1, then enters Checkpoint. Its injected snapshot publisher completes the real atomic snapshot write, including rename and directory sync, and exits immediately before returning to Checkpoint. Therefore the process dies with both the complete snapshot and the original complete WAL still present.
- The parent observes the child exit, verifies that the stale writer lease blocks reopen, removes the lease with explicit process-exit evidence, and reopens the journal.
- Recovery must reconcile the snapshot/WAL overlap into exactly one sequence-1 entry. This tests the critical publication-before-truncation crash boundary using a real process exit.
- Commit: `21737aa1ddee4156820d7e77638bac8ecbe54767`.
- Validation: no local Go test or race run performed. CI status is checked separately; no pass is claimed.


## Subprocess crash after WAL truncate, before file sync

- Added `TestHostArgumentTransactionRegistryWALProcessCrashAfterTruncateBeforeSync`.
- The child process appends sequence 1, publishes the real synced snapshot, then injects a truncate operation that actually truncates the WAL and immediately exits with code 75. The subsequent WAL file Sync in Checkpoint is never reached.
- The parent verifies the stale writer lease, performs evidence-backed stale-lease cleanup, and reopens the store. Recovery must obtain the acknowledged entry from the already-published snapshot despite the empty WAL.
- The test then runs Checkpoint again, closes, reopens a second time, and verifies that the single record remains stable. This adds an explicit idempotence check after recovery.
- This is a process-crash boundary test, not a simulated power-loss test: process termination does not discard the operating system page cache.
- Commit: `c7b49e22c2901966ab372838de8a81558842c775`.
- Validation: no local Go test or race run performed. CI status is checked separately; no pass is claimed.


## Subprocess crash during temporary snapshot write

- Added `TestHostArgumentTransactionRegistryWALProcessCrashDuringSnapshotTempWrite`.
- The child process first durably appends sequence 1, then begins Checkpoint with the real atomic snapshot writer. Its injected write operation writes only half of the temporary snapshot and exits immediately, leaving the temporary file behind and never reaching file sync, close, or rename.
- The parent verifies the orphaned temporary file exists, confirms the stale writer lease blocks reopening, removes the lease with observed child-exit evidence, and reopens the journal.
- Recovery must ignore the unpublished temporary artifact and recover the acknowledged record from the intact WAL.
- The test deliberately records the current behavior that the orphaned temp file remains; automatic stale-temp cleanup is a separate follow-up and must only run under the exclusive writer lease.
- Commit: `fb59fa6fffe16dc8db30fc311b3846cea9dc19db`.
- Validation: no local Go test or race run performed. CI status is checked separately; no pass is claimed.


## Scoped stale snapshot temporary-file cleanup

- Snapshot temporary names are now scoped to the target snapshot basename instead of sharing the generic `.wal-snapshot-*.tmp` namespace. This prevents cleanup for one WAL from matching another WAL's in-progress temporary artifact in the same directory.
- WAL open now performs stale-temp cleanup only after acquiring the exclusive writer lease and process-local path lock, before opening/replaying the journal.
- Cleanup uses `Lstat`, removes only regular files matching that snapshot's private prefix, fails closed on unexpected file types, and syncs the containing directory after removals.
- Added tests proving cleanup is path-scoped and rejects non-regular artifacts. The real subprocess partial-write crash test now verifies that reopening removes the orphaned temp file while recovering the acknowledged WAL entry.
- Commits: temp naming `daa6b4f`; open-time cleanup `43e3abe`; test glob updates `dc0cb8e`, `56c880d`, `a2dcae9`; cleanup tests `c9a9dad`; subprocess assertion `59bbe23`.
- Validation: no local Go test or race run performed. CI status is checked separately; no pass is claimed.


- Follow-up hardening: cleanup now enumerates the directory and compares literal filename prefixes/suffixes instead of passing a user-controlled basename through glob syntax. Added a path containing glob metacharacters to the scope test. Commits: `413d5d9`, `3a4fc8a`.
