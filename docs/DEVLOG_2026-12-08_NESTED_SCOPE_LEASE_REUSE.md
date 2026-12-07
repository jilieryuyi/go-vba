# 2026-12-08 — Reuse an active Automation scope lease for nested VARIANT decode

## Finding

The previous borrowed-VARIANT lifetime fix made `automationValueFromNativeVariantWithScope` acquire a lease whenever a scope was supplied. That is correct for a top-level decode, but not when the caller already holds a lease.

Two call paths already have an enclosing lease:

- `InvokeNativeAutomationDispatch` pins the call scope for the entire native Invoke and result decode.
- `automationValueFromNativeSafeArray` pins the source scope across bounds inspection and the complete SAFEARRAY element traversal.

The SAFEARRAY element reader also holds a per-element lease for standalone calls. Re-acquiring a lease inside those paths can fail if another goroutine has begun `Close()`: new top-level users must be rejected, but nested work already covered by an outer lease must be allowed to finish.

## Change

- Split the decoder into `automationValueFromNativeVariantWithScope` (top-level entry, acquires its own lease) and `automationValueFromNativeVariantWithScopeLease` (explicit lease policy).
- Invoke result decoding reuses the lease already held by `InvokeNativeAutomationDispatch`.
- SAFEARRAY element decoding reuses the lease already held by the enclosing element/bulk traversal.
- The internal no-acquire path is documented as valid only when the caller already holds a lease that covers both the borrowed memory read and cleanup registration.

## Regression

Added `TestNativeVariantNestedDecodeReusesOuterScopeLeaseDuringClose`:

- Acquires an outer lease and starts scope Close.
- Confirms Close cannot finish and new top-level BeginUse calls are rejected.
- Confirms nested VARIANT decoding still succeeds under the existing lease.
- Confirms the source VARIANT is cleared only after the outer lease is released and Close is retried.

## Commits

- Invoke decoder lease reuse: `44fab3f1bb16c6f7478ff0a6e123174b3165eb40`.
- SAFEARRAY decoder lease reuse: `5a28590bb6e247c566dd7a51ab26ac0b7c885027`.
- Regression: `26f3766694cd2c4ad94e0c78386623fe4087cd6d`.
- Test cleanup refinement: `7598dec16d4159a3f8a94164a98c42d2cdea16e4`; Close synchronization correction: `0e9a14c1d20677d2a5e6992aed038b7eda1b68a9`.

## Verification

No Go command was run. Windows/amd64 compilation, gofmt, focused test, full test suite, race detector, vet, and native COM execution remain unverified.
