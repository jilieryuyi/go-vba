# 2026-12-07 — Deterministic Automation transaction conflicts

## Change

Updated `AutomationOwnedReferenceTransaction.Commit` to validate cell snapshots in the already sorted identity order used for lock acquisition and publication. Previously, validation ranged over a Go map, so a transaction with multiple conflicting cells could report a different first conflict across runs.

Added `internal/runtime/automation_owned_reference_conflict_determinism_test.go`. The regression creates two cells with reverse-ordered caller arguments, changes both versions, and verifies that Commit consistently reports the lexicographically first cell identity.

## Compatibility and invariants

- No change to conflict detection or transaction publication semantics.
- Lock acquisition, validation, and publication now share the same deterministic cell ordering.
- Cleanup still runs after locks are released.
- The transaction remains terminal after a conflict.

## Verification

The change and regression were committed. CI execution must be checked separately; prior workflows have failed before allocating a runner, so those runs do not establish Go test results.
