# Context Close partial Host ByRef recovery

Added `internal/interpreter/context_close_partial_byref_recovery_test.go`.

`TestContextClosePartialByRefRecoveryKeepsOnlyBlockedInstance` exercises the real class-construction and `Class_Terminate` path with two registered instances. During the first `EvaluationContext.Close`:

- The first instance restores its Host ByRef value successfully and completes disposal.
- The second instance's Host write fails once; its recovery task and class ownership remain retained.
- The context must remain closing but not closed, and dependent root storage must remain available.
- A context-level retry must touch only the remaining recovery task.
- A subsequent Close must finish teardown without replaying either Class_Terminate callback.

The assertions cover instance registry membership, disposal state, Host values, exact restore attempt counts, termination callback counts, and final context state. This complements the lower-level synthetic partial-success retry test by covering the full context teardown boundary.

## Validation

The test and this status note were committed through the GitHub integration. No local Go test execution or CI success is claimed. Run:

```sh
go test ./internal/interpreter -run 'TestContextClosePartialByRefRecoveryKeepsOnlyBlockedInstance' -count=1
go test -race ./internal/interpreter -run 'TestContextClosePartialByRefRecoveryKeepsOnlyBlockedInstance' -count=1
```

Next, expand object-graph teardown coverage across parent/child ownership and mixed cleanup phases, with explicit assertions that successful nodes are detached exactly once and blocked nodes retain all dependencies.

Commit: `21eec5c3cdf1e625fcd953ea28c484048587fcb3`.
