# 2026-12-07 — Partial Automation clone rollback retry

Added `internal/runtime/object_reference_transaction_partial_clone_retry_test.go` with `TestCloneOwnedObjectReferencesRetainsPartialAutomationCloneForRetry`.

The test exercises the fallback `CloneAutomationObjectReference() (Object, error)` ownership path (distinct from `ObjectReferenceOwner.RetainObjectReference`):

- The provider returns a non-nil cloned object together with an error.
- The clone's first `Close` fails during rollback.
- The returned error must preserve the provider error and expose `PendingObjectReferenceCleanup`.
- Retrying cleanup must close the partial clone successfully; another retry must be idempotent.

The existing runtime code already registers a non-nil clone before returning the clone error. This commit adds focused regression coverage; no production runtime change is claimed.

Test commit: `d814e9bd3bea0e91fbc50d816f33ed7206fc6a58`; fixture simplification commit: `c16708d5f0aa3676d73da86043593e61f2bb03eb`.

No workflow run was returned for the test commit at inspection time. Local execution is unavailable; compilation and test results remain unverified.
