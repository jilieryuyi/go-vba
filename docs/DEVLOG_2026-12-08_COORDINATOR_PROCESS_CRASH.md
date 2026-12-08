# Operation coordinator process-crash recovery after commit decision

Date: 2026-12-08

## Scope

Exercise the durable operation coordinator across an actual process boundary. An in-process reopen test cannot prove that a process crash between the durable commit decision and Host publication leaves enough state for a fresh process to avoid re-executing VBA.

## Implementation

- Added a subprocess helper to `host_argument_transaction_coordinator_test.go`.
- The child opens a file-backed WAL registry and executes a request through the public operation coordinator.
- The publisher callback exits the child process immediately. The coordinator has already persisted `CommitDecided` before invoking that callback, so no Host publication result is produced and deferred cleanup does not run.
- The parent requires the exact crash exit code, opens a fresh registry instance, and verifies the operation remains `CommitDecided`.
- A duplicate Execute after reopen must return `ErrHostArgumentTransactionOperationAlreadyReserved`, return the recovered resolution, and never invoke its Stage callback.

## Safety boundary

This test proves durable decision persistence and duplicate-execution prevention across process death. It does not prove Host publication recovery or exactly-once external effects. Those require the adapter's durable staged payload and authoritative Host-side idempotency/reconciliation contract.

## Validation

The test was committed through the GitHub repository API. No Go toolchain was run in this workflow. The push-workflow lookup returned no runs for the test commit. gofmt, focused tests, full tests, race, vet, and Windows native Automation remain unverified.

## Next

Add process-kill coverage before and after each durable transition, then implement a fresh-process recovery path that consumes the persisted payload and Host idempotency key without re-running VBA. Obtain actionable Go 1.23 Linux and Windows CI diagnostics before claiming validation.
