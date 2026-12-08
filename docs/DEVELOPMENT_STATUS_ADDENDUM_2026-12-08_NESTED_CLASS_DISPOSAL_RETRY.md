# Development status addendum — nested class disposal retry

- [x] Add an owned parent-child object graph regression.
- [x] Verify child Class_Terminate error does not prevent child cleanup.
- [x] Verify failed child lease release remains retryable through parent Environment.Close.
- [x] Verify parent is not marked disposed until the ownership cleanup succeeds.
- [x] Verify Class_Terminate is not rerun on retry.
- [ ] Run gofmt and focused interpreter regression.
- [ ] Run full `go test ./...`, race, vet, and Windows/amd64 native Automation validation.

Test: `internal/interpreter/class_runtime_test.go`, `TestClassDisposalRetriesOwnedChildAfterTerminateFailure`.

Commit: `096524360a6f3c9165317dd4fcfcaf4f670b95fb`.

Validation remains pending.
