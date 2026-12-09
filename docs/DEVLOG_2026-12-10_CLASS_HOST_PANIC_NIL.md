# Development log — Class Host invocation panic(nil) preservation

Date: 2026-12-10

## Problem

The class Host ByRef invocation transaction in `class_runtime.go` acquired argument leases and then installed a defer that called `recover()` directly while releasing those leases.

With legacy nil-panic behavior (`GODEBUG=panicnil=1`), `recover()` returns nil for `panic(nil)`. The old defer therefore could mistake the panic for a normal return. This boundary also has an important existing contract: if lease release fails while the Host invocation is panicking, the original panic must be rethrown as `HostArgumentInvocationPanicError` with a retryable `HostArgumentLeaseReleaseError`.

## Change

- Extracted the class Host invocation body into `invokeHostMemberBodySafely`.
- The helper uses an independent completion flag and returns an explicit `panicked` bit, so nil panic payloads are distinguishable from normal completion.
- The outer transaction defer remains the sole owner of lease release.
- If the body panics and lease release fails, the original panic payload and cleanup error are combined in the existing `HostArgumentInvocationPanicError` contract.
- If lease release fails, the release callback remains registered with the EvaluationContext for retry.

## Regression test

Added `TestHostClassInvocationPreservesPanicNilWhenLeaseReleaseAlsoFails`, based on the existing Host class lease retry fixture. It verifies the panic remains observable, the transient lease release error is attached, cleanup remains pending, and `Context.Close` retries the lease successfully.

## Commits

- `65c70cff` — preserve nil panics during class Host cleanup.
- `7cbc5c99` — add panic(nil) plus lease cleanup regression.
- `c63620c1` — format extracted invocation closure.

## Validation

No local Go test, race, vet, or gofmt execution is claimed. The latest Actions runs have failed before reporting any steps; the job-steps API returned empty arrays and the log artifact endpoint returned 404. This does not establish whether the source compiles or tests pass.

## Next

- Re-check the class Host transaction tests and CI runner availability.
- Continue scanning the interpreter for recovery code that still relies on a non-nil recovered value.
- Add the equivalent panic(nil) regression without a lease-release failure to prove the original nil panic is rethrown unchanged at the public boundary.
