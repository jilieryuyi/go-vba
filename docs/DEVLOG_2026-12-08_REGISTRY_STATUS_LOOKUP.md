# 2026-12-08 — registry-backed read-only operation lookup

## Changes

Added `HostArgumentTransactionRegistryStatusLookup`, a reusable public adapter
from `HostArgumentTransactionOperationRegistry.Get` to the strictly read-only
`HostArgumentTransactionStatusLookup` capability.

The adapter:
- validates Domain, OperationID, and fingerprint before lookup;
- honors context cancellation before entering the registry;
- uses only `Get`, never Reserve or CompareAndTransition;
- validates the returned operation resolution, including the monotonic
  CommitDecided marker and authoritative abort evidence;
- converts registry panics to errors.

Tests reserve an operation, transition it to CommitDecided, query it through
the new adapter, and verify the registry record is byte-for-byte equivalent
before and after the query. Additional tests cover not-found, fingerprint
mismatch, and cancellation.

The in-memory registry remains process-local and is not crash-durable. The
same adapter can wrap a durable implementation of the registry interface.

## Commits

- `4b9f1dd295e1bfffa8704d3ab83328922ef0ee19` — registry-backed status lookup.
- `d427ba0bd9f79b79280775cc72b3a423f601a8bf` — observational lookup tests.
- `fe9857c641cd4e2d76f4b81fe43198e532014747` — conformance documentation.

## Validation

No local Go commands were executed. The latest available CI run for the prior
code commit failed with unavailable job logs; these latest additions require
a new CI run.

## Next

Run CI and then add an end-to-end adapter test using the same durable registry
for Begin, read-only Lookup, and explicit Resolve.
