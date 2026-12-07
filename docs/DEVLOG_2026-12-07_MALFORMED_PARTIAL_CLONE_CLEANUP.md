# 2026-12-07 — Malformed partial Automation clone cleanup

Added `internal/runtime/automation_value_partial_clone_contract_test.go`.

The test covers a provider that returns a non-nil clone alongside an error, where the clone exposes `Close() error` but does not satisfy the full `AutomationOwnedObjectReference` contract. The runtime attempts immediate cleanup; when that fails, the cleanup obligation is retained through `AutomationCloneError` and can be retried. The test checks provider error identity, retry, and idempotence.

This complements `automation_value_partial_clone_retry_test.go`, which covers a well-formed owned partial clone and reverse-order rollback of earlier acquisitions.

Test commit: `154c09d8159cf3b839c61558fb174d979d458622`.

No local Go execution is claimed. Windows-specific SAFEARRAY and VARIANT paths remain to be audited and validated on a Windows runner.
