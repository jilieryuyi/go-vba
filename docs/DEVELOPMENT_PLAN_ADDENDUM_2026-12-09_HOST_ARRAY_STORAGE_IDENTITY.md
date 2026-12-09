# Development addendum — Host array storage identity preflight

Date: 2026-12-09

## Change

Added `TestClassHostArraySplitCapabilitiesRejectMismatchedArrayStorageIdentityBeforeAccess` in `internal/interpreter/class_host_array_storage_identity_rejection_test.go`.

The test uses two Host wrappers that claim the same ByRef argument identity and transaction domain, while the versioned-array wrapper reports a different array-storage identity. The invocation must reject the capability set with `ErrUnsupportedArgument` before acquiring the Host argument lease, reading array metadata/value state, taking a versioned snapshot, issuing compare-and-write, or falling back to legacy writes.

This complements the existing split-capability tests:
- matching ByRef, array-storage, and transaction identities permit one lease plus one versioned CAS even when those capabilities are supplied by separate aliases;
- mismatched transaction domains are rejected before Host access;
- mismatched array-storage identity is now independently covered.

## Validation

The regression test is committed to `main`. No local Go test, gofmt, race, vet, or Windows Automation result is claimed. The repository's recent Actions runs have failed without exposing job steps or downloadable logs; inspect the new commit's workflow run before treating the test as verified.
