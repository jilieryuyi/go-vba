# Targeted Host ByRef compensation retry

Date: 2026-12-09

## API

The optional `HostByRefRecoveryManager` capability now exposes:

```go
RetryHostByRefCompensationTask(id uint64) error
```

This retries exactly one retained task by its per-instance task ID. It does not invoke callbacks for other retained tasks. A zero or unknown/completed ID returns `ErrHostByRefCompensationTaskNotFound`. The public package re-exports that sentinel.

The existing batch method remains unchanged for callers that explicitly want to retry all retained tasks.

## Queue semantics

Both batch and targeted retries share one implementation and one active-pass guard. During a targeted pass, only the selected task transitions to `retrying`. Other tasks retain their state and relative order. Successful selected tasks are removed; failed selected tasks remain with updated diagnostics. If the selected callback panics, that task remains failed because its external outcome may be uncertain; other tasks remain untouched.

The live queue is filtered in place after the pass, rather than rebuilding from a selected-task snapshot. This preserves tasks outside a targeted pass and entries concurrently appended while callbacks run.

## Regression coverage

- Retry the second of two retained tasks and prove the first callback is not invoked.
- Verify the completed task disappears and the untouched task remains failed.
- Verify retrying the completed ID returns the task-not-found sentinel.
- Retry the remaining task and verify the queue empties.
- Verify an unknown ID does not activate a retry pass.
- Public API tests cover empty-queue and unsupported HostObject behavior.

## Validation

Go formatting, unit tests, race tests, and vet remain unverified pending a functioning Go 1.23 CI runner.
