# 2026-12-05 — Public scalar Host ByRef adapter boundary

## Implemented

- Added root-package `HostArgumentReference`, `HostArgumentReferenceIdentity`, `HostArgumentLease`, `HostArgumentTransactionIdentity`, and `VersionedHostArgumentReference` contracts in `host_argument.go`.
- Added `HostProcedureArgument` and `Session.InvokePublicProcedureWithHostArguments`; external adapters can now supply host-owned scalar ByRef storage without importing `internal/*`.
- Added internal bridge wrappers that preserve optional identity, lease, transaction identity, and versioned scalar capabilities only when the original public adapter implements them. The bridge clones Values at the runtime boundary.
- Added a public-package regression test for a host-owned scalar ByRef location, ensuring the lease spans Read/Write, the value is written back, and the updated argument snapshot is returned.
- Documented the public scalar API and its current scope in `docs/HOST_ADAPTER.md`.

## Scope and constraints

- This commit exposes scalar ByRef only. Public Array metadata and Versioned Array contracts are not yet exposed; do not claim full Host ByRef capability parity.
- Session remains single-goroutine-at-a-time. Host storage shared across sessions requires adapter-owned synchronization.
- Versioned scalar adapters must guarantee that any non-nil CompareAndWrite error means the call itself made no mutation.
- No Office object model has been introduced into the VBA runtime; the boundary remains generic Host storage.

## Verification

- Source and test changes are committed on main.
- No local Go toolchain was available in this execution environment; `gofmt`, `go test ./...`, race tests, and `go vet ./...` have not been run here.
- The latest prior Actions jobs failed before runner allocation (`runner_id=0`, no steps); the new commits must be checked for the same infrastructure condition before interpreting a failure as a code result.

## Next

1. Expose public Array metadata and Versioned Array contracts with defensive metadata/value conversion.
2. Add external-package tests for aliasing, lease/version transaction identity mismatch, array ReDim/Preserve, and rollback behavior.
3. Add typed-nil and error/panic cleanup tests at the public boundary.
4. Re-run the complete Go 1.23 pipeline once a runner is actually allocated.
