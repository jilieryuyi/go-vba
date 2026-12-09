# Development log — reentrant external interface clone release

Date: 2026-12-10

## Change

Hardened `externalInterfaceCloneLease.Close` in `internal/interpreter/external_interface_view.go`.

Previously the lease mutex remained held while invoking the Host clone's `Close` callback. A Host callback that re-entered the same lease could deadlock. The lease now uses an explicit in-flight state, releases its mutex before calling Host code, and returns `runtime.ErrObjectReferenceReleaseInProgress` for concurrent or reentrant Close attempts. Returned errors and panics restore retryability; successful cleanup remains idempotent.

Updated `external_interface_clone_panic_concurrency_test.go` to verify both:
- concurrent Close receives the stable in-progress error, and a later retry succeeds after the first callback panics;
- reentrant Close from the Host callback returns promptly without a second Host cleanup call.

## Validation

- Implementation commit: `499deb1a8887dab3e300b6c5336a099ffc2df9e2`.
- Follow-up import correction: `178cfb52af63b5fe11bb925ca770d9964246a0e1`.
- Regression test commit: `0add85c315e8f0c0972631a13694366dcaef0197`.
- Formatting commit: `6e92b7b985b026def673f7d3e816495e5cfec012`.
- No local Go test or race result is claimed. The available GitHub Actions jobs have been failing before exposing any steps (zero step records); this is not actionable evidence of a source-level test failure.

## Next

Audit other compatibility cleanup leases that invoke external callbacks while holding their own mutexes. Preserve retry semantics and use a consistent in-progress sentinel where reentrant cleanup is possible. Then resume the cross-project external-owner lifecycle design recorded in the session handoff.
