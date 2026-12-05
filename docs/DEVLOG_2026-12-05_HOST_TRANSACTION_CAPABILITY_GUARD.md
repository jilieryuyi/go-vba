# 2026-12-05 — Host transaction adapter capability-combination guard

## Problem found

The transaction reference adapter embeds the narrow `runtime.ArgumentReference` interface. In Go, methods of optional interfaces implemented by the wrapped concrete reference are not promoted through that narrow embedded interface. The outer transaction wrapper could therefore hide Lease, Versioned, or transaction-identity capabilities from interpreter type assertions.

## Changes

- Reject transaction descriptor references that also implement `HostArgumentLease`, `VersionedHostArgumentReference`, or `HostArgumentTransactionIdentity`.
- Keep the transaction location identity as the canonical identity exposed by the transaction wrapper.
- Add regression coverage for each rejected combination.
- Document the conservative compatibility boundary in `docs/HOST_TRANSACTION_API.md`.

## Why reject instead of silently adapting

The current wrapper cannot preserve these optional capabilities without a composite adapter. Silently accepting the reference could bypass a required lease or optimistic-concurrency check. Explicit rejection is safer until the adapter can preserve the complete capability set.

## Execution status

This remains adapter-boundary hardening. Session does not yet execute the runtime transaction contract; no production atomic Host ByRef transaction is claimed. Host array references with transaction descriptors remain explicitly unsupported.

## Verification

Changes are committed on `main`. CI status must be interpreted from available runner output; no local Go test run was performed in this environment. Do not treat the presence of regression tests as evidence that they passed.

## Next

Implement a capability-preserving public adapter representation (without advertising absent capabilities), then add interpreter-side complete descriptor preflight and transaction execution. Preserve array metadata and ensure Lease/Versioned semantics are not bypassed.

## Follow-up regression coverage

Added tests for two descriptor boundary cases that were not previously isolated:

- A panic from the coordinator's `Identity()` callback is converted to `ErrInvalidHostArgumentTransaction` and cached; repeated descriptor access does not invoke the callback again.
- A typed-nil opaque location handle is rejected even though the interface value itself is non-nil.

These are test additions only; they do not change the interpreter transaction-execution status.

## Coordinator identity callback is now strictly single-sampled

A further inspection found that descriptor validation sampled `Coordinator.Identity()`, but the runtime coordinator adapter previously delegated its own `Identity()` call to the public coordinator again. That contradicted the snapshot contract.

The adapter now retains the normalized coordinator identity from descriptor preflight and returns the cached value. A regression test calls the runtime adapter identity repeatedly and asserts the public callback count remains exactly one.

The regression test also mutates the public coordinator's reported identity after descriptor preflight and verifies that repeated runtime identity reads continue to return the originally validated value. This covers identity drift, not only callback invocation count.
