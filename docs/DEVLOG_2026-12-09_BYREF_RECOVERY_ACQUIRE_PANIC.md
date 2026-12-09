# ByRef recovery lease acquisition panic boundary

Date: 2026-12-09

## Contract

An acquisition panic occurs before GoVBA receives a release callback. The interpreter cannot safely infer which resources the adapter acquired, nor can it manufacture a release callback. The adapter therefore owns rollback of all resources that have not been transferred by a returned callback before it panics.

The interpreter boundary converts the panic into an AcquireError and retains the recovery task. A later retry may attempt acquisition again. The adapter's panic cleanup must be complete and idempotent with respect to its own partially initialized state.

## Regression

Added `TestByRefRecoveryAcquirePanicRequiresAdapterSelfCleanup`. The fake adapter models a partially allocated resource, performs its own cleanup before panicking, and then succeeds on the next acquisition. The test asserts:
- the panic is converted to a normal acquisition error;
- no release callback is recorded and no Host write occurs on the panic attempt;
- adapter-side cleanup runs exactly once;
- the next retry reacquires, restores, and releases successfully.

The test documents and exercises the ownership boundary; it cannot prove that arbitrary third-party adapters correctly clean up native resources before panicking. Adapter implementations still need their own failure-injection tests.
