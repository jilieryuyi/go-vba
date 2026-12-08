# Development status addendum — activation cleanup panic payloads (2026-12-08)

- [x] Add regression coverage preserving structured non-error panic payloads from owned-object Release callbacks during context teardown.
- [x] Add regression coverage for `panic(nil)` during activation teardown.
- [x] Verify in tests that failed activation frames remain queued and successful retry drains the pending obligation.
- [x] Correct the aggregate-failure test fixture to acquire owned references through `CloneAutomationObjectReference`.
- [ ] Execute the focused interpreter tests on a usable Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Files:
- `internal/interpreter/procedure_frame_cleanup_aggregate_retry_test.go`
- `internal/interpreter/procedure_frame_cleanup_panic_payload_test.go`

Validation remains pending. No test pass is claimed.
