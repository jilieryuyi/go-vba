# Development status — partial Automation clone rollback (2026-12-07)

- [x] Cover `CloneAutomationObjectReference` returning a non-nil object and an error.
- [x] Inject a failure in the partial clone's first rollback `Close`.
- [x] Verify the provider error remains discoverable.
- [x] Verify rollback exposes a retryable `PendingObjectReferenceCleanup`.
- [x] Verify retry succeeds and repeated retry is idempotent.
- [ ] Run gofmt and focused test on an allocated Go runner.
- [ ] Run `go test ./...`, race, vet, and Windows native Automation suite.

Test: `internal/runtime/object_reference_transaction_partial_clone_retry_test.go`.

The test commit did not have an associated Actions run when checked. No test pass is claimed.
