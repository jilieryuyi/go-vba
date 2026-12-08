# Development status addendum — procedure activation cleanup aggregation (2026-12-08)

- [x] Added an interpreter regression for two retained activation frames failing independently during teardown: one ordinary Release error and one error-valued Release panic.
- [x] Asserted cleanup continues across the detached batch and both error causes remain discoverable through the aggregated error.
- [x] Asserted both incomplete frames remain retryable and a later Context.Close completes each obligation exactly once.
- [ ] Run the focused interpreter regression.
- [ ] Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on an allocated Go runner.
- [ ] Run Windows/amd64 native Automation validation.

Implementation/test: `internal/interpreter/procedure_frame_cleanup_aggregate_retry_test.go`.

Validation is pending. No local test execution or CI pass is claimed.
