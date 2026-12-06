# Owned Automation reference cell Release reentrancy

Date: 2026-12-07

## Problem

`AutomationOwnedReferenceCell.Close` and `RetryCleanup` held the cell mutex while invoking `AutomationOwnedValue.Close`. That path can call an adapter-provided COM `Release` callback. A callback that re-enters the cell (for example, by reading the slot to inspect its state, or by causing another rejected write) could deadlock on the same mutex. It also made it difficult to preserve cleanup obligations queued while a Release callback was running.

## Change

- Added a separate cleanup mutex to serialize pending-cleanup drain/restore cycles.
- `Close` now detaches the active owner and marks the cell closed under the state mutex, then releases the state mutex before running external Release callbacks.
- `RetryCleanup` atomically detaches the current pending list, releases it without holding the state mutex, and merges failures back ahead of any new cleanup work queued by reentrant callbacks.
- The cleanup mutex prevents two retry loops from concurrently releasing the same pending owner; the ordinary cell mutex remains available to `Read`/`Write` while a callback executes.
- Added regressions for reentrant `Read` during Close, reentrant `Read` during a failed Release retry, and a callback that queues a second failed cleanup by attempting a write after Close.

## Validation

- Runtime and regression changes committed to `main`.
- Not execution-verified in this session. No `go test`, `go test -race`, `go vet`, or Windows Automation result is claimed.

## Follow-up

- Review whether transaction-level cleanup callbacks need the same detach/callback/restore pattern; `AutomationOwnedReferenceTransaction` currently invokes staged/snapshot owner Close while holding its transaction mutex.
- Add a reentrant transaction cleanup test before changing transaction locking, preserving the existing cell lock ordering and commit serialization.
