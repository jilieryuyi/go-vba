# 2026-12-08 — Retry failures from owners registered reentrantly after Close

## Scope

Extend the ownership-aware Automation reference-cell cleanup contract. The existing regression covered a Release callback that registers a new owner after the cell has closed, but that late owner's Release always succeeded. This left an important failure path unpinned: the owner is registered during an active drain, its own Release fails, and a second cleanup attempt must still find it.

## Regression

Added `TestAutomationOwnedReferenceCellReentrantOwnerReleaseFailureIsRetryable` in `internal/runtime/automation_owned_reference_cell_reentrant_failure_retry_test.go`.

The scenario combines:

1. An active cleanup callback blocked while another goroutine calls `Close`.
2. The active callback registers a new owned reference after `Close` has returned.
3. The active owner then fails its first Release.
4. The newly registered owner fails its first two Release attempts.
5. The active drain must continue to the source owner and preserve both failed obligations.
6. Subsequent retries must preserve LIFO cleanup order, retry each owner without duplicate release, and eventually report cleanup complete.

Expected callback order is:

```text
active, reentrant, source, reentrant, active, reentrant
```

Expected attempts: active owner = 2; reentrant owner = 3; source owner = 1.

## Commits

- `ddc44d71` — initial regression.
- `9c9ef1ab` — repeated failure injection for the reentrant owner.
- `da06797f` — assert reverse-order retry sequence.

## Verification

The test has been committed but not executed. No gofmt, focused test, full test suite, race detector, vet, or Windows/amd64 result is claimed. Recent Actions runs have failed before exposing job steps/logs; this must be treated as an infrastructure/verification blocker, not as evidence that the test passes.

## Acceptance follow-up

- Run the focused test and full suite on an actionable Go 1.23 runner.
- Run race and vet checks.
- Run Windows/amd64 Automation tests because the ownership contract protects native COM references.
- If the test fails, fix the implementation rather than weakening the expected ordering or retry assertions.
