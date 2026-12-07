# Durable transaction recovery resolution validation

## Problem

The operation request API validated the request before calling an adapter recovery capability, but returned the adapter's resolution without validating that it described the same operation or obeyed the durable transaction state invariants. A faulty adapter could therefore return a mismatched OperationID/Fingerprint or contradictory terminal state and have that result escape as if it were authoritative.

## Changes

- Added one shared validator for HostArgumentTransactionResolution and use it from both idempotent Begin response validation and explicit request Resolve.
- Every resolution must echo the exact OperationID and canonical request fingerprint.
- Prepared cannot claim a commit decision.
- CommitDecided and Committed must carry the monotonic CommitDecisionRecorded bit.
- Aborted requires both authoritative evidence fields and cannot coexist with a recorded commit decision.
- Unknown may preserve either decision-bit value: Unknown after a durable commit decision remains potentially committed and must never be inferred as Aborted.
- Unknown state values and malformed state combinations are rejected with both the general invalid-transaction sentinel and the state-specific sentinel.
- Resolve checks context cancellation before entering adapter code.
- Adapter resolver panics are contained and retain an error panic cause; no procedure execution or Commit replay is attempted.

## Regression coverage

Added tests for valid Prepared, CommitDecided, Committed, evidence-backed Aborted, Unknown-before-decision, and Unknown-after-decision resolutions. Invalid cases cover operation mismatch, fingerprint mismatch, contradictory decision bits, missing abort evidence, and unknown state. Additional tests prove canceled contexts do not call the adapter and resolver panics are contained.

## Architectural boundary

This hardens the explicit durable recovery API. It does not silently attach OperationIDs to ordinary interpreter transactions: that requires an adapter-facing stable operation identity and fingerprint contract at the invocation boundary. GoVBA must not fabricate an ID after a potentially published Commit, nor rerun VBA to recover an unknown outcome.

## Validation

No local Go commands were executed. GitHub Actions run 47726899032 reports both Go 1.23 jobs failed but exposes steps=null and no logs_url on either job. Do not claim test or formatting success until an actual runner execution is available.
