# Host ByRef compensation failure classification

Date: 2026-12-09

The retained task snapshot now includes `FailureKind HostByRefCompensationFailureKind` so callers do not need to parse the diagnostic `LastError` string.

Supported values:

- `HostByRefCompensationFailureNone`: no recorded unsuccessful callback outcome (the zero value).
- `HostByRefCompensationFailureWriteError`: the Host reference's `Write` callback returned an error.
- `HostByRefCompensationFailurePanic`: the callback panicked. Its external outcome is uncertain and may require reconciliation before another retry.

The initial rollback failure and ordinary retry errors set `write_error`. A panic during an explicit retry sets `panic`. A task's previous failure classification remains visible while it is pending or retrying; a later failure updates it. Successfully compensated tasks are removed from the live queue.

The public package re-exports the type and constants. `LastError` remains human-readable diagnostic text, not a stable machine protocol. Consumers should branch on `FailureKind`, `Status`, and task ID, not parse error strings.

This is live task state only. It does not create a durable audit trail or replace the repository's WAL/Operation Registry.

## Regression coverage

Tests assert that an initial compensation error is classified as `write_error` and a retry callback panic as `panic`.

## Validation

Formatting, unit tests, race tests, and vet remain unverified pending a functioning Go 1.23 CI runner.
