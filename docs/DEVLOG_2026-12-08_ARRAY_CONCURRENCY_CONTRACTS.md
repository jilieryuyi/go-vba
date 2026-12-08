# 2026-12-08 — Array atomicity and concurrent transaction contracts

## Changes

Expanded `internal/runtime/host_argument_transaction_contract_test.go`:

- The reference coordinator now protects shared Host state with a mutex.
- Begin captures immutable scalar, array, metadata, and version snapshots.
- Read and ReadArray consume the Begin snapshot rather than live mutable maps.
- Commit validates every staged location before publishing any writes.
- Array value and `ArrayArgumentMetadata` are published as one replacement.
- StageArray validates the value/metadata pair before changing either staging map.
- Rollback clears scalar, array, and metadata staging.
- Added regressions for array success, array conflict, invalid metadata rejection,
  snapshot isolation, and concurrent Commit with one winner.

The test fixture is a reference model, not a production Host adapter. It
illustrates the required semantics and should be mirrored by concrete adapters.

## Commits

- `5a7149461f8b816a9ef7bce10d01dd4f0684763c` — expand array and concurrency contracts.
- `a2f4759176ba188b2238dffbf9c06366408cfe90` — use the existing ReDim API.
- `11de6ffc35decd6ea5f9493d471887921439c1da` — enforce array snapshot validation and isolation.
- Conformance documentation updated in this batch.

## Validation

Not executed in this workflow. The repository CI configuration includes
formatting, full Go tests, Linux race detector, vet, and Windows Automation.
No pass is claimed until the workflow has completed with inspectable logs.

## Next

Add Begin partial-handle cleanup and panic contract coverage, plus concurrent
snapshot conflict tests mixing scalar and array writes in one transaction.

## CI follow-up

The push workflow for `11de6ffc35decd6ea5f9493d471887921439c1da`
initially reported both jobs failed before exposing any steps or logs, and
returned no artifacts. The failed jobs were re-queued with GitHub's rerun
operation. The latest observed state is `queued`; validation remains pending.


## Mixed-location atomicity follow-up

Added `TestHostTransactionContractMixedScalarArrayConflictPublishesNeither`.
The transaction stages one scalar replacement and one resized array+metadata
replacement, then a concurrent writer changes the array location. Commit must
report conflict without publishing the scalar or overwriting the concurrent
array/metadata pair. The concurrent Commit test now also closes both terminal
handles after collecting results.

- Commit: `04a18b48c81fb55352280912f4dc538b7739abf8`.
- Workflow lookup returned no push run for this commit; validation remains pending.
