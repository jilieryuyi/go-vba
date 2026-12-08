# Development plan addendum — activation cleanup aggregation

## P10 — Host Adapter and interpreter teardown reliability

- [x] Add a regression covering independent ordinary-error and error-valued-panic failures across retained procedure activation frames.
- [x] Require cleanup to continue across the detached activation batch and preserve both causes in the aggregate error.
- [x] Require failed activation obligations to remain retryable and successful cleanup not to repeat.
- [x] Preserve structured non-error panic payloads from owned-object Release callbacks.
- [x] Cover `panic(nil)` at the context activation-cleanup boundary.
- [ ] Execute focused interpreter tests on an allocated Go runner.
- [ ] Execute gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows native Automation validation.

Acceptance is based on actual runner results. Source inspection and test authoring alone do not complete validation.
