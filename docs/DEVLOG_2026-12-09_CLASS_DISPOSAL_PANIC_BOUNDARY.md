# Class disposal panic boundary

Date: 2026-12-09

## Finding

Class disposal is entered through explicit ReleaseObject, reference leases, and context teardown. Context teardown already wraps disposal as a cleanup callback, but direct disposal entry points should not rely on that outer context boundary. A panic from an unexpected adapter or event cleanup callback must not unwind through ReleaseObject or strand the disposal guard.

## Change

- Split disposal into a shared `dispose` panic boundary and `disposeUnderPanicBoundary` implementation.
- The boundary uses an explicit completion flag, so nil panic payloads are contained too.
- A panic is returned as `InterpreterCallbackPanicError`; the existing disposal defers still reset the in-progress guard and recovery shutdown state.
- The class remains registered unless the underlying cleanup has actually completed, allowing a later retry.
- Added a direct ReleaseObject regression test with a cleanup panic followed by successful retry.

## Commits

Runtime: `f2ce8bdf5875e7506eef604c4fa57b3fd0d2abb8`
Test: `2398ac573586a12866b5d385c9390ce1842862ff`

## Validation

Go formatting and tests were not executed in this session. Focused test, race tests, full suite, and vet remain pending.
