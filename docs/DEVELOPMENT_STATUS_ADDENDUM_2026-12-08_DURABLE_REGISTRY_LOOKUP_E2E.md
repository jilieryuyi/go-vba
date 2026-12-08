# 2026-12-08 — durable registry lookup lifecycle integration

## Changes

Added `host_argument_transaction_registry_lookup_e2e_test.go` to exercise the
same WAL-backed operation registry across the complete registry lifecycle:

1. Reserve a stable operation request (the durable Begin-side reservation).
2. Persist the Prepared -> CommitDecided transition.
3. Query through the strictly read-only registry status lookup adapter.
4. Close and reopen the WAL registry to simulate process restart.
5. Query again and resolve through the registry resolver.
6. Assert that both read paths leave the CommitDecided record unchanged.
7. Advance the record explicitly to Committed with a result token and verify
   that the status lookup reports the terminal record.

This closes the gap between isolated adapter tests and the durable registry
implementation. It does not claim that a WAL record alone makes external Host
publication atomic; the adapter contract still requires a durable protocol
that couples publication and state transitions.

## Validation

The code commit is `3e551a5a08ce58b1d86c9581009be0fbb178e18d`. Its GitHub Actions
run `47981797150` completed with failure for both Go 1.23 and Windows native
Automation jobs. The failed jobs were re-run once; the same run still concluded `failure`.
The connector returned empty job-step lists and the job-log endpoint returned
404, so the failure cause and whether the new test was reached cannot be
established. The documentation-only follow-up commit had no push
workflow run at lookup time. No local Go test result is claimed.

## Next

Add an end-to-end idempotent coordinator fixture that binds BeginOperation,
registry reservation, transaction staging, CommitDecided, and terminal
publication to one operation identity. Keep the read-only status endpoint
separate from any operation that can resume or publish a transaction.
