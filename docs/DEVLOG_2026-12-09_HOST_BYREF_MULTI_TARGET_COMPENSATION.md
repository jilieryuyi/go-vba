# Host ByRef multi-target compensation regression

Date: 2026-12-09

## Coverage

Added `TestHostClassByRefWritebackCompensatesFailingDestinationAndEarlierWrites` for a three-parameter class invocation with distinct caller-storage references.

The second destination rejects publication. The regression asserts that the write coordinator:

- publishes the first destination before the failure;
- attempts compensation on the failing destination as well as the earlier destination;
- restores both values to their original snapshots;
- does not touch the later third destination; and
- retains the original publication error in the returned error chain.

This complements the existing two-destination test that verifies commit and compensation errors remain discoverable through `errors.Is` / `errors.As`.

## Boundary

This is regression coverage for the current best-effort compensation contract. It does not add durable retry storage and does not make multi-location Host publication atomic. A compensation failure still requires adapter/caller reconciliation.

## Verification

The test was committed, but no Go test command was executed in this workflow. Recent Go 1.23 Actions jobs repeatedly failed before runner allocation (runner ID 0 / no steps), so this change must remain unverified until a usable runner executes `gofmt`, `go test ./...`, and `go vet ./...`.
