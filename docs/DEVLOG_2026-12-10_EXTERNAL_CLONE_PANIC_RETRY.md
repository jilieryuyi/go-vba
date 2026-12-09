# External Automation clone panic-retry regression — 2026-12-10

## Coverage added

Added `internal/interpreter/external_interface_clone_panic_retry_test.go` with
`TestExternalInterfaceCloneLeaseRestoresRetryabilityAfterClosePanic`.

The regression exercises the legacy Automation clone fallback used by a
projected external interface view. The clone's first `Close` panics; the test
asserts that:

- the original panic payload propagates to the caller;
- the lease mutex is released during stack unwinding;
- the failed close does not mark the lease complete;
- a subsequent `Close` retries the same clone and succeeds;
- another `Close` is idempotent and does not invoke Host cleanup again;
- retry does not create a second Automation clone.

This complements the existing transient-error retry and concurrent-close
serialization tests. It specifically protects the deferred-unlock and
retryable-state behavior of `externalInterfaceCloneLease.Close`.

## Validation boundary

The regression has been committed, but no local Go test execution is claimed.
The repository's recent Actions runs have not exposed actionable runner steps
or logs. Treat the test as added coverage, not as verified behavior, until a
Go 1.23 runner executes the focused test and race-enabled lifecycle suite.

Suggested validation:

```sh
gofmt -w internal/interpreter/external_interface_clone_panic_retry_test.go
go test ./internal/interpreter -run '^TestExternalInterfaceCloneLeaseRestoresRetryabilityAfterClosePanic$' -count=50
go test -race ./internal/interpreter -run 'ExternalInterfaceCloneLease' -count=20
go test ./...
go vet ./...
```

## Next

Audit the cleanup-owner boundary that catches this panic and retains the lease:
verify that panic conversion preserves the original payload/diagnostic, that the
same lease remains registered after failure, and that a later Context or
Environment teardown retries it exactly once. Do not broaden the change to
generic object-reference counts; those counts also represent ordinary owned
Variant clones and are not a safe proxy for external-instance lifetime.
