# Host ByRef recovery task diagnostics

Date: 2026-12-09

## Change

Public `HostByRefCompensationTask` snapshots now include `LastError`, the most recent failed compensation callback error. Initial compensation failures populate it when the task is enqueued; retry errors replace it; callback panics record a diagnostic string while preserving the structured panic error returned to the caller.

The field is empty when no compensation failure has been observed. It is a diagnostic string, not a machine-stable error code and not a durable audit record. Host adapters should avoid including secrets or sensitive object contents in errors returned from Write.

## Safety and lifecycle

- A successful retry removes the task from the pending queue.
- A failed retry keeps the task and updates LastError.
- A callback panic keeps the active task as failed with a diagnostic; unattempted tasks remain pending.
- Snapshot slices remain detached copies and callbacks are never invoked by snapshot reads.

## Tests

Updated real Host ByRef compensation and partial-retry-panic tests to require a non-empty diagnostic for failed tasks.

## Validation

Go formatting and tests remain unverified pending functioning Go 1.23 CI runners.
