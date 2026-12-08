# Development status addendum — interpreter variable dispatch references

Date: 2026-12-09

## Implemented

- Added `Environment.DispatchReference(name)` to expose the nearest live interpreter variable as the runtime's host-neutral `DispatchReference`.
- The adapter preserves the variable cell's storage identity, including proxy/l-value identity, so independently requested wrappers for the same storage alias correctly.
- Reads go through `variable.currentValue`; writes go through `variable.assignValue`, preserving declared-type conversion, constant protection, object assignment rules, UDT identity checks, and proxy write-back behavior.
- The reference validates the declaring Environment lifetime. Closing a child scope does not invalidate a reference to a parent-owned variable; closing the declaring scope does.
- Added tests for read/write, alias identity, and parent-scope lifetime.

## Explicit boundary

- This adapter does not claim concurrent Environment safety. `Environment` and its variable cells are currently interpreter-owned mutable structures without a per-cell synchronization protocol. Accordingly, the adapter deliberately does not advertise snapshot/version/lease capabilities.
- A caller must keep the owning Environment alive and serialize access through the interpreter's normal execution boundary.
- This is a production bridge for interpreter variable storage, not a native COM caller-storage adapter. Native COM argument pointer ownership, apartment affinity, and native caller write-back remain separate adapter responsibilities.

## Verification

- Code and tests committed; GitHub Actions did not return a push workflow run for the test commit. Compilation and tests are not yet confirmed by CI.

## Next

- Add a concurrency-aware variable-cell storage primitive only after defining how interpreter reads, assignments, cleanup, and ByRef alias proxies all participate in the same lock/revision domain.
- Then adapt DispatchReferenceSnapshot and write leases to that primitive, rather than putting a superficial mutex around only the external adapter.
