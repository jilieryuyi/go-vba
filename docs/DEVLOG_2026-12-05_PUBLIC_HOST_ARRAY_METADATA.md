# 2026-12-05 — Public Host array ByRef metadata bridge

## Implemented

- Added `host_array_argument.go` with public `HostArrayArgumentMetadata` (element default, fixed/dynamic declaration, inclusive bounds, Enum/UDT element identity, object element declaration identity) and `HostArrayArgumentReference`.
- Added defensive metadata cloning and conversion to the internal runtime contract; the bridge validates metadata before returning it to the interpreter.
- Added a public API integration test that binds a host-owned Long array to a VBA `ByRef values() As Long`, mutates an element in VBA, and checks host storage and the returned argument snapshot.
- Updated `docs/HOST_ADAPTER.md` with the public metadata shape and a minimal adapter example.

## Explicit limitation

- This first array bridge only attaches to array references that do not also implement scalar Identity, Lease, TransactionIdentity, or Versioned Scalar capabilities. The current decorator method sets do not yet compose those optional capabilities with Array metadata; this is deliberately not silently advertised as supported.
- Public ArrayStorageIdentity and VersionedArrayArgumentReference are not yet exposed. Array metadata/read consistency and post-write bounds synchronization remain the Host adapter's responsibility.
- No Office object model is introduced into the runtime.

## Verification

- Public API and test are committed on main.
- No local Go toolchain was available; gofmt, `go test ./...`, race tests, and vet have not run locally.
- CI must be inspected for actual runner allocation before treating any status as a code-level result.

## Next

1. Refactor public capability adaptation so Array, identity, lease, transaction identity, scalar versioning, and array versioning can compose without erasing one another's method sets.
2. Expose ArrayStorageIdentity and VersionedArrayArgumentReference with strict snapshot/CAS failure-atomicity contracts.
3. Add array ReDim/Preserve, rollback, metadata drift, version conflict, alias wrapper, and cleanup tests.
