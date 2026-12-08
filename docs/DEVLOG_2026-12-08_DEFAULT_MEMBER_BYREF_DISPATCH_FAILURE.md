# Development log — default-member ByRef dispatch failure unwind

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberUDTByRefDispatchFailureAllowsContextReuse` and a focused Host adapter double that can fail after receiving ByRef arguments.

The regression passes a scalar UDT field and an array element stored in a UDT field to a Host default-member invocation. The adapter reads the captured references, returns a sentinel dispatch error without writing, and the test verifies:

- the original dispatch error is propagated;
- both ByRef references reached the Host adapter;
- the assignment target remains unchanged after the failed invocation;
- the same `EvaluationContext` can execute a subsequent successful invocation;
- the retry writes both UDT-backed locations and assigns the Host result normally.

This tests invocation unwind and context reuse after a Host-side failure. It does not claim to prove that arbitrary Host-retained reference objects become unusable after context closure; that separate lifetime contract still needs dedicated coverage.

## Commits

- Regression: `8a3d2f30007bffb01f61eb073f59792760ba0276`.
- Comment placement cleanup: `19b27a3195106514407ae07f6759c8fbefb02671`.

## Validation

Actions run #16916 failed both Go 1.23 jobs. Both job records returned `steps=null` and `logs_url=null`; this is consistent with the runner-allocation failures seen in earlier runs and provides no evidence that compilation or tests started. A local clone/test attempt could not reach GitHub because DNS/network access is unavailable in this environment. Formatting, compilation, focused/full tests, race, vet, and Windows Automation therefore remain unverified.

## Next

1. Establish a runner that executes actual job steps; do not infer a source defect from metadata-only runner failures.
2. Add a dedicated lifetime assertion for a Host-retained ByRef reference after the owning evaluation scope closes, if the public contract specifies whether such references are revocable or lease-scoped.
3. Continue with combined WAL/manifest/receipt recovery only after the runtime validation path is available.
