# GoVBA continuation — partial-success context ByRef recovery

## Implementation

Added `internal/interpreter/context_byref_recovery_partial_success_test.go` with `TestContextByRefRecoveryPartialSuccessDoesNotReplayCompletedInstance`.

The test creates two registered class instances with independent pending Host ByRef restore obligations:

- The first instance restores successfully on the first context retry.
- The second instance fails its first Host write and retains its recovery obligation.
- The next context retry must visit only the remaining obligation.

Assertions cover the Host values, per-instance pending counts, aggregate context statistics, and exact write-attempt counts. In particular, the already-completed first instance must remain at one write while the second instance reaches two attempts.

This complements the existing all-fail/all-retry aggregation test and the multi-instance Close retry regression. Together these cases distinguish three important outcomes: all fail, partial success, and all succeed after retry.

## Validation status

The source file was committed through the GitHub integration. No Go test execution or passing CI run is claimed. The new test should be run with:

```sh
go test ./internal/interpreter -run 'TestContextByRefRecovery(PartialSuccess|AttemptsAllInstances)' -count=1
go test -race ./internal/interpreter -run 'TestContextByRefRecovery(PartialSuccess|AttemptsAllInstances)' -count=1
```

## Next

Continue with dependency-ordered object-graph teardown tests: parent/child Class instances, nested retained references, and recovery failures at each graph edge. Verify that successful child cleanup is not replayed when a sibling or parent remains blocked, and that the context does not release dependent environments prematurely.

Commit: `4224387251e2e947ec02ab712d31e4e50fcbea18`.
