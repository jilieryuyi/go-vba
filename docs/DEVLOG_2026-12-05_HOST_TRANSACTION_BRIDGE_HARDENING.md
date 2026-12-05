# 2026-12-05 — Host transaction bridge hardening

## Follow-up hardening

- Kept the transaction descriptor adapter outermost so the optional runtime capability survives the scalar identity, versioned-reference, and lease wrappers.
- The bridge now exposes the transaction location identity as the canonical argument-reference identity. Alias grouping and transaction location negotiation therefore use the same key.
- Descriptor sampling is cached with `sync.Once`; identity sampling and later descriptor access share one adapter callback result.
- Descriptor callback panics are captured and cached as `ErrInvalidHostArgumentTransaction`, rather than leaving a completed `sync.Once` with an empty successful descriptor.
- Host array references that also advertise a transaction descriptor are rejected explicitly until the array adapter can preserve array metadata, versioned-array, lease, and transaction capabilities together. They are not silently downgraded.
- Added tests for one-time descriptor sampling, opaque handle/value conversion, and panic caching.

## Integration status

The internal runtime contracts and public scalar adapter now exist, but interpreter invocation still does not negotiate or execute transactions. The next step is to collect descriptors for every participating scalar ByRef location, verify that the complete set matches the invocation alias registry, call Begin before the first Host read, and route reads/staging/commit/rollback through the transaction.

## Verification

All changes are committed to `main`. CI jobs continue to fail without usable step output or logs, and local Go tests have not been run in this environment. Compilation and tests remain unverified.
