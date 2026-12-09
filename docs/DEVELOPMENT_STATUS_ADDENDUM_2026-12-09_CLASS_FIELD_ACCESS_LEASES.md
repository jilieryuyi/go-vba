# Development addendum — Class field access invocation leases

Date: 2026-12-09

## Problem

Class procedure calls already acquired an invocation lease, and disposal refused to proceed while any invocation lease remained active. Direct host access to ordinary class fields and indexed array fields did not consistently participate in that lifecycle protocol. A host could pass the initial alive check and then race with teardown of the instance Fields Environment.

## Change

The following field-access paths now acquire an invocation lease for the complete operation:

- Direct field reads through `ReadMember`.
- Direct scalar assignments through `LetMember` and `SetMember`.
- Indexed array reads through `readArrayField`.
- Indexed array writes through `writeArrayField`.

These paths use the termination-aware lease entry point. This preserves the existing Class_Terminate exception while rejecting ordinary external field access after disposal admission has started. The Fields pointer is snapshotted under the Static/Fields registry mutex for direct scalar access. Array cell operations remain protected by the invocation lease, which prevents disposal from closing the Fields Environment until the operation exits.

Property Get/Let/Set procedure calls continue to use their existing procedure invocation and Host ByRef transaction leases; this change does not add a second ownership model to procedure execution.

## Lifecycle invariant

A field operation and disposal now have a single admission ordering:

1. If the field operation acquires its invocation lease first, disposal observes an active invocation and returns the existing retryable in-progress error.
2. If disposal marks the instance as disposing first, the field operation is rejected with `ErrObjectDisposed`.
3. Class_Terminate can still access its own fields through the termination permit.

## Validation status

The change is committed, but the repository's Actions jobs continue to terminate before provisioning a runner (empty step lists, no runner name). No local Go toolchain is available in this execution environment. Run `gofmt`, `go test ./...`, and `go test -race ./...` on a functioning runner before treating this change as verified.

## Next

Audit any remaining public member accessors and host adapter paths that touch instance Fields outside a procedure invocation. Then add deterministic tests around field-access admission and disposal retry semantics.
