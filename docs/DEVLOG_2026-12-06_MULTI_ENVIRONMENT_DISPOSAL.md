# Development Log: Multi-Environment Disposal After Partial Failure

Date: 2026-12-06

## Scope

Exercise class-instance teardown when the instance owns more than one Environment and one Environment cannot release a COM reference.

## Change

Added `TestClassInstanceDisposeContinuesAcrossEnvironmentFailures` to `internal/interpreter/class_instance_cleanup_test.go`.

The test injects one Release failure in the instance field Environment while a Static-local Environment owns an independent COM reference. It verifies that:

- disposal reports the field cleanup failure without discarding the failed Environment;
- teardown continues and successfully closes the Static-local Environment;
- the successfully closed Environment is detached even though another Environment failed;
- a later disposal retry releases the retained field reference;
- the already-closed Static-local reference is not released twice;
- the instance becomes disposed only after every owned Environment is closed.

## Lifecycle invariant

Class-instance disposal is best-effort across independent owned environments, but completion is all-or-nothing: successful sub-resources are detached, failed sub-resources remain reachable and retryable, and `disposed` becomes true only after all owned resources and pending temporary argument cells are cleared.

## Validation status

The test is committed but has not been executed in this environment. The recent GitHub Actions attempts failed before exposing any job steps, so they do not provide a Go compiler or test result.

Run when a working Go 1.23 runner is available:

```sh
gofmt -w internal/interpreter/class_instance_cleanup_test.go
go test ./internal/interpreter -run 'TestClassInstanceDispose' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Continue auditing return-value ownership and object references nested in arrays/UDTs. Preserve the existing architecture: GoVBA implements the VBA language runtime; integration with the user's existing Go Office kernel remains a later Host Adapter concern.
