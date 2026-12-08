# Development status addendum — event-source release during dispatch

- [x] Add regression for a Host callback releasing the event source currently dispatching.
- [x] Assert remaining entries in the stable snapshot are not invoked.
- [x] Assert repeated explicit release remains idempotent.
- [ ] Run gofmt and focused interpreter regression.
- [ ] Run full `go test ./...`, race, vet, and Windows/amd64 native Automation validation.

Test: `internal/interpreter/with_events_test.go`, `TestEventHandlerCanReleaseItsSourceAndStopRemainingSnapshot`.

Commit: `1f52bffc4ebbc9887bf374d134bdb2d0bec978d6`.

No test pass is claimed before execution.
