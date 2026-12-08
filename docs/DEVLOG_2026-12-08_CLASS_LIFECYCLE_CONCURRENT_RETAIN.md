# Concurrent class termination lifecycle checks

- Added `TestClassInstanceRetainAndAliveChecksSynchronizeTerminationTransitions`.
- One goroutine alternates the termination state while four workers concurrently call `ensureAlive`, retain object-reference leases, and close successful leases.
- The regression checks that termination transitions are observed through the lifecycle mutex, rejected retains use the expected closed-context sentinel, successful leases balance their reference count, and no unexpected lifecycle errors escape.
- The test is intended for `go test -race ./internal/interpreter` as well as the normal interpreter suite.
- Implementation remains unchanged: the test exercises the lock discipline introduced in `class_runtime.go`.
- Validation is pending. Do not claim the test or race detector passed until a runner actually executes it.
