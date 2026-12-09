# Session handoff — WithEvents callback lock-boundary audit

Date: 2026-12-09

## Current implementation

- `detachWithEvents` snapshots and invalidates the current subscription generation while holding `withEventsMu` and `eventMu`, then releases both locks before invoking adapter-owned unsubscribe callbacks.
- This avoids the confirmed reentrant-detach deadlock covered by `TestDetachWithEventsAllowsReentrantUnsubscribe`.
- `detachWithEvents` and `rollbackWithEventsSubscriptions` already retain only failed unsubscribe callbacks and retry them without replaying successful removals. Existing coverage is in `internal/interpreter/events_detach_retry_test.go`.

## Audit finding / next investigation

- `bindWithEvents` currently holds `withEventsMu` for the complete rebind operation.
- While that lock is held, the path can call adapter-owned subscription methods and can invoke unsubscribe callbacks through rollback of partially-created subscriptions or cleanup of the previous binding.
- An adapter callback that synchronously re-enters a WithEvents bind/detach path may therefore encounter a lock-order/reentrancy hazard.
- Treat this as an unverified risk, not a confirmed defect: first add deterministic callback-driven tests for (1) reentrant detach during old-subscription cleanup, (2) reentrant bind during rollback of a partially-created new binding, and (3) concurrent bind versus disposal.
- Do not simply unlock around callbacks: the current mutex also serializes generation selection, subscription publication, field assignment, and disposal. Any change needs an explicit in-progress transition/condition protocol or an equivalent ownership design.

## Validation boundary

- Latest observed push workflow for `1f82cbdfddeca33ccdda54f803467c32f6dc6879` is run `48296937310`.
- Both Go 1.23 Linux and Windows Native Automation jobs concluded failure, but GitHub returned `steps: null` and `logs_url: null`. No source-level failure can be inferred.
- No local test execution is claimed. The new reentrancy tests and any subsequent lock protocol change must be verified with focused event tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows Automation CI.

## Architectural constraint

GoVBA remains a VBA language runtime. Office document behavior stays behind the Host Adapter and will later integrate with the user's existing Go Office kernel.
