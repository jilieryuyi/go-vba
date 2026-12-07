# Development status — Automation partial clone fix (2026-12-07)

- [x] Fix partial clone + error handling for `AutomationOwnedObjectReference`.
- [x] Preserve original provider error while rolling back the non-nil clone.
- [x] Retain a malformed partial clone's failed Close in a retryable resource scope when it exposes `Close() error`.
- [x] Add regression for reverse rollback order, retry, and idempotence.
- [ ] Run gofmt, focused tests, and `go test ./...` on an allocated runner.
- [ ] Run race, vet, and Windows native Automation tests.

Production change: `internal/runtime/automation_value.go`.
Regression: `internal/runtime/automation_value_partial_clone_retry_test.go`.

No test execution is claimed in this addendum.
