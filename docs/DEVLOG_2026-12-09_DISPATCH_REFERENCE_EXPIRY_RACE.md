# Dispatch reference expiry during publication and rollback

Date: 2026-12-09

Added `internal/runtime/automation_dispatch_reference_expiry_race_test.go`.

Two deterministic lifecycle regressions exercise boundaries beyond the set-wide preflight:

1. A reference expires after Bind and after WriteBack's all-reference preflight, but at the per-destination guard. The test verifies no caller-storage write occurs and the set reports WriteBackFailed without inventing compensation work.
2. A first destination accepts its forward write; a later destination rejects its write. The first destination then expires exactly when rollback validates it. The test verifies the rollback obligation remains pending, an expired RetryCompensation does not call Write, and restoring the scope allows a later retry to restore the original value.

The tests model deterministic scope transitions via validation-call counts; they do not claim to make arbitrary concurrent adapter invalidation atomic with a subsequent Write. Adapters still need synchronization if scope validity can change concurrently between validation and callback invocation.

Commit: `bf3d8216abc7f15223fdb39172a60d70ced453a6`.

CI validation pending.
