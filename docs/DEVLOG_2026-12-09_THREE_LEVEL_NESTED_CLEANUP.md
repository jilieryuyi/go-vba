# P10-21 — Three-level nested cleanup retry

Date: 2026-12-09

## Change

Added `TestParentDisposalRetriesThreeLevelGrandchildCleanup` to exercise a complete ownership chain:

```
Parent
  └── Child
        └── Grandchild
              └── Host cleanup probe (fails once)
```

The first parent release must propagate the grandchild's transient cleanup failure through both ancestor disposals. None of the three instances may be marked disposed while the deepest cleanup remains pending. Their one-shot `Class_Terminate` state must remain recorded.

The second parent release retries the retained nested leases. It must finish grandchild, child, and parent disposal while invoking the failing Host cleanup probe exactly twice in total (one failed attempt and one successful retry).

## Commit

- Three-level nested cleanup regression: `a227b0d`

## Verification

The test was pushed to `main` and read back from GitHub. It has not been executed locally in this session; prior workflow runs for this branch have reported failure, and their job logs were not retrievable through the available GitHub log endpoint.

Run locally:

```sh
gofmt -w internal/interpreter/class_runtime_test.go
go test ./internal/interpreter -run 'TestParentDisposalRetriesThreeLevelGrandchildCleanup|TestParentDisposalRetriesNestedChildEnvironmentCleanup'
go test ./...
go test -race ./...
```

## Next boundary

After this regression is green, extend coverage to a mixed nested graph where multiple descendants fail independently, verifying that cleanup continues across siblings and preserves each retryable lease without repeating successful teardown callbacks.
