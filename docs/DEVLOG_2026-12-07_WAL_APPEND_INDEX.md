# 2026-12-07 — Indexed WAL append transition validation

## Delivery

- Replaced the per-append full-history slice copy and `ValidateHostArgumentTransactionRegistryWALEntries(candidate)` scan with a validation against the existing `currentRecords` projection.
- Added `validateHostArgumentTransactionWALNextRecord`, shared by the full-history validator and the append fast path. It validates the record, enforces first-event Prepared state, preserves the request fingerprint, and checks the legal transition from the operation's latest state.
- The append path still performs full-history validation during snapshot loading and WAL replay. The optimization changes only the incremental append check; it does not weaken recovery validation.
- The projection is updated only after the frame has been written and synced. A rejected transition therefore cannot advance the sequence or mutate the in-memory current-state index.
- Added `TestHostArgumentTransactionRegistryWALAppendValidatesAgainstCurrentIndex`: an evidence-backed but illegal Prepared -> Aborted transition is rejected, history and projection remain unchanged, and a subsequent valid Prepared -> Unknown transition succeeds.

## Commits

- Indexed transition validator: `16334326c23a2197aabce9fa630890247d94ed89`
- WAL append fast path: `343b79be379373d675c5ae2ea97d0cb6077c2da4`
- Append regression test: `1b1bbd9b2c12866fd31555a64e3a8c864bd6dc0b`
- Formatting follow-up: `7d8e4986abd1a0c3c52de900d46567739aff2e38`
- Plan update: `4929f2bad24ac8e2cb37358035f5f426e4ccd528`

## Validation

Actions run `47719619730` failed before executing any job steps. Both Go 1.23 Linux and Windows Automation jobs reported `runner_id=0` and `steps=[]`; no compiler, formatter, test, race, or vet command ran. No passing validation is claimed. The repository has not been checked out in the local execution container, so local Go validation is also unavailable.

## Remaining boundary

- Full history is still retained in memory and on disk; this change is not WAL compaction.
- Snapshot v2 remains codec/digest groundwork and is not yet wired into Checkpoint/Open/replay.
- The append fast path relies on the projection being initialized by snapshot load/replay and kept in sync after successful durable append; cross-instance refresh continues to reload and replay under the shared path lock.

## Next batch

1. Add property-style transition parity tests comparing indexed single-event validation with full-history validation over valid and invalid operation histories.
2. Add large-history benchmarks for append and CurrentRecords to quantify the expected change from history-length-dependent validation to per-operation indexed validation.
3. Investigate runner allocation and obtain actual Go 1.23 Linux/Windows execution evidence before treating this batch as accepted.
4. Then wire compact snapshot v2 into checkpoint and recovery with an explicit trusted baseline and digest boundary; do not truncate history until crash-overlap and rollback cases are covered.
