# 2026-12-05 — Host transaction descriptor normalization

## Changes

- Normalize the public coordinator identity and domain-local location identity with trimming before publishing the runtime descriptor.
- Reject descriptors with an empty coordinator identity, blank domain, blank location identity, or nil opaque handle.
- Keep descriptor sampling and coordinator identity sampling inside the adapter's cached `sync.Once` boundary. Callback panics are converted to and cached as `ErrInvalidHostArgumentTransaction`.
- Add regression tests for incomplete coordinator/domain identities. Existing bridge tests continue to cover value conversion, opaque-handle preservation, one-time sampling, and descriptor panic caching.
- Extend `docs/HOST_TRANSACTION_API.md` with the normalization contract.

## Execution status

This batch hardens the public-to-runtime descriptor boundary only. The Session execution pipeline still uses the existing Lease/versioned/compensation protocol; it does not yet Begin or execute the new multi-location transaction. Scalar-only descriptor bridging remains the supported adapter shape; array references advertising the descriptor capability are rejected explicitly.

## Verification

The changes are committed on `main`. The latest GitHub Actions job is marked failed but exposes neither steps nor logs (`steps: null`, `logs_url: null`). No local Go test run was performed in this environment; compile and test status remain unverified.

## Next

The next implementation batch should separate transaction descriptor sampling from the optional methods on the wrapped `ArgumentReference`, so transaction capability negotiation does not hide existing lease/versioned capabilities. Then integrate the complete descriptor set into the invocation preflight and add end-to-end atomic read/stage/commit/rollback tests.
