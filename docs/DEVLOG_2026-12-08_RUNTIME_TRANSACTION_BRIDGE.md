# Runtime-to-public Host transaction bridge

Date: 2026-12-08

## Implemented

- Runtime `HostArgumentTransactionReference` descriptors are exposed through public `HostArgumentTransactionReference`.
- Coordinator identity, domain identity, location identity, and opaque handle are converted without exposing internal runtime types.
- Public coordinator `Begin` forwards to the runtime coordinator.
- Transaction `Read`, `Stage`, `Commit`, `Rollback`, and `Close` are forwarded.
- Optional runtime array transactions are exposed as public `HostArgumentArrayTransaction`, with defensive metadata conversion and validation.
- Public `ArgumentReferenceIdentity` uses the transaction location identity to keep alias identity canonical.

## Regression coverage

`TestPublicArgumentReferenceBridgesRuntimeTransactionDescriptorAndLifecycle` verifies descriptor conversion, exact opaque-handle preservation, coordinator Begin arguments, and transaction lifecycle forwarding.

## Not yet implemented

Recoverable operation reservation (`BeginOperation`), resolution (`ResolveHostArgumentTransaction`), and read-only status lookup are not yet exposed in this reverse direction. End-to-end VBA callback transaction tests remain outstanding.

## Commits

`942192c9`, `6a6e3e51`, `44caf941`, `2fda1d93`.

## Validation

No Go compiler or test runner was executed in this workflow. The code and test additions therefore remain unverified by execution.


## Capability composition correction

Transactional public references also preserve each of the seven scalar capability subsets. The descriptor wrapper is composed with matching concrete wrappers; it does not mask Identity, Lease, or Versioned interfaces. The transaction location identity is the canonical public alias identity. Regression assertions verify that the transactional test reference still exposes Identity, Lease, and Versioned capabilities.

Additional commits: `4bf6bf63`, `a25ea6bc`.

Typed-nil runtime coordinators are rejected explicitly. Commit: `a4748a35`.
