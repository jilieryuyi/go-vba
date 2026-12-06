# Host transaction concurrent independent lifecycles

## Coverage gap

The transaction contract requires a coordinator to tolerate independent transaction lifecycles running concurrently. Existing interpreter tests exercised concurrent Commit conflict handling, but they used a fixture whose Begin and Close counters were not synchronized and did not provide a focused race-safe conformance stress test spanning Begin, Read, Stage, Commit, and Close.

## Changes

- Added a dedicated race-safe test coordinator with one mutex protecting shared Host values, per-location versions, and lifecycle counters.
- Added a 48-worker test. Each worker concurrently begins an independent transaction on a disjoint location, reads its snapshot, stages a value, commits, and closes.
- The test verifies every location is updated exactly once, each version advances once, and Begin/Commit/Close counts all equal the worker count.
- Kept transaction-local state isolated per worker; the coordinator lock is never held across interpreter/VBA execution.

## Scope

Regression test only. No production runtime or public API behavior changed. The test fixture models the documented adapter contract and is not a production Host adapter.

## Verification

Not executed in this environment. The latest Actions jobs must be inspected for actual runner steps before any pass is claimed. Required checks remain `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.

## Commit

- `357e5819d877b6142885318ce83c10df23dd3840`

## Follow-up correction

- Aligned the stress fixture's numeric values with the runtime's VBA `Long` constructor (`int32`) rather than passing `int64`.
- Correction commit: `30149f1f29271390fb9ae1a1e34c5fe5c52aff17`.
