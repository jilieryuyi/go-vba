# 2026-12-05 — Public Host Array Lease and transaction composition

## Implemented

- Reworked the public array adapter factory to preserve the optional method set for each supported combination instead of rejecting every mixed array/scalar capability.
- Added array adapter variants for Lease, transaction identity, ArrayStorageIdentity, and versioned array CAS. The supported combined forms retain all runtime interfaces required by the interpreter.
- A versioned array reference must also provide `HostArrayArgumentReferenceIdentity`. If a Lease and a versioned array provider are exposed by different alias wrappers for one ByRef location, both must expose the same non-empty `HostArgumentTransactionIdentity`; the interpreter checks this before taking the versioned snapshot.
- Exported `ErrHostArrayVersionConflict` and `ErrHostArrayVersionTokenInvalid` from the root package so external adapters and callers can use `errors.Is` without importing internal packages.
- Extended `TestPublicSessionInvokesProcedureWithVersionedHostArrayByRef` so the same Host array adapter exposes versioned CAS, Lease, and transaction identity. The test asserts the lease is released after the invocation.
- Updated `docs/HOST_ADAPTER.md` and the session handoff.

## Scope boundary

- This change composes Array + Array identity + Array CAS + Lease + transaction identity. It does not claim to compose Array with scalar `VersionedHostArgumentReference`; scalar and array CAS remain separate contracts.
- Alias wrappers still must provide interchangeable storage semantics and a coherent transaction domain. `ArrayStorageIdentity` is the opt-in for shared metadata snapshots; transaction identity proves the Lease/CAS coordination domain.

## Verification

- Changes and test are committed to `main`.
- The current execution container has Go `go1.23.2`, but cannot resolve `github.com` (`git clone` failed with DNS resolution error), so the repository checkout is unavailable locally. No gofmt, compile, unit, race, or vet run has been performed against this source snapshot.
- Actions Run #6334 (ID `47456261499`) for the latest code test commit failed before runner allocation (`runner_id=0`, `steps=[]`); it did not execute source steps.

## Next

1. Add separate alias-wrapper integration coverage: one wrapper supplies Lease, another supplies versioned Array CAS, both sharing ByRef and ArrayStorage identities and matching transaction identity.
2. Add negative tests for missing/mismatched transaction identity, version conflict, empty version token, and metadata drift between preflight and atomic snapshot.
3. Add rollback coverage where a later staged Host write fails after an earlier scalar/array location has committed.


## Additional alias-wrapper coverage

- Added `TestPublicSessionComposesLeaseAndVersionedArrayAcrossAliasWrappers`: the first public wrapper supplies Array metadata, stable ByRef/ArrayStorage identity, and Lease; a second wrapper supplies the same identities plus atomic versioned Array CAS. Both share one Host cell and the same transaction domain. The test checks one metadata/version snapshot, one CAS, both alias writes, resized bounds, and Lease release.
- Added `TestPublicSessionRejectsMismatchedHostArrayAliasTransactions`: wrappers with the same storage identity but different transaction identities are rejected before the versioned snapshot/CAS; the acquired Lease is still released.
- CI Run #6326 (ID `47455886513`) for the test commit failed before Runner allocation (`runner_id=0`, `steps=[]`). It did not execute Go tests. No local Go toolchain is available.

- Added `TestPublicSessionRejectsEmptyVersionedHostArrayToken` and `TestPublicSessionPreservesHostArrayVersionConflictSentinel`; these exercise the public error aliases through the Session invocation boundary and assert that a rejected empty token does not reach CAS and a CAS conflict preserves the original Host array value.
- Run #6329 (ID `47455993022`) for the new negative tests also failed before runner allocation: Job `145469478336` has `runner_id=0` and `steps=[]`. No Go test executed.


## Metadata consistency and mixed scalar/array compensation

- Added `TestPublicSessionRejectsHostArrayMetadataDriftBeforeExecution`. The Host fixture returns preflight metadata with bounds `[0,1]` and an atomic versioned snapshot with bounds `[0,2]`; the public invocation must reject the mismatch before entering VBA or issuing CAS. The test verifies the original Host value remains unchanged.
- Added `TestPublicSessionCompensatesVersionedHostArrayWhenLaterScalarWriteFails`. A versioned array is written first, then a later scalar Host `Write` fails. The interpreter attempts best-effort restoration of the failing legacy scalar reference and performs a versioned CAS compensation for the already committed array. The test verifies the array value and metadata return to their original state, the array version advances through forward and compensation CAS, and the invocation Lease is released.
- The legacy scalar adapter's failed write is retried once during best-effort rollback; the fixture deliberately counts both calls. Since legacy `Write` has no atomic-failure contract, rollback of that location remains best-effort and is not represented as guaranteed atomicity.
- These are committed regression tests, not verified passing tests: the environment still lacks a Go toolchain and GitHub Actions has so far failed before allocating a runner.
