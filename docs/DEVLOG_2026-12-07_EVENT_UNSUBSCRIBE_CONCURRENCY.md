# Concurrent class-event unsubscribe regression (2026-12-07)

## Change

Added `internal/interpreter/class_event_unsubscribe_concurrency_test.go`.

The regression creates one class-event subscription, releases 64 goroutines simultaneously against the same unsubscribe closure, and verifies that all callers return without leaving a listener registered. It then calls the closure again after the concurrent wave to cover the post-race idempotency path.

This specifically exercises the per-subscription unsubscribe mutex in `classInstance.SubscribeEvent`; the existing concurrent snapshot test exercised independent subscribe/unsubscribe operations but invoked each individual closure sequentially.

## Verification

- Commit: `1ebe5e9d0b09da9c3b2393b4cc772ea70531a499`.
- No push workflow run was returned for this commit at inspection time.
- The regression is committed but not yet runner-verified. Do not report Go tests, race detection, formatting, or Windows Automation as passing.
