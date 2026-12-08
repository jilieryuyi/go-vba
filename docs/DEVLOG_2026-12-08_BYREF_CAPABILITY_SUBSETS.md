# Arbitrary ByRef scalar capability subsets

Date: 2026-12-08

## Change

Replaced the all-or-nothing public wrapper for interpreter-owned ByRef references with dedicated adapter types for all seven non-empty combinations of:

- `runtime.ArgumentReferenceIdentity`
- `runtime.ArgumentReferenceLease`
- `runtime.VersionedArgumentReference`

Each concrete wrapper advertises exactly the interfaces supported by its underlying reference. This avoids nested interface wrappers masking previously exposed capabilities and avoids advertising methods that cannot be fulfilled.

## Tests

Added interface-surface tests for identity-only, lease-only, versioned-only, identity+lease, identity+versioned, lease+versioned, and all three capabilities.

## Scope boundary

This is only the scalar-reference capability bridge. It does not bridge `runtime.HostArgumentTransactionReference` back to the public `HostArgumentTransactionReference`, nor the coordinator/transaction/recoverable-operation contracts. Those remain the next implementation target.

## Commits

`d403a97d`, `1efd6d6b`, `ddc1bc7a`.

## Validation

No Go compiler or test runner was executed in this workflow. The GitHub Actions environment has previously failed before runner allocation; source correctness remains unverified until an actual Go test job executes.
