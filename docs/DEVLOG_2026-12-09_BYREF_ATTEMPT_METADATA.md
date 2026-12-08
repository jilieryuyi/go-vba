# Host ByRef compensation attempt metadata

Date: 2026-12-09

Each retained `HostByRefCompensationTask` snapshot now exposes `Attempts uint64`.

- The count starts at one when the initial write-back failure triggers a compensation callback that also fails and must be retained.
- Every explicit retry increments the count immediately before invoking the Host reference's `Write` callback.
- A callback panic also counts as an attempt because external side effects may have occurred before the panic.
- A task removed after successful compensation is no longer present in the live task snapshot; this field is not a durable historical audit log.

The count is updated under the recovery mutex and is included in the same immutable task snapshot as ID, argument index, status, and LastError. It intentionally does not include timestamps or promise persistence across process restarts.

Regression coverage asserts the initial failed compensation count, panic retry count, and that an unselected task's count remains unchanged during targeted retry.

## Validation

Formatting, unit tests, race tests, and vet have not been verified; the repository's current Actions runner failures do not provide usable Go command output.
