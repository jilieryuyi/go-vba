# Public Host ByRef reference bridge

Date: 2026-12-08

## Problem

The interpreter's named Host invocation arguments carry `runtime.ArgumentReference` for ByRef parameters. The public `CallArgument` exposed only a name and value, and the conversion helpers discarded the reference. A HostObject could receive the current argument value but had no route to the caller-owned storage, and returned updates could not be connected back to the original slot through the public API.

## Change

- Added optional `Reference HostArgumentReference` to public `CallArgument`.
- Added `internalHostArgumentReference`, which exposes an interpreter-owned reference through the public `Read`/`Write` interface.
- Updated `publicCallArguments` and `internalPublicArguments` to preserve references in both directions.
- Updated parameterized Property Get bridging to expose its reference to the optional public getter interface and restore the original interpreter reference on return.

The field is additive, so existing code constructing `CallArgument{Name: ..., Value: ...}` remains valid.

## Tests

- Public-to-internal-to-public reference round-trip preserves writes to the same storage.
- Interpreter-owned reference wrappers read/write the original runtime slot.
- Parameterized Property Get returns the original ByRef slot.

## Limitation

The generic reference wrapper currently exposes basic Read/Write only. Optional identity, lease, versioned write, and transaction-descriptor capabilities are not yet forwarded. This is not yet a complete transactional ByRef bridge. Those capabilities must be preserved before claiming full Host ByRef conformance.

## Commits

`aac43238`, `16a80045`, `c4395b51`, `dddc5ea6`.

## Validation

No Go compiler/test runner was executed in this workflow. Formatting, compilation, focused/full tests, race detector, vet, and Windows Automation remain pending.

## Next

Preserve optional Host reference capabilities (identity, lease, versioned compare-and-write, and transaction descriptor) through the public wrapper. Then add end-to-end VBA source tests that pass Host-owned ByRef arguments through a public HostObject method and verify successful write-back and failure rollback.


Correction: the interpreter runtime exposes transaction descriptors through `runtime.HostArgumentTransactionReference`, not a standalone `runtime.HostArgumentTransactionIdentity` interface. The public bridge in this slice therefore forwards only the actual runtime scalar capability contracts: `ArgumentReferenceIdentity`, `ArgumentReferenceLease`, and `VersionedArgumentReference`. Transaction descriptor/coordinator conversion remains a separate pending task. The wrapper exposes these three optional capabilities together only when all are implemented, to avoid masking capabilities through nested interface embedding.
