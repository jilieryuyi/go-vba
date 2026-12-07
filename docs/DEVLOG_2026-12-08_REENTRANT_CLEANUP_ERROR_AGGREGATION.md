# 2026-12-08 — Aggregate reentrant owner cleanup failures

## Scope

Strengthen the regression contract for P10-RC-04. The existing reentrant cleanup test proved that both the active owner and the owner registered from its Release callback remain retryable. It did not explicitly prove that the first cleanup result preserves both independent failures through Go's error tree.

## Change

Updated `internal/runtime/automation_owned_reference_cell_reentrant_failure_retry_test.go`:

- Reuse a stable sentinel for the reentrant owner's injected Release failure.
- Require the first `RetryCleanup` result to satisfy `errors.Is` for both the active-owner and reentrant-owner failures.
- Require the next retry to expose the reentrant failure specifically.
- Retain exact callback-order, attempt-count, and final cleanup-complete assertions.

Commit: `9c9eaad5`.

## Expected contract

The cell's cleanup pass must aggregate failures from every owner it drains, including work registered reentrantly during an external Release callback. A later successful retry must remove only the obligations that actually completed. The test is intentionally stricter about error identity; it does not weaken ordering or cleanup assertions.

## Verification

The source regression is committed but has not been executed in this environment. Do not claim gofmt, focused tests, the full suite, race detection, vet, or Windows Automation tests have passed. GitHub Actions must expose actual runner steps and logs before a result can be classified as a source-level pass or failure.
