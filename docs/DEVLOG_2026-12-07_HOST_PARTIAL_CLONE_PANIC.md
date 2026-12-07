# Nested Host partial-clone Release panic recovery — 2026-12-07

Added `internal/interpreter/host_member_partial_clone_panic_test.go`.

`TestNestedHostPartialCloneRollbackReleasePanicRemainsRetryable` injects a panic from the native object's first Release while an outer nested Host result-retention boundary is rolling back a partially acquired clone.

The regression checks that the original AddRef failure remains discoverable with `errors.Is`, the panic context is retained in the returned error, the partially acquired clone remains in `pendingCloneCleanup`, and a later `EvaluationContext.Close` retries the Release successfully. It also checks that already released raw/intermediate references are not released twice and repeated Close remains idempotent.

Commit: `488be3f84680600423e96b748d68fc0d8ff7a9ad`.

Validation is pending runner-backed CI. Earlier Actions runs returned failed jobs without step metadata or retrievable logs; no test-pass claim is made here.
