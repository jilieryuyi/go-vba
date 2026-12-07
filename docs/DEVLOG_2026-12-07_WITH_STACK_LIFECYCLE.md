# 2026-12-07 — With scope stack lifecycle

## Change

Added `internal/interpreter/with_context_lifecycle_test.go` with two
regression tests for `withWithContext`:

- a nested With callback returns an ordinary error;
- a nested With callback panics.

Both cases verify that the outer receiver stack and outer l-value cell stack
are restored exactly, and that the nested entries do not leak. The error case
also verifies that the original error is propagated unchanged.

The implementation already uses deferred restoration; this change locks that
resource-lifecycle contract down so future changes to nested execution and
Resume replay cannot accidentally bypass cleanup.

## Commit

- `25273532b5508418b7c757b7eefe94fc7d24d91b` — add With stack lifecycle tests

## Verification

Not run locally. GitHub Actions must execute the Go test steps before this
regression coverage can be considered verified.
