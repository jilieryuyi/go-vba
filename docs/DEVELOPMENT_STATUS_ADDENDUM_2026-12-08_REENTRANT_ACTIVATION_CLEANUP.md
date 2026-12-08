# Development status addendum — reentrant activation cleanup (2026-12-08)

- [x] Add regression for an owned-object Release callback registering another activation cleanup while a detached activation batch is draining.
- [x] Assert the newly registered activation remains queued and prevents premature context closure.
- [x] Assert a subsequent Close releases the newly registered activation exactly once.
- [ ] Execute the focused interpreter test on a usable Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Implementation/test: `internal/interpreter/procedure_frame_cleanup_reentrant_enqueue_test.go`.

Validation is pending. Source authoring is not counted as a passing test.
