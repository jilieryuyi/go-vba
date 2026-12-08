# Host ByRef compensation task identity and lifecycle

Date: 2026-12-09

## Task identity

Every retained Host ByRef restore receives a monotonically increasing non-zero `uint64` ID when it enters a class instance's recovery queue. IDs are unique within that instance's lifetime; they are not yet durable across process restarts.

## Lifecycle

The public task snapshot reports one of:
- `pending`: retained and awaiting an explicit retry.
- `retrying`: included in the currently active retry pass.
- `failed`: the last retry attempt returned an error, or a callback panicked.

Successful restores are removed from the pending queue and therefore no longer appear in snapshots. A retry pass never holds the recovery mutex while calling Host code. State transitions and snapshots are synchronized by that mutex.

## Public API

`HostByRefRecoveryManager.HostByRefCompensationTasks()` returns a detached slice of `HostByRefCompensationTask` values with ID, argument index, and status. The public package re-exports the task and status types and the three status constants.

## Regression coverage

- A real failed write-back produces a non-zero task ID and a pending snapshot.
- A blocked retry exposes the retrying state to concurrent readers.
- A failed older task remains failed and ahead of a concurrently appended pending task.
- Task IDs are distinct and non-zero.
- The public class-object capability exposes an empty snapshot when no recovery work exists.

## Durability boundary

IDs are scoped to a live class instance and the queue remains in memory. This change does not claim crash recovery or persistence. Durable recovery requires a Host-defined stable resource identity, serialization of original values, and an explicit protocol for resolving uncertain writes after a process restart; opaque `runtime.ArgumentReference` values cannot safely be serialized as-is.

## Validation

Go formatting, tests, race tests, and vet remain unverified pending a functioning Go 1.23 runner.
