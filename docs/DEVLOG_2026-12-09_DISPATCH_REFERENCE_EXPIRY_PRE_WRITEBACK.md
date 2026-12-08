# Dispatch reference expiry before write-back

Date: 2026-12-09

Added `internal/runtime/automation_dispatch_reference_lifecycle_test.go`.

The regression binds a live invocation-scoped DispatchReference, stages a native result in its AutomationReferenceCell, then expires the reference before WriteBack. It verifies that WriteBack revalidates the lifecycle, rejects the expired destination before the first caller-storage write, leaves the caller value unchanged, and retains the Bound outcome without creating compensation work.

This is deliberately an adapter-contract test: GoVBA cannot infer when an adapter's invocation scope ends. The adapter reports that boundary through the optional `DispatchReferenceLifecycle` capability. Bind-time validation alone is insufficient because the scope may expire between Bind and WriteBack.

Commit: `fc25fa620e175279a6a2b04b11a5853ee28eb5b6`.

CI outcome has not yet been inspected; no passing test is claimed.
